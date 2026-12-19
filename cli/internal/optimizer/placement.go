// Package optimizer computes reproducible placement recommendations from fresh observations.
package optimizer

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"gopkg.in/yaml.v3"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type Node struct {
	Name              string
	CPU, Memory, Disk int64
	Labels            map[string]string
	Taints            []string
}
type Sizing struct {
	Users, MilliCPUPerUser, BytesPerUser, DiskBytes, MigrationBytes int64
	Architecture, Pin, SpreadBy                                     string
}
type Policy struct {
	ReservePercent int64
	Workloads      map[string]Sizing
}
type Placement struct {
	Workload                         string `json:"workload"`
	Replica                          int64  `json:"replica"`
	Node                             string `json:"node"`
	Surge                            bool   `json:"rolloutOnly"`
	MilliCPU, MemoryBytes, DiskBytes int64
}
type Plan struct {
	Strategy        string              `json:"strategy"`
	ReservePercent  int64               `json:"reservePercent"`
	Placements      []Placement         `json:"placements"`
	Recommendations string              `json:"recommendations"`
	Remaining       map[string]Capacity `json:"freeAfterRollout"`
}
type Capacity struct{ MilliCPU, MemoryBytes, DiskBytes int64 }
type expression struct {
	Key, Operator string
	Values        []string
}
type term struct {
	Labels []expression `yaml:"matchExpressions"`
	Fields []expression `yaml:"matchFields"`
}
type constraints struct {
	Node struct {
		Required *struct {
			Terms []term `yaml:"nodeSelectorTerms"`
		} `yaml:"requiredDuringSchedulingIgnoredDuringExecution"`
	} `yaml:"nodeAffinity"`
	Together map[string]any `yaml:"podAffinity"`
	Apart    map[string]any `yaml:"podAntiAffinity"`
}
type tolerance struct{ Key, Value, Effect, Operator string }
type spread struct {
	Key        string `yaml:"topologyKey"`
	Max        int    `yaml:"maxSkew"`
	Constraint string `yaml:"whenUnsatisfiable"`
}

func decode(v any, to any) bool {
	data, e := yaml.Marshal(v)
	return e == nil && yaml.Unmarshal(data, to) == nil
}
func matches(e expression, v string, exists bool) bool {
	switch e.Operator {
	case "In":
		return exists && slices.Contains(e.Values, v)
	case "NotIn":
		return !exists || !slices.Contains(e.Values, v)
	case "Exists":
		return exists
	case "DoesNotExist":
		return !exists
	case "Lt", "Gt":
		if len(e.Values) != 1 {
			return false
		}
		a, x := strconv.ParseInt(v, 10, 64)
		b, y := strconv.ParseInt(e.Values[0], 10, 64)
		return x == nil && y == nil && (e.Operator == "Lt" && a < b || e.Operator == "Gt" && a > b)
	}
	return false
}
func eligible(n Node, p resources.Pod, s Sizing) string {
	if p.NodeName != "" && p.NodeName != n.Name || s.Pin != "" && s.Pin != n.Name {
		return "node pin"
	}
	if s.Architecture != "" && n.Labels["kubernetes.io/arch"] != s.Architecture {
		return "architecture"
	}
	for k, v := range p.NodeSelector {
		if val, ok := n.Labels[k]; !ok || v != val {
			return "selector " + k
		}
	}
	var tolerations []tolerance
	if !decode(p.Tolerations, &tolerations) {
		return "invalid tolerations"
	}
	for _, taint := range n.Taints {
		pair, effect, _ := strings.Cut(taint, ":")
		key, value, _ := strings.Cut(pair, "=")
		allow := effect == "PreferNoSchedule"
		for _, t := range tolerations {
			if t.Effect != "" && effect != t.Effect {
				continue
			}
			if t.Operator == "Exists" && (t.Key == "" || key == t.Key) || (t.Operator == "Equal" || t.Operator == "") && key == t.Key && value == t.Value {
				allow = true
			}
		}
		if !allow {
			return "taint " + key
		}
	}
	var affinity constraints
	if !decode(p.Affinity, &affinity) {
		return "invalid affinity"
	}
	for _, other := range []map[string]any{affinity.Together, affinity.Apart} {
		if other["requiredDuringSchedulingIgnoredDuringExecution"] != nil {
			return "required inter-pod affinity needs a live scheduler"
		}
	}
	if r := affinity.Node.Required; r != nil {
		anyMatch := false
		for _, term := range r.Terms {
			pass := len(term.Labels)+len(term.Fields) > 0
			for _, e := range term.Labels {
				v, ok := n.Labels[e.Key]
				pass = pass && matches(e, v, ok)
			}
			for _, e := range term.Fields {
				pass = pass && e.Key == "metadata.name" && matches(e, n.Name, true)
			}
			anyMatch = anyMatch || pass
		}
		if !anyMatch {
			return "required node affinity"
		}
	}
	return ""
}
func Place(strategy string, nodes []Node, work []resources.Report) (Plan, error) {
	return Recommend(strategy, nodes, work, Policy{})
}
func Recommend(strategy string, nodes []Node, work []resources.Report, policy Policy) (Plan, error) {
	reserves := map[string]int64{"minimal": 5, "balanced": 15, "performance": 30, "high-availability": 20, "custom": policy.ReservePercent}
	reserve, ok := reserves[strategy]
	if !ok || reserve < 0 || reserve >= 100 {
		return Plan{}, fmt.Errorf("invalid placement strategy or reserve")
	}
	if len(work) == 0 || len(nodes) == 0 {
		return Plan{}, fmt.Errorf("need workload manifests and fresh allocatable node observations")
	}
	nodes = slices.Clone(nodes)
	work = slices.Clone(work)
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Name < nodes[j].Name })
	sort.SliceStable(work, func(i, j int) bool {
		a, b := work[i], work[j]
		if a.PlacementConstraints != b.PlacementConstraints {
			return a.PlacementConstraints
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Namespace+"/"+a.Name < b.Namespace+"/"+b.Name
	})
	place := func(excluded string) (Plan, error) {
		result := Plan{Strategy: strategy, ReservePercent: reserve, Remaining: map[string]Capacity{}, Recommendations: "Peak placement includes rollout replicas. A capacity preview never reduces existing limits."}
		available := func(v int64) int64 { return v/100*(100-reserve) + v%100*(100-reserve)/100 }
		for _, n := range nodes {
			if n.Name == excluded {
				continue
			}
			if _, ok := result.Remaining[n.Name]; ok || n.Name == "" {
				return Plan{}, fmt.Errorf("node identities must be unique")
			}
			result.Remaining[n.Name] = Capacity{available(n.CPU), available(n.Memory), available(n.Disk)}
		}
		for _, w := range work {
			id := w.Namespace + "/" + w.Name
			s := policy.Workloads[id]
			if w.Replicas != nil && *w.Replicas == 0 && w.Kind != "DaemonSet" {
				continue
			}
			if w.PerPod.CPU == nil || w.PerPod.Memory == nil {
				return Plan{}, fmt.Errorf("%s: unknown pod requests", id)
			}
			need := Capacity{*w.PerPod.CPU, *w.PerPod.Memory, s.DiskBytes}
			if s.Users < 0 || s.Users > 100000000 || s.DiskBytes < 0 || s.MigrationBytes < 0 || s.MigrationBytes > math.MaxInt64-s.DiskBytes {
				return Plan{}, fmt.Errorf("%s: invalid tuning inputs", id)
			}
			for cost, rate := range map[*int64]int64{&need.MilliCPU: s.MilliCPUPerUser, &need.MemoryBytes: s.BytesPerUser} {
				if rate < 0 || s.Users > 0 && rate > (math.MaxInt64-*cost)/s.Users {
					return Plan{}, fmt.Errorf("invalid per-user costs for %s", id)
				}
				*cost += rate * s.Users
			}
			need.DiskBytes += s.MigrationBytes
			var spreads []spread
			if !decode(w.Placement.TopologySpreadConstraints, &spreads) {
				return Plan{}, fmt.Errorf("%s: invalid topology constraints", id)
			}
			if s.SpreadBy != "" {
				spreads = append(spreads, spread{s.SpreadBy, 1, "DoNotSchedule"})
			}
			candidates := []Node{}
			reasons := []string{}
			groups := map[string]map[string]int{}
			perNode := map[string]int{}
			for _, n := range nodes {
				if n.Name == excluded {
					continue
				}
				reason := eligible(n, w.Placement, s)
				for _, sp := range spreads {
					if n.Labels[sp.Key] == "" || sp.Max < 1 {
						reason = "topology " + sp.Key
					}
				}
				if reason != "" {
					reasons = append(reasons, n.Name+": "+reason)
					continue
				}
				candidates = append(candidates, n)
				for _, sp := range spreads {
					if groups[sp.Key] == nil {
						groups[sp.Key] = map[string]int{}
					}
					groups[sp.Key][n.Labels[sp.Key]] = 0
				}
			}
			var count, normal int64
			if w.Kind == "DaemonSet" {
				count = int64(len(candidates))
				normal = count
				if w.PeakReplicas != nil && w.Replicas != nil {
					count += *w.PeakReplicas - *w.Replicas
				}
			} else if w.PeakReplicas != nil && w.Replicas != nil {
				count = *w.PeakReplicas
				normal = *w.Replicas
			}
			if count < 1 || count > 100000 {
				return Plan{}, fmt.Errorf("%s: missing eligible replicas or excessive count (%s)", id, strings.Join(reasons, ", "))
			}
			for k := int64(0); k < count; k++ {
				chosen := -1
				score := math.Inf(1)
				blocked := slices.Clone(reasons)
				for ix, n := range candidates {
					left := result.Remaining[n.Name]
					reason := ""
					switch {
					case w.Kind == "DaemonSet" && k < normal && perNode[n.Name] > 0:
						reason = "already assigned"
					case left.MilliCPU < need.MilliCPU:
						reason = fmt.Sprintf("short %dm CPU", need.MilliCPU-left.MilliCPU)
					case left.MemoryBytes < need.MemoryBytes:
						reason = fmt.Sprintf("short %d bytes RAM", need.MemoryBytes-left.MemoryBytes)
					case left.DiskBytes < need.DiskBytes:
						reason = fmt.Sprintf("short %d bytes storage", need.DiskBytes-left.DiskBytes)
					}
					spreadPenalty := 0
					for _, sp := range spreads {
						domains := groups[sp.Key]
						lowest := math.MaxInt
						for _, v := range domains {
							lowest = min(lowest, v)
						}
						delta := domains[n.Labels[sp.Key]] + 1 - lowest
						if delta > sp.Max && sp.Constraint == "DoNotSchedule" {
							reason = "topology skew " + sp.Key
						}
						spreadPenalty += delta
					}
					if reason != "" {
						blocked = append(blocked, n.Name+": "+reason)
						continue
					}
					cost := float64(left.MilliCPU-need.MilliCPU)/float64(n.CPU) + float64(left.MemoryBytes-need.MemoryBytes)/float64(n.Memory)
					if strategy != "minimal" {
						cost = -cost + float64(perNode[n.Name])*2
					}
					cost += float64(spreadPenalty) * 3
					if cost < score {
						score = cost
						chosen = ix
					}
				}
				if chosen < 0 {
					return Plan{}, fmt.Errorf("%s replica %d: %s", id, k+1, strings.Join(blocked, ", "))
				}
				n := candidates[chosen]
				perNode[n.Name]++
				left := result.Remaining[n.Name]
				result.Remaining[n.Name] = Capacity{left.MilliCPU - need.MilliCPU, left.MemoryBytes - need.MemoryBytes, left.DiskBytes - need.DiskBytes}
				for _, sp := range spreads {
					groups[sp.Key][n.Labels[sp.Key]]++
				}
				result.Placements = append(result.Placements, Placement{id, k + 1, n.Name, k >= normal, need.MilliCPU, need.MemoryBytes, need.DiskBytes})
			}
		}
		return result, nil
	}
	out, err := place("")
	if err != nil {
		return Plan{}, err
	}
	if strategy == "high-availability" {
		for _, n := range nodes {
			if _, e := place(n.Name); e != nil {
				return Plan{}, fmt.Errorf("N-1 failure for %s: %w", n.Name, e)
			}
		}
	}
	return out, nil
}
