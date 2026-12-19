package catalog

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// MigrationCandidate returns a manifest without changing the catalog or chart.
func MigrationCandidate(root, id, target string) ([]byte, error) {
	if target != "selfhost.io/v1alpha1" {
		return nil, fmt.Errorf("unsupported target version %q", target)
	}
	c, err := Load(root)
	if err != nil {
		return nil, err
	}
	for _, pkg := range c.Packages {
		if pkg.ID != id {
			continue
		}
		if pkg.Source.Type == "legacy" {
			return nil, fmt.Errorf("legacy service %q cannot be migrated automatically", id)
		}
		if len(pkg.Origins) == 0 {
			return nil, fmt.Errorf("package %q has no origin", id)
		}
		origin := pkg.Origins[0].Path
		if filepath.Base(origin) == "selfhost.yaml" {
			// Load already validated the version, schema and manifest path.
			return os.ReadFile(origin)
		}
		if filepath.Base(origin) != "Chart.yaml" {
			return nil, fmt.Errorf("package %q has an unsupported origin", id)
		}
		candidate := struct {
			APIVersion string `yaml:"apiVersion"`
			Kind       string `yaml:"kind"`
			Metadata   struct {
				Name    string `yaml:"name"`
				Version string `yaml:"version"`
			} `yaml:"metadata"`
			Spec struct {
				Level  string `yaml:"level"`
				Source struct {
					Type string `yaml:"type"`
					Path string `yaml:"path"`
				} `yaml:"source"`
			} `yaml:"spec"`
		}{APIVersion: target, Kind: "Application"}
		candidate.Metadata.Name, candidate.Metadata.Version = pkg.ID, pkg.Version
		candidate.Spec.Level, candidate.Spec.Source.Type, candidate.Spec.Source.Path = "Basic", "local", "."
		return yaml.Marshal(candidate)
	}
	return nil, fmt.Errorf("unknown package %q", id)
}
