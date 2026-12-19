package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/dependencies"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/profiles"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
	"github.com/charmbracelet/huh"
	"gopkg.in/yaml.v3"
)

func copyWizardState(source *instances.State) (*instances.State, error) {
	out := *source
	out.Instances = append([]instances.Instance(nil), source.Instances...)
	if source.Options != nil {
		out.Options = map[string]instances.ClusterOptions{}
		for cluster, options := range source.Options {
			copy := options
			if options.Telemetry.Components != nil {
				copy.Telemetry.Components = map[string]instances.ObservabilityComponent{}
				for name, component := range options.Telemetry.Components {
					copy.Telemetry.Components[name] = component
				}
			}
			copy.Backup.VeleroScheduleNamespaces = append([]string(nil), options.Backup.VeleroScheduleNamespaces...)
			out.Options[cluster] = copy
		}
	}
	for n := range out.Instances {
		i := &out.Instances[n]
		if i.Settings != nil {
			b, e := json.Marshal(i.Settings)
			if e != nil {
				return nil, e
			}
			if e = json.Unmarshal(b, &i.Settings); e != nil {
				return nil, e
			}
		}
		if i.Providers != nil {
			m := map[string]string{}
			for k, v := range i.Providers {
				m[k] = v
			}
			i.Providers = m
		}
		if i.Optimization != nil {
			x := *i.Optimization
			x.Locked = append([]string(nil), i.Optimization.Locked...)
			i.Optimization = &x
		}
	}
	return &out, nil
}
func wizardNamespace(c *catalog.Catalog, id string) string {
	if legacy, ok := c.Legacy[id]; ok {
		return legacy.Namespace
	}
	for _, pkg := range c.Packages {
		if pkg.ID != id {
			continue
		}
		for _, origin := range pkg.Origins {
			if filepath.Base(origin.Path) != "selfhost.yaml" {
				continue
			}
			b, e := os.ReadFile(origin.Path)
			if e != nil {
				return ""
			}
			var m struct {
				Spec struct {
					Deployment struct {
						Namespace string `yaml:"namespace"`
					} `yaml:"deployment"`
				} `yaml:"spec"`
			}
			if yaml.Unmarshal(b, &m) == nil {
				return m.Spec.Deployment.Namespace
			}
		}
	}
	return ""
}
func createWizardInstance(g *Global, c *catalog.Catalog, p profiles.Info) (instances.Instance, error) {
	item := instances.Instance{Cluster: g.Cluster, Environment: g.Environment, Release: p.ID, PackageRef: p.ID, Version: p.Version, Enabled: true, Namespace: wizardNamespace(c, p.ID)}
	validate := func(_ string) error {
		s := &instances.State{APIVersion: "selfhost.io/v1alpha1", Instances: []instances.Instance{item}}
		return instances.Validate(s, g.Environment)
	}
	form := huh.NewForm(huh.NewGroup(huh.NewInput().Title("Namespace for "+p.ID).Value(&item.Namespace).Validate(validate), huh.NewInput().Title("Release name for "+p.ID).Value(&item.Release).Validate(validate)))
	if e := form.Run(); e != nil {
		return instances.Instance{}, e
	}
	if e := validate(""); e != nil {
		return instances.Instance{}, e
	}
	return item, nil
}
func wizardProviders(catalogInfo []profiles.Info, state *instances.State, cluster string, providers map[string]dependencies.Provider) error {
	info := map[string]profiles.Info{}
	for _, p := range catalogInfo {
		info[p.ID] = p
	}
	ids := make([]string, 0, len(providers))
	for id := range providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for n := range state.Instances {
		item := &state.Instances[n]
		if item.Cluster != cluster || !item.Enabled {
			continue
		}
		for _, cap := range info[item.PackageRef].Capabilities {
			if !cap.Required && cap.EnabledWhen == "" && item.Providers[cap.Name] == "" {
				continue
			}
			choices := []huh.Option[string]{huh.NewOption("Automatic provider selection", "")}
			for _, id := range ids {
				provider := providers[id]
				if provider.Capability == cap.Name {
					choices = append(choices, huh.NewOption(provider.ID+" ("+provider.Mode+", "+provider.Version+")", id))
				}
			}
			if len(choices) == 1 {
				fmt.Printf("No provider configured for %s / %s; dependency resolution will report whether it is required.\n", item.Release, cap.Name)
				continue
			}
			chosen := item.Providers[cap.Name]
			if e := huh.NewSelect[string]().Title(item.Namespace + "/" + item.Release + ": " + cap.Name).Options(choices...).Value(&chosen).Run(); e != nil {
				return e
			}
			if chosen == "" {
				delete(item.Providers, cap.Name)
			} else {
				if item.Providers == nil {
					item.Providers = map[string]string{}
				}
				item.Providers[cap.Name] = chosen
			}
		}
	}
	return nil
}
func wizardDiff(root, cluster string, original, candidate *instances.State) []map[string]any {
	old := map[string]instances.Instance{}
	for _, i := range original.Instances {
		if i.Cluster == cluster {
			old[i.Namespace+"/"+i.Release] = i
		}
	}
	out := []map[string]any{}
	for _, i := range candidate.Instances {
		if i.Cluster != cluster {
			continue
		}
		key := i.Namespace + "/" + i.Release
		previous, exists := old[key]
		change := map[string]any{"instance": key}
		changed := !exists
		if !exists {
			change["created"] = true
		}
		if !exists || previous.Enabled != i.Enabled {
			change["enabled"] = i.Enabled
			changed = true
		}
		if !exists || previous.Profile != i.Profile {
			change["profile"] = i.Profile
			changed = true
		}
		if previous.LicenseApproval != i.LicenseApproval {
			if i.LicenseApproval == "" {
				change["licenseApproval"] = "not required"
			} else {
				change["licenseApproval"] = "recorded"
			}
			changed = true
		}
		if !reflect.DeepEqual(previous.Providers, i.Providers) {
			change["providers"] = i.Providers
			changed = true
		}
		if !reflect.DeepEqual(previous.Optimization, i.Optimization) {
			change["optimization"] = i.Optimization
			changed = true
		}
		if !reflect.DeepEqual(previous.Settings, i.Settings) {
			p, e := settings.Load(root, i.PackageRef)
			if e != nil {
				change["settings"] = "[redacted]"
			} else {
				change["beforeSettings"] = wizardSafeSettings(p.Schema, previous.Settings)
				change["afterSettings"] = wizardSafeSettings(p.Schema, i.Settings)
			}
			changed = true
		}
		if changed {
			out = append(out, change)
		}
	}
	sort.Slice(out, func(a, b int) bool { return fmt.Sprint(out[a]["instance"]) < fmt.Sprint(out[b]["instance"]) })
	return out
}
func wizardConflicts(items []profiles.Info, selected map[string]bool) ([]string, []string, error) {
	chosen := []string{}
	removed := []string{}
	byID := map[string]profiles.Info{}
	for _, i := range items {
		byID[i.ID] = i
	}
	ids := []string{}
	for id := range selected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for i, id := range ids {
		if !selected[id] {
			continue
		}
		for _, other := range ids[i+1:] {
			if !selected[other] {
				continue
			}
			a, b := byID[id], byID[other]
			conflict := a.AlternativeGroup != "" && a.AlternativeGroup == b.AlternativeGroup
			for _, name := range a.Conflicts {
				if name == other {
					conflict = true
				}
			}
			for _, name := range b.Conflicts {
				if name == id {
					conflict = true
				}
			}
			if !conflict {
				continue
			}
			choice, e := askSelect("Resolve conflict between "+id+" and "+other, []string{id, other, "Exclude both", "Back"})
			if e != nil {
				return nil, nil, e
			}
			switch choice {
			case "Back":
				return nil, nil, fmt.Errorf("go back to catalog to resolve conflicts")
			case "Exclude both":
				selected[id] = false
				selected[other] = false
				removed = append(removed, id, other)
			case id:
				chosen = append(chosen, id)
				selected[other] = false
				removed = append(removed, other)
			case other:
				chosen = append(chosen, other)
				selected[id] = false
				removed = append(removed, id)
			}
		}
	}
	return chosen, removed, nil
}
func wizardCatalogOptions(info []profiles.Info, state *instances.State, cluster, filter string, snapshot wizardResources) []huh.Option[string] {
	out := []huh.Option[string]{}
	for _, p := range info {
		if filter != "" && !strings.Contains(strings.ToLower(p.ID), strings.ToLower(filter)) {
			continue
		}
		label := p.ID + " [" + string(p.LicenseClass) + "] " + snapshot.packageImpact(state, cluster, p.ID)
		out = append(out, huh.NewOption(label, p.ID))
	}
	return out
}

func wizardClusterOptions(state *instances.State, cluster string) instances.ClusterOptions {
	if value, ok := state.Options[cluster]; ok {
		return value
	}
	return instances.DefaultClusterOptions()
}
func setWizardOptions(state *instances.State, cluster string, value instances.ClusterOptions) {
	if state.Options == nil {
		state.Options = map[string]instances.ClusterOptions{}
	}
	state.Options[cluster] = value
}
func wizardOptionsDiff(original, candidate *instances.State, cluster string) any {
	before := wizardClusterOptions(original, cluster)
	after := wizardClusterOptions(candidate, cluster)
	if reflect.DeepEqual(before, after) {
		return nil
	}
	return map[string]any{"cluster": cluster, "before": before, "after": after}
}
