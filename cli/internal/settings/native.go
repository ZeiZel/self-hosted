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
	// Each mapping is tied to a specific upstream chart and version. Resource
	// edits apply only to the named container, never auxiliary chart workloads.
	if ok {
		type vendorTarget struct {
			repo, chart, version string
			components           map[string]string
		}
		vendors := map[string]vendorTarget{
			"traefik":      {"traefik", "traefik", "v41.6.1", map[string]string{"": "/resources/"}},
			"cert-manager": {"jetstack", "cert-manager", "v1.19.1", map[string]string{"": "/resources/"}},
			"authentik":    {"authentik", "authentik", "2024.12.3", map[string]string{"server-": "/server/resources/", "worker-": "/worker/resources/"}},
			"gitlab":       {"gitlab", "gitlab", "8.8.2", map[string]string{"webservice-": "/gitlab/webservice/resources/", "sidekiq-": "/gitlab/sidekiq/resources/", "gitaly-": "/gitlab/gitaly/resources/", "shell-": "/gitlab/gitlab-shell/resources/"}},
			"harbor":       {"harbor", "harbor", "1.16.2", map[string]string{"registry-": "/registry/registry/resources/", "registryController-": "/registry/controller/resources/", "jobservice-": "/jobservice/resources/"}},
		}
		if v, exists := vendors[id]; exists && entry.Repo == v.repo && entry.Chart == v.chart && strings.TrimPrefix(entry.Version, "v") == strings.TrimPrefix(v.version, "v") {
			fields := map[string]any{}
			p := &Package{Schema: Schema{"type": "object", "properties": fields}, Bindings: map[string]string{}, Native: true, providerTargets: map[string]bool{}}
			for component, prefix := range v.components {
				for _, metric := range []string{"cpu", "memory"} {
					pattern := "^[1-9][0-9]*(m)?$"
					if metric == "memory" {
						pattern = "^[1-9][0-9]*(Ki|Mi|Gi|Ti)$"
					}
					for _, suffix := range []string{"Request", "Limit"} {
						field := component + metric + suffix
						fields[field] = map[string]any{"type": "string", "pattern": pattern, "x-selfhost": map[string]any{"widget": metric}}
						p.Bindings[field] = prefix + strings.ToLower(suffix) + "s/" + metric
						p.providerTargets[p.Bindings[field]] = true
					}
				}
			}
			return p, nil
		}
	}
	if ok && entry.Repo == "bitnami" {
		// These targets are scoped to the explicitly selected vendor chart. They
		// do not control replicas, sidecars, or the vendor's auxiliary pods.
		charts := map[string]string{"postgres": "postgresql", "mysql": "mysql", "valkey": "valkey", "mongodb": "mongodb", "clickhouse": "clickhouse", "rabbitmq": "rabbitmq", "minio": "minio"}
		if charts[id] == entry.Chart && charts[id] != "" {
			prefix := "/resources/"
			if id == "postgres" || id == "mysql" || id == "valkey" {
				prefix = "/primary/resources/"
			}
			fields := map[string]any{}
			p := &Package{Schema: Schema{"type": "object", "properties": fields}, Bindings: map[string]string{}, Native: true, providerTargets: map[string]bool{}}
			for _, metric := range []string{"cpu", "memory"} {
				pattern := "^[1-9][0-9]*(m)?$"
				if metric == "memory" {
					pattern = "^[1-9][0-9]*(Ki|Mi|Gi|Ti)$"
				}
				for _, suffix := range []string{"Request", "Limit"} {
					field := metric + suffix
					fields[field] = map[string]any{"type": "string", "pattern": pattern, "x-selfhost": map[string]any{"widget": metric}}
					p.Bindings[field] = prefix + strings.ToLower(suffix) + "s/" + metric
					p.providerTargets[p.Bindings[field]] = true
				}
			}
			return p, nil
		}
	}

	// Plane declares these workloads in its release values rather than the
	// empty terra-app defaults. The beat scheduler must remain a singleton.
	if ok && id == "plane" && entry.Repo == "charts" && entry.Chart == "terra-app" && entry.Version == "0.1.0" {
		fields := map[string]any{}
		p := &Package{Schema: Schema{"type": "object", "properties": fields}, Bindings: map[string]string{}, Native: true}
		for _, component := range []string{"api", "worker", "beat", "web", "admin", "space", "live"} {
			base := "/chart-base/selfhostOverrides/" + component
			if component != "beat" {
				field := component + "Replicas"
				fields[field] = map[string]any{"type": "integer", "minimum": float64(1), "maximum": float64(10000)}
				p.Bindings[field] = base + "/replicas"
			}
			for _, metric := range []string{"cpu", "memory"} {
				pattern := "^[1-9][0-9]*(m)?$"
				if metric == "memory" {
					pattern = "^[1-9][0-9]*(Ki|Mi|Gi|Ti)$"
				}
				for _, suffix := range []string{"Request", "Limit"} {
					field := component + "-" + metric + suffix
					fields[field] = map[string]any{"type": "string", "pattern": pattern, "x-selfhost": map[string]any{"widget": metric}}
					p.Bindings[field] = base + "/containers/" + component + "/resources/" + strings.ToLower(suffix) + "s/" + metric
				}
			}
		}
		return p, nil
	}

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

// mergeLegacySettings retains chart-base resource controls while adding only
// explicitly declared legacy application settings and bindings.
func mergeLegacySettings(root, id string, schema Schema, bindings map[string]string, defaults map[string]any) (*Package, error) {
	native, e := nativeSettings(root, id)
	if e != nil {
		return nil, e
	}
	baseProps, _ := native.Schema["properties"].(map[string]any)
	extraProps, ok := schema["properties"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("legacy settings must define properties")
	}
	for key, value := range extraProps {
		if _, exists := baseProps[key]; exists {
			old := native.Bindings[key]
			if old == "" || bindings[key] != old {
				return nil, fmt.Errorf("legacy setting %s conflicts with native controls", key)
			}
		}
		baseProps[key] = value
	}
	for name, target := range bindings {
		if old, exists := native.Bindings[name]; exists && old != target {
			return nil, fmt.Errorf("legacy binding %s conflicts with native controls", name)
		}
		for existing, other := range native.Bindings {
			if existing != name && (target == other || strings.HasPrefix(target, other+"/") || strings.HasPrefix(other, target+"/")) {
				return nil, fmt.Errorf("legacy binding %s overlaps native controls", name)
			}
		}
		native.Bindings[name] = target
	}
	merged := Schema{}
	for k, v := range schema {
		merged[k] = v
	}
	merged["properties"] = baseProps
	native.Schema = merged
	native.Defaults = defaults
	return native, nil
}

var nativeTarget = regexp.MustCompile(`^/chart-base/selfhostOverrides/[a-z0-9-]+/(replicas|containers/[a-z0-9-]+/resources/(requests|limits)/(cpu|memory))$`)
var envTarget = regexp.MustCompile(`^/chart-base/containerEnvOverrides/[a-z0-9-]+/[A-Za-z_][A-Za-z0-9_]*$`)
var sensitiveEnv = regexp.MustCompile(`(?i)(password|passwd|secret|token|credential|private.?key|api.?key)`)
var vaultRole = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
var vaultPath = regexp.MustCompile(`^secret/data/[a-zA-Z0-9_/-]+$`)
var dbUser = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func validNativeTarget(target string, value any) bool {
	if nativeTarget.MatchString(target) {
		return true
	}
	if envTarget.MatchString(target) {
		parts := strings.Split(target, "/")
		if sensitiveEnv.MatchString(parts[len(parts)-1]) {
			return false
		}
		switch value.(type) {
		case string, bool, float64:
			return true
		}
		return false
	}
	switch target {
	case "/chart-base/vaultMigration/enabled", "/chart-base/vaultMigration/smtpEnabled":
		_, ok := value.(bool)
		return ok
	case "/chart-base/vaultMigration/role":
		v, ok := value.(string)
		return ok && vaultRole.MatchString(v)
	case "/chart-base/vaultMigration/path":
		v, ok := value.(string)
		return ok && vaultPath.MatchString(v)
	case "/chart-base/vaultMigration/databaseUser":
		v, ok := value.(string)
		return ok && dbUser.MatchString(v)
	}
	return false
}
func (p *Package) NativeValues(fields map[string]any) (map[string]any, error) {
	out := map[string]any{}
	var visit func(map[string]any, string) error
	visit = func(values map[string]any, prefix string) error {
		for name, value := range values {
			if strings.Contains(name, ".") {
				return fmt.Errorf("ambiguous setting name")
			}
			field := prefix + name
			target, bound := p.Bindings[field]
			if !bound {
				if child, ok := value.(map[string]any); ok {
					if e := visit(child, field+"."); e != nil {
						return e
					}
					continue
				}
				return fmt.Errorf("unknown native binding %s", field)
			}
			def, e := Field(p.Schema, field)
			if e != nil {
				return e
			}
			ext, _ := def["x-selfhost"].(map[string]any)
			if def["writeOnly"] == true || ext["sensitive"] == true || ext["widget"] == "secretRef" {
				return fmt.Errorf("%s requires a separate secret injector", field)
			}
			if !p.Native || !(validNativeTarget(target, value) || p.providerTargets[target]) {
				return fmt.Errorf("unsupported native binding for %s", field)
			}
			parts := strings.Split(target[1:], "/")
			cursor := out
			for _, part := range parts[:len(parts)-1] {
				if cursor[part] == nil {
					cursor[part] = map[string]any{}
				}
				next, ok := cursor[part].(map[string]any)
				if !ok {
					return fmt.Errorf("conflicting native binding for %s", field)
				}
				cursor = next
			}
			leaf := parts[len(parts)-1]
			if _, exists := cursor[leaf]; exists {
				return fmt.Errorf("duplicate native target")
			}
			cursor[leaf] = value
		}
		return nil
	}
	if e := visit(fields, ""); e != nil {
		return nil, e
	}
	return out, nil
}
