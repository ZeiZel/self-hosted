// Package dependencies resolves release requirements without deploying them.
package dependencies

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
)

type Release struct {
	ID      string   `json:"id"`
	Package string   `json:"package"`
	Version string   `json:"version"`
	Needs   []string `json:"needs"`
	Reason  string   `json:"reason"`
}

// Resolve returns a stable topological order, closing over legacy release needs.
func Resolve(c *catalog.Catalog, state *instances.State, cluster string, providers map[string]Provider) ([]Release, error) {
	lookup := map[string]instances.Instance{}
	names := []string{}
	for _, i := range state.Instances {
		if i.Cluster != cluster {
			continue
		}
		id := i.Namespace + "/" + i.Release
		if _, exists := lookup[id]; exists {
			return nil, fmt.Errorf("duplicate release %s", id)
		}
		lookup[id] = i
		if i.Enabled {
			names = append(names, id)
		}
	}
	sort.Strings(names)
	stateByID := map[string]int{}
	stack := []string{}
	ordered := []Release{}
	dedicated := map[string]string{}
	var visit func(string, string) error
	visit = func(id, reason string) error {
		if stateByID[id] == 2 {
			return nil
		}
		if stateByID[id] == 1 {
			return fmt.Errorf("dependency cycle: %s", strings.Join(append(append([]string{}, stack...), id), " -> "))
		}
		i, ok := lookup[id]
		if !ok {
			return fmt.Errorf("dependency %s required by %s is missing", id, reason)
		}
		e, ok := c.Legacy[i.PackageRef]
		if !ok {
			e = catalog.LegacyEntry{}
		}
		reqs, err := requirements(c, i)
		if err != nil {
			return err
		}
		providerNeeds := []string{}
		for _, req := range reqs {
			active, err := enabled(req, i.Settings)
			if err != nil {
				return fmt.Errorf("%s: %w", id, err)
			}
			if !active {
				continue
			}
			provider, ok := providers[req.Capability]
			if !ok {
				return fmt.Errorf("%s -> capability %s: provider is missing", id, req.Capability)
			}
			if req.Mode != "" && req.Mode != "auto" && req.Mode != provider.Mode {
				return fmt.Errorf("%s -> capability %s: provider mode conflict", id, req.Capability)
			}
			if req.Version != "" && req.Version != provider.Version {
				return fmt.Errorf("%s -> capability %s: provider version conflict", id, req.Capability)
			}
			if provider.Mode == "dedicated" {
				if previous, ok := dedicated[req.Capability]; ok && previous != id {
					return fmt.Errorf("%s -> capability %s: dedicated provider already assigned to %s", id, req.Capability, previous)
				}
				dedicated[req.Capability] = id
			}
			if provider.Mode != "external" {
				providerNeeds = append(providerNeeds, provider.Release)
			}
		}
		stateByID[id] = 1
		stack = append(stack, id)
		needs := append(append([]string{}, e.Needs...), providerNeeds...)
		sort.Strings(needs)
		for _, need := range needs {
			if !strings.Contains(need, "/") {
				return fmt.Errorf("%s: dependency %q must include its namespace", id, need)
			}
			if err := visit(need, id); err != nil {
				return err
			}
		}
		stack = stack[:len(stack)-1]
		stateByID[id] = 2
		ordered = append(ordered, Release{ID: id, Package: i.PackageRef, Version: i.Version, Needs: needs, Reason: reason})
		return nil
	}
	for _, id := range names {
		if err := visit(id, "selected"); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}
