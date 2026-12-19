package dependencies

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"gopkg.in/yaml.v3"
)

type Provider struct {
	ID          string `yaml:"id,omitempty" json:"id"`
	Capability  string `yaml:"capability" json:"capability"`
	Mode        string `yaml:"mode" json:"mode"`
	Release     string `yaml:"release" json:"release,omitempty"`
	Version     string `yaml:"version" json:"version"`
	ExternalRef string `yaml:"externalRef" json:"externalRef,omitempty"`
}
type Requirement struct {
	Capability     string `yaml:"capability"`
	Mode           string `yaml:"mode"`
	Required       *bool  `yaml:"required"`
	EnabledWhen    string `yaml:"enabledWhen"`
	Version        string `yaml:"version"`
	DisableBundled string `yaml:"disableBundled"`
}

var condition = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*(\.[A-Za-z_][A-Za-z0-9_-]*)*$`)

func Providers(root, env string) (map[string]Provider, error) {
	if _, err := instances.Path(root, env); err != nil {
		return nil, err
	}
	path := filepath.Join(root, "kubernetes", "envs", env, "providers.yaml")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]Provider{}, nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Providers []Provider `yaml:"providers"`
	}
	if err = yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: invalid provider configuration", path)
	}
	out := map[string]Provider{}
	for _, p := range doc.Providers {
		if p.Capability == "" || p.Version == "" {
			return nil, fmt.Errorf("%s: provider requires capability and version", path)
		}
		if p.ID == "" {
			p.ID = p.Capability
		}
		if !regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`).MatchString(p.ID) || !regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`).MatchString(p.Capability) {
			return nil, fmt.Errorf("%s: invalid provider identity", path)
		}
		if _, ok := out[p.ID]; ok {
			return nil, fmt.Errorf("%s: duplicate provider %s", path, p.ID)
		}
		if _, e := parseVersion(p.Version); e != nil {
			return nil, fmt.Errorf("%s: provider %s has invalid version", path, p.ID)
		}
		switch p.Mode {
		case "shared", "dedicated":
			parts := strings.Split(p.Release, "/")
			if len(parts) != 2 || !regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`).MatchString(parts[0]) || !regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`).MatchString(parts[1]) {
				return nil, fmt.Errorf("provider %s requires namespace/release", p.ID)
			}
			switch p.Capability {
			case "postgresql", "redis", "s3", "mysql", "mongodb", "rabbitmq", "clickhouse":
				if parts[0] != "db" {
					return nil, fmt.Errorf("provider %s must be in the db namespace", p.ID)
				}
			}
		case "external":
			u, e := url.Parse(p.ExternalRef)
			if e != nil || u.Scheme != "vault" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
				return nil, fmt.Errorf("external provider %s requires a valid vault:// reference", p.Capability)
			}
		default:
			return nil, fmt.Errorf("invalid provider mode for %s", p.Capability)
		}
		out[p.ID] = p
	}
	return out, nil
}
func requirements(c *catalog.Catalog, instance instances.Instance) ([]Requirement, error) {
	for _, p := range c.Packages {
		if p.ID != instance.PackageRef {
			continue
		}
		path := ""
		for _, origin := range p.Origins {
			if filepath.Base(origin.Path) == "selfhost.yaml" {
				path = origin.Path
				break
			}
		}
		if path == "" {
			return nil, nil
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return nil, e
		}
		var doc struct {
			Spec struct {
				Dependencies []Requirement `yaml:"dependencies"`
			} `yaml:"spec"`
		}
		if e = yaml.Unmarshal(b, &doc); e != nil {
			return nil, fmt.Errorf("invalid dependencies for %s", p.ID)
		}
		return doc.Spec.Dependencies, nil
	}
	return nil, fmt.Errorf("package %s is missing from catalog", instance.PackageRef)
}
func enabled(req Requirement, fields map[string]any) (bool, error) {
	if req.EnabledWhen == "" {
		return req.Required == nil || *req.Required, nil
	}
	if !condition.MatchString(req.EnabledWhen) {
		return false, fmt.Errorf("invalid enabledWhen for %s", req.Capability)
	}
	var v any = fields
	for _, part := range strings.Split(req.EnabledWhen, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return false, fmt.Errorf("condition %s refers to an absent value", req.EnabledWhen)
		}
		v, ok = m[part]
		if !ok {
			return false, fmt.Errorf("condition %s refers to an absent value", req.EnabledWhen)
		}
	}
	value, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("condition %s must be boolean", req.EnabledWhen)
	}
	return value, nil
}
