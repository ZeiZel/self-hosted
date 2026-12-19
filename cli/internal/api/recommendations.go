package api

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
)

// Recommendations require a recent, unambiguous owner and a matching
// container binding. A preview still passes through the normal planner.
func (a *control) recommendations(ctx context.Context, g SessionGrant, rows []costRow) {
	s, err := a.snapshot(g)
	if err != nil || s.Stale {
		return
	}
	instances, err := a.scoped(g)
	if err != nil {
		return
	}
	lookup := map[string]observedWorkload{}
	var reports []resources.Report
	for _, workload := range s.Items {
		key := workload.Name
		if _, ok := lookup[key]; ok {
			lookup[key] = observedWorkload{}
			continue
		}
		lookup[key] = workload
		reports = append(reports, resources.Report{Name: workload.Name, Namespace: g.Namespace, Kind: workload.Kind})
	}
	stats := map[string]resources.Amount{}
	if a.Cost.Prometheus != "" && len(reports) > 0 {
		limited, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		_ = resources.Observe(limited, reports, a.Cost.Prometheus, a.Cost.TokenFile, "", min(720, a.Cost.Hours))
		for _, r := range reports {
			if r.Metrics != nil {
				stats[r.Name] = r.Metrics.P95
			}
		}
	}
	for n := range rows {
		row := &rows[n]
		work := lookup[row.Workload]
		if work.UID == "" {
			continue
		}
		if stat, ok := stats[work.Name]; ok && stat.CPU != nil && stat.Memory != nil {
			row.P95 = fmt.Sprintf("%dm / %.1f MiB", *stat.CPU, float64(*stat.Memory)/(1<<20))
		}
		if len(work.Recommendations) != 1 || work.Recommender == "" {
			continue
		}
		advice := work.Recommendations[0]
		bytes, e := resources.Quantity(advice.Memory, false)
		if e != nil || bytes < 1 || bytes > 1<<60 {
			continue
		}
		qty := fmt.Sprintf("%dMi", (bytes-1)/(1<<20)+1)
		text := fmt.Sprintf("%s · %s · %s", advice.Container, advice.CPU, qty)
		row.Recommendation = &text
		row.RecommendationSource = &work.Recommender
		if !slices.Contains(g.Permissions, "settings:read") || !slices.Contains(g.Permissions, "instances:configure") {
			continue
		}
		for _, i := range instances {
			if i.Release != work.Release || !i.Enabled {
				continue
			}
			pkg, e := settings.Load(a.Repository, i.PackageRef)
			if e != nil {
				continue
			}
			if pkg.Native {
				expected := "/containers/" + advice.Container + "/resources/requests/memory"
				if !strings.HasSuffix(pkg.Bindings["memoryRequest"], expected) {
					continue
				}
			} else if pkg.Bindings["memoryRequest"] == "" {
				continue
			}
			if _, e = a.change(&i, map[string]any{"memoryRequest": qty}); e != nil {
				continue
			}
			row.Instance = instanceID(i)
			row.Suggestion = qty
			row.MeasuredAt = s.ObservedAt.Format(time.RFC3339)
		}
	}
}
