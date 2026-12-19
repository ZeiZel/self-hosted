package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Observation struct {
	Source string    `json:"source"`
	At     time.Time `json:"at"`
	Window string    `json:"window"`
	Node   string    `json:"node,omitempty"`
	Actual Amount    `json:"actual"`
	P95    Amount    `json:"p95"`
	OOM    *int64    `json:"oomEvents"`
}

type promSample struct {
	Metric struct {
		Namespace, Workload string
		WorkloadType        string `json:"workload_type"`
	}
	Value []json.RawMessage
}

// Observe reads workload ownership from the Kubernetes monitoring mixin.
// Missing series stay unknown. A node filter narrows actuals, never the desired total.
func Observe(ctx context.Context, reports []Report, endpoint, tokenPath, node string, hours int) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || hours < 1 || hours > 720 {
		return fmt.Errorf("provide a trusted HTTPS Prometheus endpoint and a 1 to 720 hour window")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/api/v1/query"
	var token string
	if tokenPath != "" {
		b, err := os.ReadFile(tokenPath)
		if err != nil {
			return fmt.Errorf("cannot read Prometheus credential")
		}
		token = strings.TrimSpace(string(b))
		if token == "" {
			return fmt.Errorf("empty Prometheus credential")
		}
	}
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	now := time.Now().UTC()
	window := fmt.Sprintf("%dh", hours)
	index := map[string]*Report{}
	for n := range reports {
		r := &reports[n]
		ns := r.Namespace
		if ns == "" {
			ns = "default"
		}
		index[ns+"/"+strings.ToLower(r.Kind)+"/"+r.Name] = r
		r.Metrics = &Observation{Source: u.Host, At: now, Window: window, Node: node}
	}
	owner := "namespace_workload_pod:kube_pod_owner:relabel"
	if node != "" {
		owner = fmt.Sprintf("(%s and on(namespace,pod) kube_pod_info{node=%q})", owner, node)
	}
	join := func(metric string) string {
		return "sum by(namespace,workload,workload_type) (" + metric + " * on(namespace,pod) group_left(workload,workload_type) " + owner + ")"
	}
	mem := join(`container_memory_working_set_bytes{container!="",container!="POD",image!=""}`)
	cpu := join(`rate(container_cpu_usage_seconds_total{container!="",container!="POD",image!=""}[5m])`)
	p95 := func(expr string) string { return "quantile_over_time(0.95,(" + expr + ")[" + window + ":5m])" }
	queries := []string{mem, cpu, p95(mem), p95(cpu), join("increase(container_oom_events_total[" + window + "])")}
	succeeded := 0
	for n, q := range queries {
		data := url.Values{"query": {q}, "time": {now.Format(time.RFC3339)}}
		req, err := http.NewRequestWithContext(ctx, "POST", u.String(), strings.NewReader(data.Encode()))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := client.Do(req)
		if err != nil {
			continue
		}
		var out struct {
			Status string
			Data   struct{ Result []promSample }
		}
		err = json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&out)
		_ = res.Body.Close()
		if err != nil || res.StatusCode != 200 || out.Status != "success" {
			continue
		}
		succeeded++
		for _, sample := range out.Data.Result {
			m := sample.Metric
			r := index[m.Namespace+"/"+m.WorkloadType+"/"+m.Workload]
			if r == nil || len(sample.Value) != 2 {
				continue
			}
			var raw string
			if json.Unmarshal(sample.Value[1], &raw) != nil {
				continue
			}
			value, err := strconv.ParseFloat(raw, 64)
			if n == 1 || n == 3 {
				value *= 1000
			}
			if err != nil || value < 0 || math.IsNaN(value) || value >= math.MaxInt64 {
				continue
			}
			v := int64(math.Ceil(value))
			switch n {
			case 0:
				r.Metrics.Actual.Memory = &v
			case 1:
				r.Metrics.Actual.CPU = &v
			case 2:
				r.Metrics.P95.Memory = &v
			case 3:
				r.Metrics.P95.CPU = &v
			case 4:
				r.Metrics.OOM = &v
			}
			r.Observed = "partial"
			if r.Metrics.Actual.CPU != nil && r.Metrics.Actual.Memory != nil && r.Metrics.P95.CPU != nil && r.Metrics.P95.Memory != nil && r.Metrics.OOM != nil {
				r.Observed = "available"
			}
		}
	}
	if succeeded == 0 {
		return fmt.Errorf("Prometheus unavailable or access denied")
	}
	return nil
}
