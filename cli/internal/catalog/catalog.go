// Package catalog loads local application descriptions without mutating state.
package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type Origin struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
}
type Source struct {
	Type      string `json:"type"`
	Reference string `json:"-"`
}
type Package struct {
	ID          string   `json:"id"`
	Source      Source   `json:"source"`
	Version     string   `json:"version"`
	Origins     []Origin `json:"origins"`
	Level       string   `json:"level"`
	Operations  []string `json:"operations"`
	Limitations []string `json:"limitations"`
}
type InstanceKey struct {
	Cluster     string `json:"cluster"`
	Environment string `json:"environment"`
	Namespace   string `json:"namespace"`
	Release     string `json:"release"`
}
type Instance struct {
	Key               InstanceKey `json:"key"`
	PackageID         string      `json:"packageId"`
	Installed         bool        `json:"installed"`
	InstalledExplicit bool        `json:"installedExplicit"`
	Origins           []Origin    `json:"origins"`
	ValueFiles        []string    `json:"valueFiles,omitempty"`
}
type LegacyEntry struct {
	ValueFiles []string `yaml:"valueFiles"`
	Repo       string   `yaml:"repo"`
	Chart      string   `yaml:"chart"`
	Namespace  string   `yaml:"namespace"`
	Version    string   `yaml:"version"`
	Installed  *bool    `yaml:"installed"`
	Needs      []string `yaml:"needs"`
}
type Catalog struct {
	Root      string `json:"-"`
	Packages  []Package
	Instances []Instance
	Legacy    map[string]LegacyEntry
	Warnings  []string
}

func checkKeys(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			key := n.Content[i]
			if seen[key.Value] {
				return fmt.Errorf("line %d: duplicate YAML key", key.Line)
			}
			seen[key.Value] = true
		}
	}
	for _, child := range n.Content {
		if err := checkKeys(child); err != nil {
			return err
		}
	}
	return nil
}
func read(path string) (*yaml.Node, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var n yaml.Node
	if err := yaml.Unmarshal(data, &n); err != nil {
		return nil, fmt.Errorf("%s: invalid YAML: %w", path, err)
	}
	if err := checkKeys(&n); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &n, nil
}
func field(n *yaml.Node, key string) *yaml.Node {
	if n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		n = n.Content[0]
	}
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}
func normalized(n *yaml.Node) (any, error) {
	var v any
	if err := n.Decode(&v); err != nil {
		return nil, err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var result any
	err = json.Unmarshal(b, &result)
	return result, err
}

// Load reads a repository root in stable order without writing any files.
func Load(root string) (*Catalog, error) {
	c := &Catalog{Root: root, Legacy: map[string]LegacyEntry{}}
	nodes := map[string]any{}
	origins := map[string][]Origin{}
	dir := filepath.Join(root, "kubernetes", "apps")
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	for _, path := range files {
		n, err := read(path)
		if err != nil {
			return nil, err
		}
		apps := field(n, "apps")
		if apps == nil {
			continue
		}
		if apps.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s:%d: apps must be a mapping", path, apps.Line)
		}
		for i := 0; i < len(apps.Content); i += 2 {
			name, node := apps.Content[i].Value, apps.Content[i+1]
			v, err := normalized(node)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: invalid service %q", path, node.Line, name)
			}
			origin := Origin{path, node.Line}
			if prior, ok := nodes[name]; ok {
				if !reflect.DeepEqual(prior, v) {
					return nil, fmt.Errorf("conflicting service %q in %s and %s", name, origins[name][0].Path, path)
				}
				c.Warnings = append(c.Warnings, fmt.Sprintf("duplicate service %q in %s and %s", name, origins[name][0].Path, path))
				origins[name] = append(origins[name], origin)
				continue
			}
			var entry LegacyEntry
			if err := node.Decode(&entry); err != nil {
				return nil, fmt.Errorf("%s:%d: invalid service %q", path, node.Line, name)
			}
			nodes[name], origins[name], c.Legacy[name] = v, []Origin{origin}, entry
		}
	}
	if len(c.Legacy) == 0 {
		return nil, fmt.Errorf("no apps found under %s", dir)
	}
	names := make([]string, 0, len(c.Legacy))
	for name := range c.Legacy {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		e := c.Legacy[name]
		c.Packages = append(c.Packages, newPackage(name, Source{"legacy", e.Repo + "/" + e.Chart}, e.Version, origins[name], "Basic"))
		var values struct {
			ValueFiles []string `yaml:"valueFiles"`
		}
		// Decode the preserved full declaration so legacy JSON remains unchanged.
		if n, ok := nodes[name].(map[string]any); ok {
			if raw, ok := n["valueFiles"]; ok {
				b, _ := json.Marshal(raw)
				_ = json.Unmarshal(b, &values.ValueFiles)
			}
		}
		c.Instances = append(c.Instances, Instance{Key: InstanceKey{Namespace: e.Namespace, Release: name}, PackageID: name, Installed: e.Installed == nil || *e.Installed, InstalledExplicit: e.Installed != nil, Origins: origins[name], ValueFiles: values.ValueFiles})
	}
	dir = filepath.Join(root, "kubernetes", "catalog")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	base, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pkgDir, err := filepath.EvalSymlinks(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		path := filepath.Join(dir, entry.Name(), "selfhost.yaml")
		resolved, err := filepath.EvalSymlinks(path)
		if os.IsNotExist(err) {
			chartPath := filepath.Join(dir, entry.Name(), "Chart.yaml")
			chartResolved, chartErr := filepath.EvalSymlinks(chartPath)
			if os.IsNotExist(chartErr) {
				continue
			}
			if chartErr != nil {
				return nil, chartErr
			}
			if !within(base, pkgDir) || !within(pkgDir, chartResolved) {
				return nil, fmt.Errorf("%s: chart metadata escapes package directory", chartPath)
			}
			chartNode, chartErr := read(chartPath)
			if chartErr != nil {
				return nil, chartErr
			}
			var chart struct {
				Name    string `yaml:"name"`
				Version string `yaml:"version"`
			}
			if chartErr := chartNode.Decode(&chart); chartErr != nil || chart.Name != entry.Name() || chart.Version == "" {
				return nil, fmt.Errorf("%s: invalid chart name or version", chartPath)
			}
			if _, ok := c.Legacy[chart.Name]; ok {
				return nil, fmt.Errorf("%s: package %q conflicts with %s", chartPath, chart.Name, origins[chart.Name][0].Path)
			}
			c.Packages = append(c.Packages, newPackage(chart.Name, Source{"local", "."}, chart.Version, []Origin{{chartPath, 1}}, "Basic"))
			continue
		}
		if err != nil {
			return nil, err
		}
		if !within(base, pkgDir) || !within(pkgDir, resolved) {
			return nil, fmt.Errorf("%s: manifest escapes package directory", path)
		}
		n, err := read(path)
		if err != nil {
			return nil, err
		}
		if err := validateManifest(root, path, pkgDir, n); err != nil {
			return nil, err
		}
		var m struct {
			APIVersion string `yaml:"apiVersion"`
			Kind       string `yaml:"kind"`
			Metadata   struct {
				Name         string `yaml:"name"`
				Version      string `yaml:"version"`
				LegacyOrigin string `yaml:"legacyOrigin"`
			} `yaml:"metadata"`
			Spec struct {
				Migration *struct {
					LegacyNeeds      []string `yaml:"legacyNeeds"`
					LegacyValueFiles []string `yaml:"legacyValueFiles"`
					Exceptions       []string `yaml:"exceptions"`
					Status           string   `yaml:"status"`
				} `yaml:"migration"`
				Level      string `yaml:"level"`
				Deployment struct {
					Namespace string `yaml:"namespace"`
				} `yaml:"deployment"`
				Source struct {
					Type      string `yaml:"type"`
					Reference string `yaml:"reference"`
					URL       string `yaml:"url"`
					Path      string `yaml:"path"`
				} `yaml:"source"`
			} `yaml:"spec"`
		}
		if err := n.Decode(&m); err != nil {
			return nil, fmt.Errorf("%s: invalid manifest", path)
		}
		if m.APIVersion != "selfhost.io/v1alpha1" || m.Kind != "Application" || m.Metadata.Name != entry.Name() || m.Metadata.Version == "" {
			return nil, fmt.Errorf("%s: invalid application header", path)
		}
		if legacy, ok := c.Legacy[m.Metadata.Name]; ok {
			if track := m.Spec.Migration; track != nil && m.Spec.Source.Type == "legacy" {
				if !slices.Equal(legacy.Needs, track.LegacyNeeds) || !slices.Equal(legacy.ValueFiles, track.LegacyValueFiles) {
					return nil, fmt.Errorf("%s: migration dependencies or value files differ from %s", path, origins[m.Metadata.Name][0].Path)
				}
				for _, reason := range track.Exceptions {
					c.Warnings = append(c.Warnings, m.Metadata.Name+": "+reason)
				}
			}
			validSource := m.Spec.Source.Type == "local" || (m.Spec.Source.Type == "legacy" && m.Spec.Source.Reference == legacy.Repo+"/"+legacy.Chart && m.Metadata.Version == legacy.Version)
			if m.Metadata.LegacyOrigin != m.Metadata.Name || !validSource || (m.Spec.Deployment.Namespace != "" && m.Spec.Deployment.Namespace != legacy.Namespace) {
				return nil, fmt.Errorf("%s: package %q conflicts with %s", path, m.Metadata.Name, origins[m.Metadata.Name][0].Path)
			}
		} else if m.Metadata.LegacyOrigin != "" || m.Spec.Source.Type == "legacy" {
			return nil, fmt.Errorf("%s: legacy origin does not exist", path)
		}
		s := m.Spec.Source
		switch s.Type {
		case "local", "helm", "oci", "git", "image", "legacy":
		default:
			return nil, fmt.Errorf("%s: invalid source type", path)
		}
		ref := s.Reference
		if ref == "" {
			ref = s.URL
		}
		if ref == "" {
			ref = s.Path
		}
		if ref == "" {
			return nil, fmt.Errorf("%s: missing source reference", path)
		}
		level := m.Spec.Level
		if level == "" {
			level = "Basic"
		}
		pkg := newPackage(m.Metadata.Name, Source{s.Type, ref}, m.Metadata.Version, append(origins[m.Metadata.Name], Origin{path, 1}), level)
		if m.Metadata.LegacyOrigin != "" {
			for i := range c.Packages {
				if c.Packages[i].ID == m.Metadata.Name {
					c.Packages[i] = pkg
					break
				}
			}
		} else {
			c.Packages = append(c.Packages, pkg)
		}
	}
	sort.Slice(c.Packages, func(i, j int) bool { return c.Packages[i].ID < c.Packages[j].ID })
	return c, nil
}
func newPackage(id string, source Source, version string, origins []Origin, level string) Package {
	limitations := []string{"catalog metadata only; deployment and updates are not performed by this importer"}
	switch level {
	case "Basic":
		limitations = append(limitations, "no managed settings, dependency bindings, or native integrations")
	case "Managed":
		limitations = append(limitations, "native integrations are not declared")
	case "Native":
		limitations = append(limitations, "native integrations are declared but not executed by the catalog")
	}
	return Package{ID: id, Source: source, Version: version, Origins: origins, Level: level, Operations: []string{"list"}, Limitations: limitations}
}
func within(base, path string) bool {
	rel, err := filepath.Rel(base, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
