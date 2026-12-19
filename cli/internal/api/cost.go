package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Rates are expressed in the configured currency per unit per hour.
type CostConfig struct {
	Prometheus                                            string `json:"prometheus"`
	TokenFile                                             string `json:"tokenFile"`
	Endpoint                                              string `json:"endpoint"`
	Environment                                           string `json:"environment"`
	Currency                                              string `json:"currency"`
	Hours                                                 int    `json:"hours"`
	CPU, MemoryGiB, DiskGiB, ElectricityKWh, WattsPerCore float64
	ProviderPricing                                       bool `json:"providerPricing"`
}
type allocation struct {
	Properties                                                                                                                                 struct{ Namespace, Node, Controller, Pod string }
	CPUCoreRequestAverage, CPUCoreUsageAverage, CPUCoreHours, RAMByteRequestAverage, RAMByteUsageAverage, RAMByteHours, PVByteHours, TotalCost float64
}
type costRow struct {
	Instance             string   `json:"instance,omitempty"`
	Suggestion           string   `json:"suggestion,omitempty"`
	MeasuredAt           string   `json:"measuredAt,omitempty"`
	Namespace            string   `json:"namespace"`
	Workload             string   `json:"workload"`
	Node                 string   `json:"node"`
	Window               string   `json:"window"`
	Currency             string   `json:"currency"`
	Cost                 *float64 `json:"cost"`
	Requested            string   `json:"requested"`
	Actual               string   `json:"actual"`
	P95                  string   `json:"p95"`
	Recommendation       *string  `json:"recommendation"`
	RecommendationSource *string  `json:"recommendationSource"`
}

func (cfg CostConfig) report(ctx context.Context, g SessionGrant) ([]costRow, error) {
	if cfg.Environment != g.Environment || cfg.Hours < 1 || cfg.Hours > 744 {
		return nil, fmt.Errorf("cost scope or billing window unavailable")
	}
	endpoint, err := url.Parse(cfg.Endpoint)
	if err != nil || endpoint.User != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Host == "" {
		return nil, fmt.Errorf("invalid allocation endpoint")
	}
	window := fmt.Sprintf("%dh", cfg.Hours)
	q := url.Values{"window": {window}, "aggregate": {"namespace,controller,node"}, "accumulate": {"true"}, "filterNamespaces": {g.Namespace}}
	endpoint.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var envelope struct{ Data []map[string]allocation }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&envelope) != nil || envelope.Data == nil {
		return nil, fmt.Errorf("allocation data unavailable")
	}
	rows := []costRow{}
	const gib = 1 << 30
	units := func(cores, bytes float64) string { return fmt.Sprintf("%.0fm / %.1f MiB", cores*1000, bytes/(1<<20)) }
	for _, set := range envelope.Data {
		for _, item := range set {
			p := item.Properties
			if p.Namespace != g.Namespace {
				continue
			}
			if p.Controller == "" {
				p.Controller = p.Pod
			}
			if p.Controller == "" || strings.HasPrefix(p.Controller, "__") {
				continue
			}
			row := costRow{Namespace: g.Namespace, Workload: p.Controller, Node: p.Node, Window: window, Currency: cfg.Currency, P95: "Unavailable", Requested: units(item.CPUCoreRequestAverage, item.RAMByteRequestAverage), Actual: units(item.CPUCoreUsageAverage, item.RAMByteUsageAverage)}
			if cfg.Currency != "" && (cfg.ProviderPricing || cfg.CPU > 0 || cfg.MemoryGiB > 0 || cfg.DiskGiB > 0 || cfg.ElectricityKWh*cfg.WattsPerCore > 0) {
				cost := item.TotalCost
				if !cfg.ProviderPricing {
					cost = item.CPUCoreHours*(cfg.CPU+cfg.WattsPerCore*cfg.ElectricityKWh/1000) + item.RAMByteHours/gib*cfg.MemoryGiB + item.PVByteHours/gib*cfg.DiskGiB
				}
				if cost >= 0 && !math.IsInf(cost, 0) {
					row.Cost = &cost
				}
			}
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Workload+"/"+rows[i].Node < rows[j].Workload+"/"+rows[j].Node })
	return rows, nil
}
func (a *control) costReport(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	rows, err := a.Cost.report(r.Context(), g)
	if err != nil {
		problem(w, 503, "OpenCost data unavailable")
		return
	}
	a.recommendations(r.Context(), g, rows)
	respond(w, 200, rows)
}
