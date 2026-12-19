package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

type recommendation struct {
	Container string `json:"container"`
	CPU       string `json:"cpu"`
	Memory    string `json:"memory"`
}
type observedWorkload struct {
	Name               string           `json:"name"`
	Kind               string           `json:"kind"`
	Release            string           `json:"release"`
	UID                string           `json:"uid"`
	Desired            *int             `json:"desired"`
	Ready              *int             `json:"ready"`
	Generation         *int             `json:"generation"`
	ObservedGeneration *int             `json:"observedGeneration"`
	NodePool           string           `json:"nodePool"`
	Recommender        string           `json:"recommender"`
	Recommendations    []recommendation `json:"recommendations"`
}
type snapshot struct {
	Environment, Cluster, Namespace string
	ObservedAt                      time.Time          `json:"observedAt"`
	Stale                           bool               `json:"stale"`
	Items                           []observedWorkload `json:"items"`
}

func (c ServerConfig) snapshot(g SessionGrant) (snapshot, error) {
	var s snapshot
	name := fmt.Sprintf("%s.%s.%s.json", c.Cluster, g.Environment, g.Namespace)
	if !filepath.IsAbs(c.Observations) || !regexp.MustCompile("^[a-z0-9-]+[.][a-z0-9-]+[.][a-z0-9-]+[.]json$").MatchString(name) {
		return s, ErrUnavailable
	}
	f, e := os.Open(filepath.Join(c.Observations, name))
	if e != nil {
		return s, ErrUnavailable
	}
	defer f.Close()
	if json.NewDecoder(io.LimitReader(f, 8<<20)).Decode(&s) != nil || s.Cluster != c.Cluster || s.Environment != g.Environment || s.Namespace != g.Namespace || s.ObservedAt.IsZero() {
		return snapshot{}, ErrUnavailable
	}
	age := time.Since(s.ObservedAt)
	s.Stale = age > 15*time.Minute || age < -time.Minute
	return s, nil
}
func (a *control) observed(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	s, e := a.snapshot(g)
	if e != nil {
		problem(w, 503, "No workload observation for this scope")
		return
	}
	respond(w, 200, s)
}
