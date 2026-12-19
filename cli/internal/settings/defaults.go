package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"gopkg.in/yaml.v3"
)

func defaults(schema Schema) map[string]any {
	out := map[string]any{}
	props, _ := schema["properties"].(map[string]any)
	for name, raw := range props {
		sub, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if value, ok := sub["default"]; ok {
			out[name] = value
			continue
		}
		nested := defaults(sub)
		if len(nested) > 0 {
			out[name] = nested
		}
	}
	return out
}
func merge(dst, src map[string]any) {
	for key, value := range src {
		if child, ok := value.(map[string]any); ok {
			target, ok := dst[key].(map[string]any)
			if !ok {
				target = map[string]any{}
				dst[key] = target
			}
			merge(target, child)
		} else {
			dst[key] = value
		}
	}
}

// Resolve applies schema defaults, package defaults, profile values, then explicit values.
func Resolve(pkg *Package, profile, explicit map[string]any) (map[string]any, error) {
	initial, e := json.Marshal(defaults(pkg.Schema))
	if e != nil {
		return nil, fmt.Errorf("invalid schema defaults")
	}
	result := map[string]any{}
	if e = json.Unmarshal(initial, &result); e != nil {
		return nil, fmt.Errorf("invalid schema defaults")
	}
	merge(result, pkg.Defaults)
	merge(result, profile)
	merge(result, explicit)
	b, e := json.Marshal(result)
	if e != nil {
		return nil, fmt.Errorf("invalid settings values")
	}
	var copy map[string]any
	if e = json.Unmarshal(b, &copy); e != nil {
		return nil, fmt.Errorf("invalid settings values")
	}
	return copy, nil
}
func ProfileValues(root, name, packageID string) (map[string]any, error) {
	if name == "" {
		return nil, nil
	}
	if !regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`).MatchString(name) {
		return nil, fmt.Errorf("invalid profile name")
	}
	path := filepath.Join(root, "kubernetes", "profiles", name+".yaml")
	info, e := os.Lstat(path)
	if os.IsNotExist(e) {
		switch name {
		case "minimal", "home", "homelab", "developer", "team", "business", "enterprise", "full", "custom":
			return nil, nil
		default:
			return nil, fmt.Errorf("unknown profile %q", name)
		}
	}
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("invalid profile file")
	}
	data, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var document struct {
		Settings map[string]map[string]any `yaml:"settings"`
	}
	if yaml.Unmarshal(data, &document) != nil {
		return nil, fmt.Errorf("invalid profile settings")
	}
	return document.Settings[packageID], nil
}
