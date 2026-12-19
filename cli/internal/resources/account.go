// Package resources accounts for workload requests and limits without cluster access.
package resources

import (
	"fmt"
	"io"
	"math/big"
	"strings"

	"gopkg.in/yaml.v3"
)

type Amount struct {
	CPU    *int64 `json:"cpuMilli"`
	Memory *int64 `json:"memoryBytes"`
}
type Container struct {
	Name          string `yaml:"name"`
	RestartPolicy string `yaml:"restartPolicy"`
	Resources     struct {
		Requests map[string]string `yaml:"requests"`
		Limits   map[string]string `yaml:"limits"`
	} `yaml:"resources"`
}
type Pod struct {
	NodeSelector              map[string]string `yaml:"nodeSelector"`
	NodeName                  string            `yaml:"nodeName"`
	Affinity                  any               `yaml:"affinity"`
	Tolerations               []any             `yaml:"tolerations"`
	TopologySpreadConstraints []any             `yaml:"topologySpreadConstraints"`
	Containers                []Container       `yaml:"containers"`
	InitContainers            []Container       `yaml:"initContainers"`
	Overhead                  map[string]string `yaml:"overhead"`
}
type Workload struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Labels    map[string]string `yaml:"labels"`
		Name      string            `yaml:"name"`
		Namespace string            `yaml:"namespace"`
	} `yaml:"metadata"`
	Spec struct {
		Replicas       *int64  `yaml:"replicas"`
		Strategy       Rollout `yaml:"strategy"`
		UpdateStrategy Rollout `yaml:"updateStrategy"`
		Template       struct {
			Spec Pod `yaml:"spec"`
		} `yaml:"template"`
	} `yaml:"spec"`
}
type Report struct {
	Release      string      `json:"release"`
	Components   []Component `json:"containers"`
	PerPod       Amount      `json:"perPodRequests"`
	PeakReplicas *int64      `json:"peakReplicas"`
	PeakRequests Amount      `json:"peakRequests"`
	PeakLimits   Amount      `json:"peakLimits"`
	Recommended  Amount      `json:"recommendedRequests"`
	Placement    Pod         `json:"-"`

	Metrics              *Observation `json:"metrics,omitempty"`
	Name                 string       `json:"name"`
	Namespace            string       `json:"namespace"`
	Kind                 string       `json:"kind"`
	Replicas             *int64       `json:"replicas"`
	Requests             Amount       `json:"requests"`
	Limits               Amount       `json:"limits"`
	Observed             string       `json:"observed"`
	Source               string       `json:"source"`
	PlacementConstraints bool         `json:"placementConstraints"`
}

func Quantity(s string, cpu bool) (int64, error) {
	s = strings.TrimSpace(s)
	mult := big.NewRat(1, 1)
	units := []struct {
		suffix string
		n, d   int64
	}{{"Ki", 1024, 1}, {"Mi", 1048576, 1}, {"Gi", 1073741824, 1}, {"Ti", 1099511627776, 1}, {"K", 1000, 1}, {"M", 1000000, 1}, {"G", 1000000000, 1}, {"m", 1, 1000}, {"u", 1, 1000000}, {"n", 1, 1000000000}}
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			s = strings.TrimSuffix(s, u.suffix)
			mult = big.NewRat(u.n, u.d)
			break
		}
	}
	n, ok := new(big.Rat).SetString(s)
	if !ok || n.Sign() < 0 {
		return 0, fmt.Errorf("invalid resource quantity")
	}
	n.Mul(n, mult)
	if cpu {
		n.Mul(n, big.NewRat(1000, 1))
	}
	v := new(big.Int).Quo(n.Num(), n.Denom())
	if new(big.Int).Mod(n.Num(), n.Denom()).Sign() != 0 {
		v.Add(v, big.NewInt(1))
	}
	if !v.IsInt64() {
		return 0, fmt.Errorf("resource quantity overflow")
	}
	return v.Int64(), nil
}
func sum(a, b *int64) *int64 {
	if a == nil || b == nil {
		return nil
	}
	n := *a + *b
	if n < *a {
		return nil
	}
	return &n
}
func max(a, b *int64) *int64 {
	if a == nil || b == nil {
		return nil
	}
	if *a > *b {
		return a
	}
	return b
}
func zero() *int64               { n := int64(0); return &n }
func add(a, b Amount) Amount     { return Amount{sum(a.CPU, b.CPU), sum(a.Memory, b.Memory)} }
func maximum(a, b Amount) Amount { return Amount{max(a.CPU, b.CPU), max(a.Memory, b.Memory)} }
func amount(m map[string]string) (Amount, error) {
	out := Amount{}
	if x, ok := m["cpu"]; ok {
		n, e := Quantity(x, true)
		if e != nil {
			return out, e
		}
		out.CPU = &n
	}
	if x, ok := m["memory"]; ok {
		n, e := Quantity(x, false)
		if e != nil {
			return out, e
		}
		out.Memory = &n
	}
	return out, nil
}
func calculate(p Pod, limits bool) (Amount, error) {
	running := Amount{zero(), zero()}
	peak := Amount{zero(), zero()}
	for _, c := range p.InitContainers {
		var m map[string]string
		if limits {
			m = c.Resources.Limits
		} else {
			m = c.Resources.Requests
		}
		a, e := amount(m)
		if e != nil {
			return Amount{}, e
		}
		peak = maximum(peak, add(running, a))
		if c.RestartPolicy == "Always" {
			running = add(running, a)
		}
	}
	total := running
	for _, c := range p.Containers {
		var m map[string]string
		if limits {
			m = c.Resources.Limits
		} else {
			m = c.Resources.Requests
		}
		a, e := amount(m)
		if e != nil {
			return Amount{}, e
		}
		total = add(total, a)
	}
	result := maximum(peak, total)
	overhead := Amount{zero(), zero()}
	if x, ok := p.Overhead["cpu"]; ok {
		n, e := Quantity(x, true)
		if e != nil {
			return Amount{}, e
		}
		overhead.CPU = &n
	}
	if x, ok := p.Overhead["memory"]; ok {
		n, e := Quantity(x, false)
		if e != nil {
			return Amount{}, e
		}
		overhead.Memory = &n
	}
	return add(result, overhead), nil
}
func multiply(a *int64, n *int64) *int64 {
	if a == nil || n == nil || *n < 0 {
		return nil
	}
	x := new(big.Int).Mul(big.NewInt(*a), big.NewInt(*n))
	if !x.IsInt64() {
		return nil
	}
	v := x.Int64()
	return &v
}
func Parse(reader io.Reader, source string, nodes *int64) ([]Report, error) {
	dec := yaml.NewDecoder(reader)
	out := []Report{}
	seen := map[string]bool{}
	for {
		var w Workload
		e := dec.Decode(&w)
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, fmt.Errorf("invalid workload manifest: %w", e)
		}
		switch w.Kind {
		case "Deployment", "StatefulSet":
		case "DaemonSet":
			w.Spec.Replicas = nodes
		default:
			continue
		}
		if w.Metadata.Name == "" || len(w.Spec.Template.Spec.Containers) == 0 {
			return nil, fmt.Errorf("incomplete %s workload", w.Kind)
		}
		key := w.Metadata.Namespace + "/" + w.Kind + "/" + w.Metadata.Name
		if seen[key] {
			return nil, fmt.Errorf("duplicate workload %s", key)
		}
		seen[key] = true
		request, e := calculate(w.Spec.Template.Spec, false)
		if e != nil {
			return nil, e
		}
		limit, e := calculate(w.Spec.Template.Spec, true)
		if e != nil {
			return nil, e
		}
		n := w.Spec.Replicas
		peak, e := peakCount(w)
		if e != nil {
			return nil, e
		}
		release := w.Metadata.Labels["app.kubernetes.io/instance"]
		if release == "" {
			release = w.Metadata.Name
		}
		components := []Component{}
		for k, containers := range [][]Container{w.Spec.Template.Spec.InitContainers, w.Spec.Template.Spec.Containers} {
			for _, c := range containers {
				phase := "running"
				if k == 0 {
					phase = "init"
					if c.RestartPolicy == "Always" {
						phase = "sidecar"
					}
				}
				req, _ := amount(c.Resources.Requests)
				lim, _ := amount(c.Resources.Limits)
				components = append(components, Component{c.Name, phase, req, lim})
			}
		}
		out = append(out, Report{Release: release, Components: components, PerPod: request, PeakReplicas: peak, PeakRequests: times(request, peak), PeakLimits: times(limit, peak), Placement: w.Spec.Template.Spec, Name: w.Metadata.Name, Namespace: w.Metadata.Namespace, Kind: w.Kind, Replicas: n, Requests: times(request, n), Limits: times(limit, n), PlacementConstraints: len(w.Spec.Template.Spec.NodeSelector) > 0 || w.Spec.Template.Spec.NodeName != "" || w.Spec.Template.Spec.Affinity != nil || len(w.Spec.Template.Spec.Tolerations) > 0 || len(w.Spec.Template.Spec.TopologySpreadConstraints) > 0, Observed: "unknown", Source: source})
	}
	return out, nil
}
