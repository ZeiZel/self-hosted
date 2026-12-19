package dependencies

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/chartimport"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
	"gopkg.in/yaml.v3"
)

type ChartDependency struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	LockedVersion string `json:"lockedVersion,omitempty"`
	Condition     string `json:"condition,omitempty"`
	Enabled       bool   `json:"enabled"`
	Capability    string `json:"capability,omitempty"`
}

func capability(name string) string {
	switch strings.ToLower(name) {
	case "postgres", "postgresql":
		return "postgresql"
	case "redis", "valkey":
		return "redis"
	case "minio", "s3":
		return "s3"
	case "mysql", "mariadb":
		return "mysql"
	case "mongodb":
		return "mongodb"
	case "rabbitmq":
		return "rabbitmq"
	case "clickhouse":
		return "clickhouse"
	}
	return ""
}
func chartDirectory(c *catalog.Catalog, i instances.Instance) (string, error) {
	base := filepath.Join(c.Root, "kubernetes", "catalog", i.PackageRef)
	if path, versioned, err := chartimport.ResolveVersion(base, i.Version); versioned || err != nil {
		return path, err
	}
	if e, ok := c.Legacy[i.PackageRef]; ok {
		if e.Repo != "charts" || filepath.Base(e.Chart) != e.Chart {
			return "", nil
		}
		return filepath.Join(c.Root, "kubernetes", "charts", e.Chart), nil
	}
	for _, p := range c.Packages {
		if p.ID != i.PackageRef {
			continue
		}
		if p.Source.Type != "local" || len(p.Origins) == 0 {
			return "", nil
		}
		base := filepath.Dir(p.Origins[0].Path)
		path := p.Source.Reference
		if path == "" {
			path = "."
		}
		if filepath.IsAbs(path) || filepath.VolumeName(path) != "" {
			return "", fmt.Errorf("invalid chart path")
		}
		realBase, e := filepath.EvalSymlinks(base)
		if e != nil {
			return "", e
		}
		realPath, e := filepath.EvalSymlinks(filepath.Join(realBase, path))
		if e != nil {
			return "", e
		}
		rel, e := filepath.Rel(realBase, realPath)
		if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("chart path escapes package")
		}
		return realPath, nil
	}
	return "", fmt.Errorf("package metadata is missing")
}
func readChartFile(dir, name string, limit int64) ([]byte, error) {
	path := filepath.Join(dir, name)
	info, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("invalid chart metadata file")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil {
		return nil, e
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("chart metadata exceeds size limit")
	}
	return b, nil
}

func chartDependencies(c *catalog.Catalog, i instances.Instance, active map[string]bool, explicit map[string]string) ([]ChartDependency, []string, error) {
	dir, e := chartDirectory(c, i)
	if e != nil {
		return nil, nil, e
	}
	if dir == "" {
		for name := range active {
			if capability(name) != "" || name == "postgresql" || name == "redis" || name == "s3" {
				return nil, nil, fmt.Errorf("cannot inspect bundled dependencies for %s", name)
			}
		}
		return nil, nil, nil
	}
	data, e := readChartFile(dir, "Chart.yaml", 1<<20)
	if e != nil {
		return nil, nil, e
	}
	if len(data) > 1<<20 {
		return nil, nil, fmt.Errorf("chart metadata exceeds size limit")
	}
	var chart struct {
		Version      string `yaml:"version"`
		Dependencies []struct {
			Name       string   `yaml:"name"`
			Alias      string   `yaml:"alias"`
			Version    string   `yaml:"version"`
			Condition  string   `yaml:"condition"`
			Tags       []string `yaml:"tags"`
			Repository string   `yaml:"repository"`
		} `yaml:"dependencies"`
	}
	if yaml.Unmarshal(data, &chart) != nil {
		return nil, nil, fmt.Errorf("invalid Chart.yaml")
	}
	compatible, e := Satisfies(chart.Version, i.Version)
	if e != nil || !compatible {
		return nil, nil, fmt.Errorf("instance version does not match local chart")
	}
	locked := map[string]string{}
	if raw, e := readChartFile(dir, "Chart.lock", 1<<20); e == nil {
		if len(raw) > 1<<20 {
			return nil, nil, fmt.Errorf("chart lock exceeds size limit")
		}
		var lock struct {
			Dependencies []struct {
				Name    string `yaml:"name"`
				Version string `yaml:"version"`
			} `yaml:"dependencies"`
		}
		if yaml.Unmarshal(raw, &lock) != nil {
			return nil, nil, fmt.Errorf("invalid Chart.lock")
		}
		for _, d := range lock.Dependencies {
			if _, exists := locked[d.Name]; exists {
				return nil, nil, fmt.Errorf("duplicate chart lock entry")
			}
			locked[d.Name] = d.Version
		}
	} else if !os.IsNotExist(e) {
		return nil, nil, e
	}
	values := map[string]any{}
	if raw, e := readChartFile(dir, "values.yaml", 4<<20); e == nil {
		if len(raw) > 4<<20 {
			return nil, nil, fmt.Errorf("chart values exceed size limit")
		}
		if yaml.Unmarshal(raw, &values) != nil {
			return nil, nil, fmt.Errorf("invalid chart values")
		}
		b, e := json.Marshal(values)
		if e != nil {
			return nil, nil, fmt.Errorf("invalid chart values")
		}
		if e = json.Unmarshal(b, &values); e != nil {
			return nil, nil, e
		}
	} else if !os.IsNotExist(e) {
		return nil, nil, e
	}
	if len(i.Settings) > 0 || i.Profile != "" {
		pkg, e := settings.Load(c.Root, i.PackageRef)
		if e != nil {
			return nil, nil, e
		}
		profile, e := settings.ProfileValues(c.Root, i.Profile, i.PackageRef)
		if e != nil {
			return nil, nil, e
		}
		fields, e := settings.Resolve(pkg, profile, i.Settings)
		if e != nil {
			return nil, nil, e
		}
		if e = settings.Validate(pkg.Schema, fields, "settings"); e != nil {
			return nil, nil, e
		}
		if !pkg.Native {
			if e = settings.Bind(pkg, values, fields); e != nil {
				return nil, nil, e
			}
		}
	}
	result := []ChartDependency{}
	disabled := []string{}
	for _, d := range chart.Dependencies {
		if d.Name == "" || d.Version == "" {
			return nil, nil, fmt.Errorf("chart dependency lacks name or version")
		}
		if len(d.Tags) > 0 {
			return nil, nil, fmt.Errorf("chart dependency tags require explicit resolution")
		}
		lockVersion := locked[d.Name]
		if lockVersion != "" {
			ok, e := Satisfies(lockVersion, d.Version)
			if e != nil || !ok {
				return nil, nil, fmt.Errorf("locked chart dependency %s does not match version constraint", d.Name)
			}
		} else if !strings.HasPrefix(d.Repository, "file://") {
			if _, e := parseVersion(d.Version); e != nil {
				return nil, nil, fmt.Errorf("chart dependency %s requires an exact lock", d.Name)
			}
		}
		name := d.Name
		if d.Alias != "" {
			name = d.Alias
		}
		item := ChartDependency{Name: name, Version: d.Version, LockedVersion: lockVersion, Condition: d.Condition, Enabled: true, Capability: capability(d.Name)}
		conditionPath := ""
		if d.Condition != "" {
			for _, part := range strings.Split(d.Condition, ",") {
				part = strings.TrimSpace(part)
				if !condition.MatchString(part) {
					return nil, nil, fmt.Errorf("invalid chart condition")
				}
				if v, ok := settings.Get(values, part); ok {
					b, ok := v.(bool)
					if !ok {
						return nil, nil, fmt.Errorf("chart dependency condition must be Boolean")
					}
					item.Enabled = b
					conditionPath = part
					break
				}
			}
		}
		if item.Capability != "" && active[item.Capability] {
			pointer := explicit[item.Capability]
			if pointer == "" && conditionPath != "" {
				parts := strings.Split(conditionPath, ".")
				for n := range parts {
					parts[n] = strings.ReplaceAll(strings.ReplaceAll(parts[n], "~", "~0"), "/", "~1")
				}
				pointer = "/" + strings.Join(parts, "/")
			}
			if pointer == "" {
				return nil, nil, fmt.Errorf("bundled %s requires an explicit disable binding", item.Name)
			}
			disabled = append(disabled, pointer)
			item.Enabled = false
		}
		result = append(result, item)
	}
	sort.Slice(result, func(a, b int) bool { return result[a].Name < result[b].Name })
	return result, disabled, nil
}
