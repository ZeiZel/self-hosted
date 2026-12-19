package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"gopkg.in/yaml.v3"
)

// Derive the supported settings from chart-base workloads. Overrides are keyed
// by component and container name so a scale edit cannot replace an env list.
func nativeSettings(root, id string) (*Package, error) {
	c, err := catalog.Load(root)
	if err != nil {
		return nil, err
	}
	entry, ok := c.Legacy[id]
	if !ok || entry.Repo != "charts" || filepath.Base(entry.Chart) != entry.Chart || strings.HasPrefix(entry.Chart, ".") {
		return nil, fmt.Errorf("%s has no local settings descriptor", id)
	}
	file, err := confined(filepath.Join(root, "kubernetes", "charts"), filepath.Join(entry.Chart, "values.yaml"))
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Base struct {
			Workloads []struct {
				Name       string `yaml:"name"`
				Kind       string `yaml:"kind"`
				Containers []struct {
					Name string `yaml:"name"`
				} `yaml:"containers"`
			} `yaml:"workloads"`
		} `yaml:"chart-base"`
	}
	if yaml.Unmarshal(b, &raw) != nil || len(raw.Base.Workloads) == 0 {
		return nil, fmt.Errorf("%s has no chart-base workloads", id)
	}
	fields := map[string]any{}
	p := &Package{Schema: Schema{"type": "object", "properties": fields}, Bindings: map[string]string{}, Native: true}
	names := regexp.MustCompile("^[a-z0-9][a-z0-9-]*$")
	for _, w := range raw.Base.Workloads {
		component := w.Name
		if component == "" {
			component = "main"
		}
		if !names.MatchString(component) {
			return nil, fmt.Errorf("invalid workload name")
		}
		base := "/chart-base/selfhostOverrides/" + component
		if w.Kind == "" || w.Kind == "Deployment" || w.Kind == "StatefulSet" {
			field := "replicas"
			if len(raw.Base.Workloads) > 1 {
				field = component + "Replicas"
			}
			fields[field] = map[string]any{"type": "integer", "minimum": float64(1), "maximum": float64(10000)}
			p.Bindings[field] = base + "/replicas"
		}
		for _, container := range w.Containers {
			if !names.MatchString(container.Name) {
				return nil, fmt.Errorf("invalid container name")
			}
			prefix := ""
			if len(raw.Base.Workloads) > 1 || len(w.Containers) > 1 {
				prefix = component + "-" + container.Name + "-"
			}
			for _, metric := range []string{"cpu", "memory"} {
				pattern := "^[1-9][0-9]*(m)?$"
				if metric == "memory" {
					pattern = "^[1-9][0-9]*(Ki|Mi|Gi|Ti)$"
				}
				for _, suffix := range []string{"Request", "Limit"} {
					field := prefix + metric + suffix
					if _, exists := fields[field]; exists {
						return nil, fmt.Errorf("ambiguous setting %s", field)
					}
					fields[field] = map[string]any{"type": "string", "pattern": pattern, "x-selfhost": map[string]any{"widget": metric}}
					p.Bindings[field] = base + "/containers/" + container.Name + "/resources/" + strings.ToLower(suffix) + "s/" + metric
				}
			}
		}
	}
	return p, nil
}
func (p *Package) NativeValues(fields map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for name, value := range fields {
		target, ok := p.Bindings[name]
		if !ok || !p.Native || !strings.HasPrefix(target, "/chart-base/selfhostOverrides/") {
			return nil, fmt.Errorf("unknown native binding %s", name)
		}
		parts := strings.Split(target[1:], "/")
		cursor := out
		for _, part := range parts[:len(parts)-1] {
			if cursor[part] == nil {
				cursor[part] = map[string]any{}
			}
			next, ok := cursor[part].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("conflicting native binding for %s", name)
			}
			cursor = next
		}
		cursor[parts[len(parts)-1]] = value
	}
	return out, nil
}
