package resources

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

type Rollout struct {
	Type    string `yaml:"type"`
	Rolling struct {
		Surge string `yaml:"maxSurge"`
	} `yaml:"rollingUpdate"`
}
type Component struct {
	Name     string `json:"name"`
	Phase    string `json:"phase"`
	Requests Amount `json:"requests"`
	Limits   Amount `json:"limits"`
}
type ServiceTotal struct {
	Namespace  string   `json:"namespace"`
	Release    string   `json:"release"`
	Requests   Amount   `json:"requests"`
	Limits     Amount   `json:"limits"`
	Peak       Amount   `json:"peakRequests"`
	PeakLimits Amount   `json:"peakLimits"`
	Workloads  []Report `json:"workloads"`
}

func peakCount(w Workload) (*int64, error) {
	if w.Spec.Replicas == nil {
		return nil, nil
	}
	n := *w.Spec.Replicas
	if n < 0 || n > math.MaxInt32 {
		return nil, fmt.Errorf("invalid replica count for %s", w.Metadata.Name)
	}
	if n == 0 || w.Kind == "StatefulSet" {
		return &n, nil
	}
	strategy := w.Spec.Strategy
	if w.Kind == "DaemonSet" {
		strategy = w.Spec.UpdateStrategy
	}
	if strategy.Type == "Recreate" || strategy.Type == "OnDelete" {
		return &n, nil
	}
	surge := strategy.Rolling.Surge
	if surge == "" {
		if w.Kind == "DaemonSet" {
			surge = "0"
		} else {
			surge = "25%"
		}
	}
	v, e := strconv.ParseInt(strings.TrimSuffix(surge, "%"), 10, 32)
	if e != nil || v < 0 {
		return nil, fmt.Errorf("invalid rollout surge for %s", w.Metadata.Name)
	}
	if strings.HasSuffix(surge, "%") {
		if v > 100 {
			return nil, fmt.Errorf("surge exceeds 100 percent")
		}
		v = (v*n + 99) / 100
	}
	n += v
	return &n, nil
}
func times(a Amount, n *int64) Amount {
	if n != nil && *n == 0 {
		return Amount{zero(), zero()}
	}
	return Amount{multiply(a.CPU, n), multiply(a.Memory, n)}
}
func ByService(rows []Report) []ServiceTotal {
	index := map[string]*ServiceTotal{}
	keys := []string{}
	for _, r := range rows {
		key := r.Namespace + "/" + r.Release
		t := index[key]
		if t == nil {
			z := Amount{zero(), zero()}
			t = &ServiceTotal{Namespace: r.Namespace, Release: r.Release, Requests: z, Limits: z, Peak: z, PeakLimits: z}
			index[key] = t
			keys = append(keys, key)
		}
		t.Requests = add(t.Requests, r.Requests)
		t.Limits = add(t.Limits, r.Limits)
		t.Peak = add(t.Peak, r.PeakRequests)
		t.PeakLimits = add(t.PeakLimits, r.PeakLimits)
		t.Workloads = append(t.Workloads, r)
	}
	sort.Strings(keys)
	out := []ServiceTotal{}
	for _, key := range keys {
		out = append(out, *index[key])
	}
	return out
}
func Display(a Amount) string {
	cpu, mem := "unknown", "unknown"
	if a.CPU != nil {
		cpu = fmt.Sprintf("%dm", *a.CPU)
	}
	if a.Memory != nil {
		mem = fmt.Sprintf("%.1f MiB", float64(*a.Memory)/(1<<20))
	}
	return cpu + " / " + mem
}
func Recommendation(o *Observation) Amount {
	if o == nil {
		return Amount{}
	}
	extra := int64(20)
	if o.OOM != nil && *o.OOM > 0 {
		extra = 50
	}
	adjust := func(v *int64) *int64 {
		if v == nil || *v < 1 || *v > (math.MaxInt64-99)/(100+extra) {
			return nil
		}
		x := (*v*(100+extra) + 99) / 100
		return &x
	}
	return Amount{adjust(o.P95.CPU), adjust(o.P95.Memory)}
}
