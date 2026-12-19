package commands

import (
	"context"
	"fmt"
	"math"

	"github.com/ZeiZel/self-hosted/cli/internal/dependencies"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/optimizer"
	"github.com/ZeiZel/self-hosted/cli/internal/resources"
)

type wizardResources struct {
	rows            []resources.Report
	policy          optimizer.Policy
	recommendations map[string]map[string]string
	source          string
	strategy        string
}

func loadWizardResources(ctx context.Context, o placementInput, prometheus, token string, hours int) (wizardResources, error) {
	out := wizardResources{recommendations: map[string]map[string]string{}, strategy: o.Strategy}
	if o.File == "" {
		if prometheus != "" {
			return out, fmt.Errorf("Prometheus comparison requires --file with rendered workloads")
		}
		return out, nil
	}
	rows, policy, e := o.resolve()
	if e != nil {
		return out, e
	}
	out.rows, out.policy, out.source = rows, policy, o.File
	if prometheus == "" {
		return out, nil
	}
	if hours < 24 {
		return out, fmt.Errorf("recommendations require at least 24 hours of history")
	}
	if e = resources.Observe(ctx, out.rows, prometheus, token, "", hours); e != nil {
		return out, e
	}
	for _, r := range out.rows {
		if r.Replicas == nil || *r.Replicas <= 0 || r.Metrics == nil || r.Observed != "available" {
			continue
		}
		rec := resources.Recommendation(r.Metrics)
		fields := map[string]string{}
		if rec.CPU != nil && *rec.CPU > 0 {
			n := (*rec.CPU-1)/(*r.Replicas) + 1
			fields["cpuRequest"] = fmt.Sprintf("%dm", n)
		}
		if rec.Memory != nil && *rec.Memory > 0 && *rec.Memory < math.MaxInt64-(1<<20) {
			n := ((*rec.Memory-1)/(*r.Replicas)/(1<<20) + 1)
			fields["memoryRequest"] = fmt.Sprintf("%dMi", n)
		}
		out.recommendations[r.Namespace+"/"+r.Release] = fields
	}
	return out, nil
}
func wizardAmount(a resources.Amount) string {
	cpu, mem := "unknown", "unknown"
	if a.CPU != nil {
		cpu = fmt.Sprintf("%dm", *a.CPU)
	}
	if a.Memory != nil {
		mem = fmt.Sprintf("%.1f MiB", float64(*a.Memory)/(1<<20))
	}
	return cpu + " / " + mem
}
func (r wizardResources) packageImpact(state *instances.State, cluster, packageID string) string {
	if len(r.rows) == 0 {
		return "unknown"
	}
	used := map[string]bool{}
	for _, i := range state.Instances {
		if i.Cluster == cluster && i.PackageRef == packageID {
			used[i.Namespace+"/"+i.Release] = true
		}
	}
	var cpu, mem int64
	found := false
	for _, row := range r.rows {
		if !used[row.Namespace+"/"+row.Release] {
			continue
		}
		if row.Requests.CPU == nil || row.Requests.Memory == nil {
			return "unknown"
		}
		if *row.Requests.CPU > math.MaxInt64-cpu || *row.Requests.Memory > math.MaxInt64-mem {
			return "unknown"
		}
		cpu += *row.Requests.CPU
		mem += *row.Requests.Memory
		found = true
	}
	if !found {
		return "unknown"
	}
	return wizardAmount(resources.Amount{CPU: &cpu, Memory: &mem})
}
func (r wizardResources) placement(state *instances.State, cluster string, ordered []dependencies.Release, edits []map[string]any) (any, string) {
	if len(r.rows) == 0 {
		return nil, "no rendered workload baseline"
	}
	for _, edit := range edits {
		if _, ok := edit["action"]; ok {
			return nil, "settings changed; render the candidate before estimating capacity"
		}
	}
	desired := map[string]bool{}
	for _, release := range ordered {
		desired[release.ID] = true
	}
	selected := []resources.Report{}
	found := map[string]bool{}
	for _, row := range r.rows {
		id := row.Namespace + "/" + row.Release
		if !desired[id] {
			continue
		}
		for _, i := range state.Instances {
			if i.Cluster == cluster && i.Namespace == row.Namespace && i.Release == row.Release && i.Replicas != nil && (row.Replicas == nil || int64(*i.Replicas) != *row.Replicas) {
				return nil, "rendered baseline differs from desired replicas"
			}
		}
		selected = append(selected, row)
		found[id] = true
	}
	if len(selected) == 0 {
		return nil, "no rendered workload matches the selection"
	}
	for id := range desired {
		if !found[id] {
			return nil, "rendered baseline does not cover every selected release"
		}
	}
	nodes, e := capacityNodes()
	if e != nil {
		return nil, "node capacity observations are unavailable"
	}
	plan, e := optimizer.Recommend(r.strategy, nodes, selected, r.policy)
	if e != nil {
		return nil, e.Error()
	}
	return plan, "baseline estimate; review before deployment"
}
