// Package runner calculates capacity for GitLab Runner pools.
package runner

import (
	"fmt"
	"math"
)

// Resources uses millicores and bytes so that arithmetic is unambiguous.
type Resources struct{ CPU, Memory, Ephemeral int64 }
type Container struct{ Requests, Limits Resources }
type Pool struct {
	Name          string
	Managed       bool
	External      bool
	Managers      int64
	Concurrent    int64
	Limit         int64
	Tags          []string
	Protected     bool
	Privileged    bool
	Build, Helper Container
	Services      []Container
}
type Capacity struct {
	Jobs             int64
	Requests, Limits Resources
}

func validResources(r Resources) bool { return r.CPU >= 0 && r.Memory >= 0 && r.Ephemeral >= 0 }
func add(a, b Resources) (Resources, error) {
	if !validResources(a) || !validResources(b) || a.CPU > math.MaxInt64-b.CPU || a.Memory > math.MaxInt64-b.Memory || a.Ephemeral > math.MaxInt64-b.Ephemeral {
		return Resources{}, fmt.Errorf("invalid or overflowing resources")
	}
	return Resources{a.CPU + b.CPU, a.Memory + b.Memory, a.Ephemeral + b.Ephemeral}, nil
}
func multiply(a Resources, n int64) (Resources, error) {
	if n < 0 || !validResources(a) || (n > 0 && (a.CPU > math.MaxInt64/n || a.Memory > math.MaxInt64/n || a.Ephemeral > math.MaxInt64/n)) {
		return Resources{}, fmt.Errorf("invalid or overflowing capacity")
	}
	return Resources{a.CPU * n, a.Memory * n, a.Ephemeral * n}, nil
}
func validateContainer(c Container) error {
	if !validResources(c.Requests) || !validResources(c.Limits) || c.Requests.CPU > c.Limits.CPU || c.Requests.Memory > c.Limits.Memory || c.Requests.Ephemeral > c.Limits.Ephemeral {
		return fmt.Errorf("invalid container resource requests or limits")
	}
	return nil
}

// Peak returns capacity assuming every manager can run its configured maximum.
func (p Pool) Peak() (Capacity, error) {
	if p.Name == "" || p.Managed == p.External || p.Managers <= 0 || p.Concurrent <= 0 || p.Limit < 0 {
		return Capacity{}, fmt.Errorf("invalid runner pool configuration")
	}
	if p.Name == "deploy" && !p.Protected {
		return Capacity{}, fmt.Errorf("deployment runners must be protected")
	}
	perManager := p.Concurrent
	if p.Limit > 0 && p.Limit < perManager {
		perManager = p.Limit
	}
	if perManager > math.MaxInt64/p.Managers {
		return Capacity{}, fmt.Errorf("runner concurrency overflows")
	}
	jobs := perManager * p.Managers
	containers := append([]Container{p.Build, p.Helper}, p.Services...)
	var requests, limits Resources
	for _, c := range containers {
		if err := validateContainer(c); err != nil {
			return Capacity{}, err
		}
		var err error
		requests, err = add(requests, c.Requests)
		if err != nil {
			return Capacity{}, err
		}
		limits, err = add(limits, c.Limits)
		if err != nil {
			return Capacity{}, err
		}
	}
	requests, err := multiply(requests, jobs)
	if err != nil {
		return Capacity{}, err
	}
	limits, err = multiply(limits, jobs)
	if err != nil {
		return Capacity{}, err
	}
	return Capacity{Jobs: jobs, Requests: requests, Limits: limits}, nil
}
