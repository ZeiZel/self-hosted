package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Diagnostic identifies a validation failure without including input values.
type Diagnostic struct {
	Source  string `json:"source"`
	Line    int    `json:"line,omitempty"`
	Pointer string `json:"pointer,omitempty"`
	Message string `json:"message"`
}

func (d *Diagnostic) Error() string {
	return fmt.Sprintf("%s:%d: %s: %s", d.Source, d.Line, d.Pointer, d.Message)
}

// validateManifest evaluates the JSON Schema keywords used by the bundled
// versioned schema. It does not execute expressions or access source URLs.
func validateManifest(root, path, packageDir string, node *yaml.Node) error {
	line := node.Line
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		line = node.Content[0].Line
	}
	schemaPath := filepath.Join(root, "kubernetes", "catalog", "schema", "selfhost-v1alpha1.schema.json")
	b, err := os.ReadFile(schemaPath)
	if err != nil {
		return fmt.Errorf("%s: %w", schemaPath, err)
	}
	var schema map[string]any
	if err := json.Unmarshal(b, &schema); err != nil {
		return fmt.Errorf("%s: invalid schema: %w", schemaPath, err)
	}
	value, err := normalized(node)
	if err != nil {
		return &Diagnostic{path, line, "", "invalid manifest"}
	}
	if pointer, message := validateSchema(schema, value, ""); message != "" {
		return &Diagnostic{path, line, pointer, message}
	}
	m, _ := value.(map[string]any)
	spec, _ := m["spec"].(map[string]any)
	source, _ := spec["source"].(map[string]any)
	if local, ok := source["path"].(string); ok {
		if err := validateLocalPath(packageDir, local); err != nil {
			return &Diagnostic{path, line, "/spec/source/path", err.Error()}
		}
	}
	settings, _ := spec["settings"].(map[string]any)
	if local, ok := settings["schema"].(string); ok {
		if err := validateLocalPath(packageDir, local); err != nil {
			return &Diagnostic{path, line, "/spec/settings/schema", err.Error()}
		}
	}
	return nil
}

func validateSchema(schema map[string]any, value any, pointer string) (string, string) {
	typeMatch := func(t string) bool {
		switch t {
		case "object":
			_, ok := value.(map[string]any)
			return ok
		case "array":
			_, ok := value.([]any)
			return ok
		case "string":
			_, ok := value.(string)
			return ok
		case "boolean":
			_, ok := value.(bool)
			return ok
		}
		return false
	}
	if kind, ok := schema["type"].(string); ok && !typeMatch(kind) {
		return pointer, "invalid type"
	}
	if kinds, ok := schema["type"].([]any); ok {
		matched := false
		for _, k := range kinds {
			if s, ok := k.(string); ok && typeMatch(s) {
				matched = true
			}
		}
		if !matched {
			return pointer, "invalid type"
		}
	}
	if options, ok := schema["enum"].([]any); ok {
		matched := false
		for _, option := range options {
			if option == value {
				matched = true
			}
		}
		if !matched {
			return pointer, "unsupported value"
		}
	}
	if str, ok := value.(string); ok {
		if min, ok := schema["minLength"].(float64); ok && len([]rune(str)) < int(min) {
			return pointer, "string is too short"
		}
		if pattern, ok := schema["pattern"].(string); ok {
			re, err := regexp.Compile(pattern)
			if err != nil || !re.MatchString(str) {
				return pointer, "invalid string format"
			}
		}
	}
	if object, ok := value.(map[string]any); ok {
		if required, ok := schema["required"].([]any); ok {
			for _, item := range required {
				if key, ok := item.(string); ok {
					if _, exists := object[key]; !exists {
						return pointer + "/" + key, "required field is missing"
					}
				}
			}
		}
		if props, ok := schema["properties"].(map[string]any); ok {
			keys := make([]string, 0, len(props))
			for key := range props {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				child, exists := object[key]
				sub, valid := props[key].(map[string]any)
				if exists && valid {
					escaped := strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
					if p, message := validateSchema(sub, child, pointer+"/"+escaped); message != "" {
						return p, message
					}
				}
			}
		}
	}
	if array, ok := value.([]any); ok {
		if sub, ok := schema["items"].(map[string]any); ok {
			for i, item := range array {
				if p, message := validateSchema(sub, item, fmt.Sprintf("%s/%d", pointer, i)); message != "" {
					return p, message
				}
			}
		}
	}
	return "", ""
}

func validateLocalPath(base, path string) error {
	if path == "" || filepath.IsAbs(path) || filepath.VolumeName(path) != "" {
		return fmt.Errorf("path must be relative to the package")
	}
	base, err := filepath.EvalSymlinks(base)
	if err != nil {
		return fmt.Errorf("cannot resolve package directory")
	}
	target := filepath.Join(base, path)
	if !within(base, target) {
		return fmt.Errorf("path escapes package directory")
	}
	// Resolve the nearest existing ancestor, so a missing leaf cannot hide an
	// existing symlink pointing outside the package.
	probe := target
	for {
		resolved, err := filepath.EvalSymlinks(probe)
		if err == nil {
			if !within(base, resolved) {
				return fmt.Errorf("path escapes package directory")
			}
			return nil
		}
		if !os.IsNotExist(err) {
			return fmt.Errorf("cannot resolve package path")
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return fmt.Errorf("cannot resolve package path")
		}
		probe = parent
	}
}
