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
	"minimal":    {"namespaces", "traefik", "consul", "vault", "cert-manager", "authentik"},
	"home":       {"namespaces", "traefik", "consul", "vault", "cert-manager", "authentik", "postgres", "valkey", "vaultwarden", "syncthing", "nextcloud"},
	"homelab":    {"namespaces", "traefik", "consul", "vault", "cert-manager", "authentik", "postgres", "valkey", "minio", "monitoring", "glance"},
	"developer":  {"namespaces", "traefik", "consul", "vault", "cert-manager", "authentik", "postgres", "valkey", "minio", "gitlab", "harbor", "coder"},
	"team":       {"namespaces", "traefik", "consul", "vault", "cert-manager", "authentik", "postgres", "valkey", "minio", "gitlab", "harbor", "nextcloud"},
	"business":   {"namespaces", "traefik", "consul", "vault", "cert-manager", "authentik", "postgres", "valkey", "minio", "gitlab", "nextcloud", "monitoring", "zerobyte"},
	"enterprise": {"namespaces", "traefik", "consul", "vault", "cert-manager", "authentik", "postgres", "valkey", "minio", "gitlab", "harbor", "nextcloud", "monitoring", "logging", "zerobyte"},
}

type Profile struct {
	Name         string   `yaml:"name" json:"name"`
	Packages     []string `yaml:"packages" json:"packages"`
	Availability string   `yaml:"availability,omitempty" json:"availability,omitempty"`
	Resources    string   `yaml:"resources,omitempty" json:"resources,omitempty"`
	Security     string   `yaml:"security,omitempty" json:"security,omitempty"`
}
type Info struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	License string `json:"license"`
	Edition string `json:"edition,omitempty"`
	Source  string `json:"source"`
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
		if len(p.Origins) > 0 && filepath.Base(p.Origins[0].Path) == "selfhost.yaml" {
			b, e := os.ReadFile(p.Origins[0].Path)
			if e != nil {
				return nil, e
			}
			var m struct {
				Metadata struct {
					License string `yaml:"license"`
					Edition string `yaml:"edition"`
				} `yaml:"metadata"`
			}
			if e = yaml.Unmarshal(b, &m); e != nil {
				return nil, fmt.Errorf("invalid metadata for %s", p.ID)
			}
			i.License = m.Metadata.License
			i.Edition = m.Metadata.Edition
		}
		out = append(out, i)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out, nil
}
func OSS(license string) bool {
	switch strings.TrimSpace(license) {
	case "MIT", "Apache-2.0", "BSD-2-Clause", "BSD-3-Clause", "ISC", "MPL-2.0", "GPL-2.0-only", "GPL-2.0-or-later", "GPL-3.0-only", "GPL-3.0-or-later", "AGPL-3.0-only", "AGPL-3.0-or-later", "LGPL-2.1-only", "LGPL-3.0-only":
		return true
	}
	return false
}
func Select(p Profile, available []Info, add, remove []string, oss, allowUnknown bool) ([]Info, error) {
	index := map[string]Info{}
	for _, i := range available {
		index[i.ID] = i
	}
	set := map[string]bool{}
	for _, id := range append(p.Packages, add...) {
		set[id] = true
	}
	for _, id := range remove {
		delete(set, id)
	}
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []Info{}
	for _, id := range ids {
		i, ok := index[id]
		if !ok {
			return nil, fmt.Errorf("profile %s references unknown package %s", p.Name, id)
		}
		if oss && !OSS(i.License) {
			continue
		}
		if i.License == "" && !allowUnknown {
			return nil, fmt.Errorf("package %s has an unknown license; owner decision required", id)
		}
		out = append(out, i)
	}
	return out, nil
}
