// Package dependencies resolves release requirements without deploying them.
package dependencies

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/profiles"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
)

type Release struct {
	Platform          []string          `json:"platform,omitempty"`
	ID                string            `json:"id"`
	Package           string            `json:"package"`
	Version           string            `json:"version"`
	Needs             []string          `json:"needs"`
	Reason            string            `json:"reason"`
	ChartDependencies []ChartDependency `json:"chartDependencies,omitempty"`
	DisableBundled    []string          `json:"disableBundled,omitempty"`
}

// Resolve returns a stable topological order, closing over legacy release needs.
func Resolve(c *catalog.Catalog, state *instances.State, cluster string, providers map[string]Provider) ([]Release, error) {
	return resolve(c, state, cluster, providers, map[string][]string{})
}

type ProviderUsage struct {
	Provider      Provider `json:"provider"`
	Consumers     []string `json:"consumers"`
	Unused        bool     `json:"unused"`
	LocalCapacity bool     `json:"localCapacity"`
	Preserved     bool     `json:"preserved"`
}
type Resolution struct {
	Releases  []Release       `json:"releases"`
	Providers []ProviderUsage `json:"providers"`
}

func ResolveDetailed(c *catalog.Catalog, state *instances.State, cluster string, providers map[string]Provider) (Resolution, error) {
	usage := map[string][]string{}
	releases, e := resolve(c, state, cluster, providers, usage)
	if e != nil {
		return Resolution{}, e
	}
	ids := make([]string, 0, len(providers))
	for id := range providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := Resolution{Releases: releases, Providers: []ProviderUsage{}}
	for _, id := range ids {
		consumers := usage[id]
		sort.Strings(consumers)
		out.Providers = append(out.Providers, ProviderUsage{Provider: providers[id], Consumers: consumers, Unused: len(consumers) == 0, LocalCapacity: providers[id].Mode != "external", Preserved: true})
	}
	return out, nil
}
func resolve(c *catalog.Catalog, state *instances.State, cluster string, providers map[string]Provider, usage map[string][]string) ([]Release, error) {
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
	redisUse := map[string]string{}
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
		fresh := state.FreshClusters[cluster]
		if fresh && profiles.RetainedPackage(i.PackageRef) {
			return fmt.Errorf("%s is retained only for an existing installation", id)
		}
		e, ok := c.Legacy[i.PackageRef]
		if !ok {
			e = catalog.LegacyEntry{}
		}
		reqs, err := requirements(c, i)
		if err != nil {
			return err
		}
		fields := i.Settings
		for _, req := range reqs {
			if req.EnabledWhen != "" {
				pkg, e := settings.Load(c.Root, i.PackageRef)
				if e != nil {
					return fmt.Errorf("%s: dependency condition needs a settings schema: %w", id, e)
				}
				profile, e := settings.ProfileValues(c.Root, i.Profile, i.PackageRef)
				if e != nil {
					return e
				}
				fields, e = settings.Resolve(pkg, profile, i.Settings)
				if e != nil {
					return e
				}
				if e = settings.ValidatePartial(pkg.Schema, fields, "settings"); e != nil {
					return e
				}
				break
			}
		}
		providerNeeds := []string{}
		activeCapabilities := map[string]bool{}
		disabled := []string{}
		explicitDisabled := map[string]string{}
		seenRequirements := map[string]bool{}
		for _, req := range reqs {
			if req.Capability == "" || seenRequirements[req.Capability] {
				return fmt.Errorf("%s: duplicate or empty capability requirement", id)
			}
			seenRequirements[req.Capability] = true
			active, err := enabled(req, fields)
			if err != nil {
				return fmt.Errorf("%s: %w", id, err)
			}
			if !active && req.EnabledWhen == "" && req.Required != nil && !*req.Required && i.Providers[req.Capability] != "" {
				active = true
			}
			if !active {
				continue
			}
			provider, err := chooseProvider(providers, i.Providers[req.Capability], req)
			if err != nil {
				return fmt.Errorf("%s -> capability %s: %w", id, req.Capability, err)
			}
			usage[provider.ID] = append(usage[provider.ID], id)
			activeCapabilities[req.Capability] = true
			if req.DisableBundled != "" {
				if !strings.HasPrefix(req.DisableBundled, "/") {
					return fmt.Errorf("%s: invalid bundled dependency pointer", id)
				}
				disabled = append(disabled, req.DisableBundled)
				explicitDisabled[req.Capability] = req.DisableBundled
			}
			if provider.Mode == "dedicated" {
				if previous, ok := dedicated[provider.ID]; ok && previous != id {
					return fmt.Errorf("%s -> capability %s: dedicated provider already assigned to %s", id, req.Capability, previous)
				}
				dedicated[provider.ID] = id
			}
			if provider.Mode != "external" {
				providerNeeds = append(providerNeeds, provider.Release)
			}
		}
		charts, autoDisable, err := chartDependencies(c, i, activeCapabilities, explicitDisabled)
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
		disabled = append(disabled, autoDisable...)
		sort.Strings(disabled)
		disabled = unique(disabled)
		stateByID[id] = 1
		stack = append(stack, id)
		needs := append([]string{}, providerNeeds...)
		platform := []string{}
		if fresh && i.PackageRef == "gitlab" {
			platform = append(platform, "seaweedfs")
		}
		for _, previous := range e.Needs {
			if fresh {
				switch previous {
				case "service/consul":
					continue
				case "service/vault":
					platform = append(platform, "openbao")
					continue
				case "db/minio", "db/valkey":
					if i.Providers[map[string]string{"db/minio": "s3", "db/valkey": "redis"}[previous]] == "" {
						platform = append(platform, map[string]string{"db/minio": "seaweedfs", "db/valkey": "redis"}[previous])
						continue
					}
				}
			}
			capability := map[string]string{"db/valkey": "redis", "db/minio": "s3"}[previous]
			selected := i.Providers[capability]
			if capability == "" || selected == "" {
				needs = append(needs, previous)
				continue
			}
			provider, found := providers[selected]
			if !found || provider.Capability != capability || provider.Release == previous {
				return fmt.Errorf("%s requires a replacement %s provider", id, capability)
			}
			_, use, err := CutoverValues(c.Root, i, provider)
			if err != nil {
				return err
			}
			if capability == "redis" {
				if prior := redisUse[selected]; prior != "" && prior != use {
					return fmt.Errorf("%s cannot mix cache and durable consumers", selected)
				}
				redisUse[selected] = use
			}
			if provider.Mode == "dedicated" {
				if prior := dedicated[selected]; prior != "" && prior != id {
					return fmt.Errorf("%s already has a dedicated consumer", selected)
				}
				dedicated[selected] = id
			}
			if !activeCapabilities[capability] {
				usage[selected] = append(usage[selected], id)
			}
			if provider.Mode != "external" {
				needs = append(needs, provider.Release)
			}
		}
		if len(platform) > 0 {
			needs = append(needs, "default/namespaces")
		}
		sort.Strings(needs)
		needs = unique(needs)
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
		ordered = append(ordered, Release{Platform: platform, ID: id, Package: i.PackageRef, Version: i.Version, Needs: needs, Reason: reason, ChartDependencies: charts, DisableBundled: disabled})
		return nil
	}
	for _, id := range names {
		if err := visit(id, "selected"); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

func unique(items []string) []string {
	out := items[:0]
	for _, x := range items {
		if len(out) == 0 || out[len(out)-1] != x {
			out = append(out, x)
		}
	}
	return out
}
func chooseProvider(providers map[string]Provider, selected string, req Requirement) (Provider, error) {
	if req.Mode != "" && req.Mode != "auto" && req.Mode != "shared" && req.Mode != "dedicated" && req.Mode != "external" {
		return Provider{}, fmt.Errorf("invalid provider mode")
	}
	candidates := []Provider{}
	for id, p := range providers {
		if p.ID == "" {
			p.ID = id
		}
		if selected != "" && id != selected {
			continue
		}
		if p.Capability != req.Capability {
			continue
		}
		if req.Mode != "" && req.Mode != "auto" && req.Mode != p.Mode {
			continue
		}
		if req.Version != "" {
			ok, e := Satisfies(p.Version, req.Version)
			if e != nil {
				return Provider{}, fmt.Errorf("invalid version constraint")
			}
			if !ok {
				continue
			}
		}
		candidates = append(candidates, p)
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })
	if len(candidates) == 0 {
		return Provider{}, fmt.Errorf("no matching provider; choose an available mode and compatible version")
	}
	if len(candidates) > 1 {
		return Provider{}, fmt.Errorf("multiple providers match; select one explicitly")
	}
	return candidates[0], nil
}
