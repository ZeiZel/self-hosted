// Package profiles reads explicit package selections and license metadata.
package profiles

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"gopkg.in/yaml.v3"
)

var Names = []string{"minimal", "home", "homelab", "developer", "team", "business", "enterprise", "full", "custom"}

// Defaults are package selections only; availability, resource and security policy
// are intentionally independent of the selected workload profile.
var builtins = map[string][]string{
	"minimal":    {"namespaces", "traefik", "vault", "cert-manager", "authentik"},
	"home":       {"namespaces", "traefik", "vault", "cert-manager", "authentik", "postgres", "valkey", "vaultwarden", "syncthing", "nextcloud", "glance", "vert", "metube"},
	"homelab":    {"namespaces", "traefik", "vault", "cert-manager", "authentik", "postgres", "valkey", "minio", "monitoring", "glance"},
	"developer":  {"namespaces", "traefik", "vault", "cert-manager", "authentik", "postgres", "valkey", "minio", "gitlab", "harbor", "coder"},
	"team":       {"namespaces", "traefik", "vault", "cert-manager", "authentik", "postgres", "valkey", "minio", "gitlab", "harbor", "nextcloud"},
	"business":   {"namespaces", "traefik", "vault", "cert-manager", "authentik", "postgres", "valkey", "minio", "gitlab", "nextcloud", "monitoring", "zerobyte"},
	"enterprise": {"namespaces", "traefik", "vault", "cert-manager", "authentik", "postgres", "valkey", "minio", "gitlab", "harbor", "nextcloud", "monitoring", "logging", "zerobyte"},
}

type Profile struct {
	Name         string   `yaml:"name" json:"name"`
	Packages     []string `yaml:"packages" json:"packages"`
	Availability string   `yaml:"availability,omitempty" json:"availability,omitempty"`
	Resources    string   `yaml:"resources,omitempty" json:"resources,omitempty"`
	Security     string   `yaml:"security,omitempty" json:"security,omitempty"`
}
type Capability struct {
	Name        string `json:"name"`
	Mode        string `json:"mode,omitempty"`
	Version     string `json:"version,omitempty"`
	Required    bool   `json:"required"`
	EnabledWhen string `json:"enabledWhen,omitempty"`
}
type ClientAccess struct {
	Gateway   string   `yaml:"requiredGateway" json:"requiredGateway"`
	NativeSSO string   `yaml:"nativeSSO" json:"nativeSSO"`
	Notice    string   `yaml:"clientNotice" json:"clientNotice"`
	Grants    []string `yaml:"grants" json:"grants"`
	Protocols []string `yaml:"protocols" json:"protocols"`
}
type Info struct {
	Authentication   *ClientAccess `json:"authentication,omitempty"`
	BackupAssets     []string      `json:"backupAssets,omitempty"`
	ID               string        `json:"id"`
	Version          string        `json:"version"`
	License          string        `json:"license"`
	LicenseSource    string        `json:"licenseSource,omitempty"`
	LicenseClass     LicenseClass  `json:"licenseClass"`
	Edition          string        `json:"edition,omitempty"`
	Source           string        `json:"source"`
	Restrictions     []string      `json:"restrictions,omitempty"`
	Conflicts        []string      `json:"conflicts,omitempty"`
	AlternativeGroup string        `json:"alternativeGroup,omitempty"`
	Dependencies     []string      `json:"dependencies,omitempty"`
	Unresolved       []string      `json:"unresolvedDependencies,omitempty"`
	Capabilities     []Capability  `json:"capabilities,omitempty"`
	Reason           string        `json:"reason,omitempty"`
}

func Read(root, name string, c *catalog.Catalog) (Profile, error) {
	valid := false
	for _, n := range Names {
		if n == name {
			valid = true
		}
	}
	if !valid {
		return Profile{}, fmt.Errorf("unknown profile %q", name)
	}
	p := Profile{Name: name}
	if name == "full" {
		for _, pkg := range c.Packages {
			p.Packages = append(p.Packages, pkg.ID)
		}
		return p, nil
	}
	if name == "custom" {
		return p, nil
	}
	path := filepath.Join(root, "kubernetes", "profiles", name+".yaml")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		p.Packages = append([]string(nil), builtins[name]...)
		return p, nil
	}
	if err != nil {
		return Profile{}, err
	}
	if err = yaml.Unmarshal(b, &p); err != nil {
		return Profile{}, fmt.Errorf("invalid profile %s", name)
	}
	if p.Name != name {
		return Profile{}, fmt.Errorf("profile name does not match %s", path)
	}
	return p, nil
}
func Catalog(c *catalog.Catalog) ([]Info, error) {
	out := make([]Info, 0, len(c.Packages))
	for _, p := range c.Packages {
		i := Info{ID: p.ID, Version: p.Version, Source: p.Source.Type}
		for _, origin := range p.Origins {
			if filepath.Base(origin.Path) != "selfhost.yaml" {
				continue
			}
			b, e := os.ReadFile(origin.Path)
			if e != nil {
				return nil, e
			}
			if len(b) > 4<<20 {
				return nil, fmt.Errorf("metadata too large for %s", p.ID)
			}
			var m struct {
				Metadata struct {
					License          string   `yaml:"license"`
					LicenseSource    string   `yaml:"licenseSource"`
					Edition          string   `yaml:"edition"`
					Restrictions     []string `yaml:"restrictions"`
					Conflicts        []string `yaml:"conflicts"`
					AlternativeGroup string   `yaml:"alternativeGroup"`
				} `yaml:"metadata"`
				Spec struct {
					Authentication *ClientAccess `yaml:"authentication"`
					Backup         struct {
						Assets []string `yaml:"assets"`
					} `yaml:"backup"`
					Conflicts        []string `yaml:"conflicts"`
					AlternativeGroup string   `yaml:"alternativeGroup"`
					Dependencies     []struct {
						Capability  string `yaml:"capability"`
						Mode        string `yaml:"mode"`
						Version     string `yaml:"version"`
						Required    *bool  `yaml:"required"`
						EnabledWhen string `yaml:"enabledWhen"`
					} `yaml:"dependencies"`
				} `yaml:"spec"`
			}
			if yaml.Unmarshal(b, &m) != nil {
				return nil, fmt.Errorf("invalid metadata for %s", p.ID)
			}
			i.LicenseSource = m.Metadata.LicenseSource
			i.Authentication, i.BackupAssets = m.Spec.Authentication, m.Spec.Backup.Assets
			i.License, i.Edition, i.Restrictions, i.Conflicts, i.AlternativeGroup = m.Metadata.License, m.Metadata.Edition, m.Metadata.Restrictions, append(m.Metadata.Conflicts, m.Spec.Conflicts...), m.Metadata.AlternativeGroup
			if i.AlternativeGroup == "" {
				i.AlternativeGroup = m.Spec.AlternativeGroup
			}
			for _, d := range m.Spec.Dependencies {
				if d.Capability == "" {
					return nil, fmt.Errorf("invalid capability metadata for %s", p.ID)
				}
				i.Capabilities = append(i.Capabilities, Capability{d.Capability, d.Mode, d.Version, d.Required == nil || *d.Required, d.EnabledWhen})
			}
			break
		}
		class, e := ClassifySPDX(i.License)
		if e != nil {
			return nil, fmt.Errorf("invalid license metadata for %s", p.ID)
		}
		i.LicenseClass = class
		if len(i.Restrictions) > 0 && !strings.EqualFold(i.License, "LicenseRef-Unknown") {
			i.LicenseClass = LicenseRestricted
		}
		if legacy, ok := c.Legacy[p.ID]; ok {
			for _, need := range legacy.Needs {
				parts := strings.Split(need, "/")
				if len(parts) != 2 {
					return nil, fmt.Errorf("%s has an invalid release dependency", p.ID)
				}
				entry, found := c.Legacy[parts[1]]
				if !found || entry.Namespace != parts[0] {
					i.Unresolved = append(i.Unresolved, need)
					continue
				}
				i.Dependencies = append(i.Dependencies, parts[1])
			}
		}
		sort.Strings(i.Dependencies)
		sort.Strings(i.Conflicts)
		out = append(out, i)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out, nil
}
func OSS(license string) bool {
	class, e := ClassifySPDX(license)
	return e == nil && class == LicenseOpen
}

type Exclusion struct {
	Package string `json:"package"`
	Reason  string `json:"reason"`
}
type Selection struct {
	Packages  []Info      `json:"packages"`
	Excluded  []Exclusion `json:"excluded"`
	Decisions []string    `json:"decisions"`
}

func SelectDetailed(p Profile, available []Info, add, remove, choose []string, oss, allowUnknown, allowRestricted bool) (Selection, error) {
	index := map[string]Info{}
	for _, i := range available {
		index[i.ID] = i
	}
	selected := map[string]string{}
	removed := map[string]bool{}
	for _, id := range remove {
		if _, ok := index[id]; !ok {
			return Selection{}, fmt.Errorf("unknown excluded package %s", id)
		}
		removed[id] = true
	}
	for _, id := range append(append([]string{}, p.Packages...), add...) {
		if _, ok := index[id]; !ok {
			return Selection{}, fmt.Errorf("profile %s references unknown package %s", p.Name, id)
		}
		if !removed[id] {
			selected[id] = "profile selection"
		}
	}
	chosen := map[string]bool{}
	for _, id := range choose {
		if _, ok := index[id]; !ok {
			return Selection{}, fmt.Errorf("unknown chosen package %s", id)
		}
		if removed[id] {
			return Selection{}, fmt.Errorf("chosen package %s is also excluded", id)
		}
		chosen[id] = true
		selected[id] = "owner choice"
	}
	exclude := map[string]string{}
	decisions := []string{}
	// Expand legacy release dependencies deterministically before filtering licenses.
	changed := true
	for changed {
		changed = false
		ids := make([]string, 0, len(selected))
		for id := range selected {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			for _, dep := range index[id].Dependencies {
				if removed[dep] {
					if p.Name != "full" {
						return Selection{}, fmt.Errorf("%s requires excluded package %s", id, dep)
					}
					exclude[id] = "required package " + dep + " was excluded"
					continue
				}
				if _, ok := index[dep]; !ok {
					return Selection{}, fmt.Errorf("%s requires missing package %s", id, dep)
				}
				if _, exists := selected[dep]; !exists {
					selected[dep] = "required by " + id
					changed = true
				}
			}
		}
	}
	for id := range selected {
		i := index[id]
		switch i.LicenseClass {
		case LicenseUnknown:
			if !allowUnknown {
				if p.Name != "full" {
					return Selection{}, fmt.Errorf("package %s has an unknown license; owner decision required", id)
				}
				exclude[id] = "unknown license requires owner decision"
				decisions = append(decisions, "review license for "+id)
			} else if oss {
				exclude[id] = "license is not verified open source"
			}
		case LicenseRestricted:
			if oss {
				exclude[id] = "restricted license or edition"
			} else if !allowRestricted {
				if p.Name != "full" {
					return Selection{}, fmt.Errorf("package %s has restrictions; owner decision required", id)
				}
				exclude[id] = "restricted license or edition requires approval"
				decisions = append(decisions, "review restrictions for "+id)
			}
		}
	}
	for id := range selected {
		if len(index[id].Unresolved) > 0 {
			if p.Name != "full" {
				return Selection{}, fmt.Errorf("%s has unresolved release dependencies: %s", id, strings.Join(index[id].Unresolved, ", "))
			}
			exclude[id] = "unresolved release dependencies"
			decisions = append(decisions, "resolve dependencies for "+id)
		}
	}
	ids := make([]string, 0, len(selected))
	for id := range selected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for a, id := range ids {
		for _, other := range ids[a+1:] {
			left, right := index[id], index[other]
			conflict := left.AlternativeGroup != "" && left.AlternativeGroup == right.AlternativeGroup
			for _, v := range left.Conflicts {
				if v == other {
					conflict = true
				}
			}
			for _, v := range right.Conflicts {
				if v == id {
					conflict = true
				}
			}
			if !conflict || exclude[id] != "" || exclude[other] != "" {
				continue
			}
			if chosen[id] && chosen[other] {
				return Selection{}, fmt.Errorf("chosen packages %s and %s conflict", id, other)
			}
			if chosen[id] {
				exclude[other] = "conflicts with chosen package " + id
				continue
			}
			if chosen[other] {
				exclude[id] = "conflicts with chosen package " + other
				continue
			}
			if p.Name != "full" {
				return Selection{}, fmt.Errorf("packages %s and %s conflict; choose one explicitly", id, other)
			}
			exclude[id] = "conflict requires owner choice"
			exclude[other] = "conflict requires owner choice"
			decisions = append(decisions, "choose between "+id+" and "+other)
		}
	}
	// A package cannot remain selected if a required package was excluded.
	for changed = true; changed; {
		changed = false
		for id := range selected {
			if exclude[id] != "" {
				continue
			}
			for _, dep := range index[id].Dependencies {
				if exclude[dep] != "" || removed[dep] {
					if p.Name != "full" {
						return Selection{}, fmt.Errorf("%s requires unavailable package %s", id, dep)
					}
					exclude[id] = "required package " + dep + " is unavailable"
					changed = true
					break
				}
			}
		}
	}
	marks := map[string]int{}
	stack := []string{}
	var visit func(string) error
	visit = func(id string) error {
		if exclude[id] != "" {
			return nil
		}
		if marks[id] == 2 {
			return nil
		}
		if marks[id] == 1 {
			return fmt.Errorf("profile dependency cycle: %s", strings.Join(append(append([]string{}, stack...), id), " -> "))
		}
		marks[id] = 1
		stack = append(stack, id)
		for _, dep := range index[id].Dependencies {
			if _, ok := selected[dep]; ok {
				if e := visit(dep); e != nil {
					return e
				}
			}
		}
		stack = stack[:len(stack)-1]
		marks[id] = 2
		return nil
	}
	for _, id := range ids {
		if e := visit(id); e != nil {
			return Selection{}, e
		}
	}
	out := Selection{Packages: []Info{}, Excluded: []Exclusion{}, Decisions: decisions}
	for _, id := range ids {
		if reason := exclude[id]; reason != "" {
			out.Excluded = append(out.Excluded, Exclusion{id, reason})
			continue
		}
		item := index[id]
		item.Reason = selected[id]
		out.Packages = append(out.Packages, item)
	}
	sort.Strings(out.Decisions)
	return out, nil
}
func Select(p Profile, available []Info, add, remove []string, oss, allowUnknown bool) ([]Info, error) {
	selection, e := SelectDetailed(p, available, add, remove, nil, oss, allowUnknown, false)
	return selection.Packages, e
}
