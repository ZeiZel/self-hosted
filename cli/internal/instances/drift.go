package instances

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

type ObservedRelease struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Status    string `json:"status"`
	Chart     string `json:"chart"`
	Revision  string `json:"revision"`
}
type Observation struct {
	Cluster     string            `json:"cluster"`
	Environment string            `json:"environment"`
	Context     string            `json:"context"`
	ObservedAt  string            `json:"observedAt"`
	Releases    []ObservedRelease `json:"releases"`
}
type Drift struct {
	Namespace      string `json:"namespace"`
	Release        string `json:"release"`
	DesiredEnabled bool   `json:"desiredEnabled"`
	DesiredVersion string `json:"desiredVersion"`
	ObservedStatus string `json:"observedStatus"`
	ObservedChart  string `json:"observedChart,omitempty"`
	State          string `json:"state"`
}

func ReadObservation(path, cluster, environment, context string) (Observation, error) {
	var o Observation
	info, e := os.Lstat(path)
	if e != nil {
		return o, e
	}
	if !info.Mode().IsRegular() || info.Size() > 10<<20 {
		return o, fmt.Errorf("invalid observation file")
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return o, e
	}
	if json.Unmarshal(data, &o) != nil {
		return o, fmt.Errorf("invalid observation JSON")
	}
	if o.Cluster != cluster || o.Environment != environment || o.Context != context {
		return o, fmt.Errorf("observation context does not match desired state")
	}
	t, e := time.Parse(time.RFC3339, o.ObservedAt)
	if e != nil || time.Since(t) > 24*time.Hour || t.After(time.Now().Add(time.Minute)) {
		return o, fmt.Errorf("observation is missing, stale or has an invalid timestamp")
	}
	seen := map[string]bool{}
	for _, r := range o.Releases {
		if !safe.MatchString(r.Namespace) || !safe.MatchString(r.Name) {
			return o, fmt.Errorf("invalid observed release identity")
		}
		key := r.Namespace + "/" + r.Name
		if seen[key] {
			return o, fmt.Errorf("duplicate observed release %s", key)
		}
		seen[key] = true
	}
	return o, nil
}
func Compare(state *State, cluster string, observation Observation) []Drift {
	observed := map[string]ObservedRelease{}
	for _, r := range observation.Releases {
		observed[r.Namespace+"/"+r.Name] = r
	}
	out := []Drift{}
	for _, i := range state.Instances {
		if i.Cluster != cluster {
			continue
		}
		r, exists := observed[i.Namespace+"/"+i.Release]
		d := Drift{Namespace: i.Namespace, Release: i.Release, DesiredEnabled: i.Enabled, DesiredVersion: i.Version, ObservedStatus: "absent", State: "in-sync"}
		if exists {
			d.ObservedStatus = r.Status
			d.ObservedChart = r.Chart
		}
		switch {
		case i.Enabled && !exists:
			d.State = "missing"
		case !i.Enabled && exists:
			d.State = "retained"
		case i.Enabled && r.Status != "deployed":
			d.State = "not-ready"
		case i.Enabled && r.Chart == "":
			d.State = "version-unknown"
		case i.Enabled && !strings.HasSuffix(r.Chart, "-"+strings.TrimPrefix(i.Version, "v")):
			d.State = "version-drift"
		}
		out = append(out, d)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Namespace+"/"+out[a].Release < out[b].Namespace+"/"+out[b].Release })
	return out
}
