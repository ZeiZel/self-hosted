// Package optimizer computes conservative, review-only placement suggestions.
package optimizer

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"sort"
)

type Node struct {
	Name   string `json:"name"`
	CPU    int64  `json:"cpuMilli"`
	Memory int64  `json:"memoryBytes"`
}
type Placement struct {
	Workload string `json:"workload"`
	Replica  int64  `json:"replica"`
	Node     string `json:"node"`
}
type Plan struct {
	Strategy        string      `json:"strategy"`
	ReservePercent  int64       `json:"reservePercent"`
	Placements      []Placement `json:"placements"`
	Recommendations string      `json:"recommendations"`
}

func Place(strategy string, nodes []Node, work []resources.Report) (Plan, error) {
	reserve := int64(0)
	switch strategy {
	case "minimal":
		reserve = 5
	case "balanced":
		reserve = 15
	case "performance":
		reserve = 30
	case "high-availability":
		reserve = 20
	default:
		return Plan{}, fmt.Errorf("unsupported strategy %q", strategy)
	}
	if len(work) == 0 {
		return Plan{}, fmt.Errorf("no supported workloads supplied")
	}
	if len(nodes) == 0 {
		return Plan{}, fmt.Errorf("no nodes with fresh allocatable observations")
	}
	order := append([]Node(nil), nodes...)
	sort.Slice(order, func(i, j int) bool { return order[i].Name < order[j].Name })
	sort.Slice(work, func(i, j int) bool { return work[i].Namespace+"/"+work[i].Name < work[j].Namespace+"/"+work[j].Name })
	place := func(excluded string) ([]Placement, error) {
		cpu := map[string]int64{}
		mem := map[string]int64{}
		for _, n := range order {
			if n.Name != excluded {
				cpu[n.Name] = n.CPU * (100 - reserve) / 100
				mem[n.Name] = n.Memory * (100 - reserve) / 100
			}
		}
		out := []Placement{}
		for _, w := range work {
			if w.PlacementConstraints {
				return nil, fmt.Errorf("%s: affinity, node constraints or tolerations require an observation-aware planner", w.Name)
			}
			if w.Kind == "DaemonSet" {
				return nil, fmt.Errorf("%s: DaemonSet placement requires node eligibility data", w.Name)
			}
			if w.Replicas == nil || *w.Replicas <= 0 || w.Requests.CPU == nil || w.Requests.Memory == nil {
				return nil, fmt.Errorf("%s: replicas and requests must be known", w.Name)
			}
			n := *w.Replicas
			perCPU := (*w.Requests.CPU + n - 1) / n
			perMemory := (*w.Requests.Memory + n - 1) / n
			for i := int64(0); i < n; i++ {
				chosen := ""
				for _, node := range order {
					if node.Name == excluded {
						continue
					}
					if cpu[node.Name] >= perCPU && mem[node.Name] >= perMemory {
						chosen = node.Name
						break
					}
				}
				if chosen == "" {
					return nil, fmt.Errorf("%s replica %d: insufficient eligible CPU or memory (excluded node %s)", w.Name, i+1, excluded)
				}
				cpu[chosen] -= perCPU
				mem[chosen] -= perMemory
				out = append(out, Placement{w.Namespace + "/" + w.Name, i + 1, chosen})
			}
		}
		return out, nil
	}
	placements, e := place("")
	if e != nil {
		return Plan{}, e
	}
	if strategy == "high-availability" {
		for _, n := range order {
			if _, e = place(n.Name); e != nil {
				return Plan{}, fmt.Errorf("N-1 failure for %s: %w", n.Name, e)
			}
		}
	}
	return Plan{strategy, reserve, placements, "No automatic reductions without historical measurements."}, nil
}
