package settings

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

var secretName = regexp.MustCompile(`(?i)(password|passwd|secret|token|credential|private.?key|api.?key)`)

func basicSettings(base string) (*Package, error) {
	var schema Schema
	for _, name := range []string{"settings.schema.json", "values.schema.json"} {
		path, e := confined(base, name)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		data, e := os.ReadFile(path)
		if e != nil {
			return nil, e
		}
		if len(data) > 4<<20 || json.Unmarshal(data, &schema) != nil {
			return nil, fmt.Errorf("invalid settings schema")
		}
		break
	}
	if schema == nil {
		return nil, fmt.Errorf("package has no settings schema; run settings draft to generate one")
	}
	var err error
	schema, err = ExpandReferences(schema)
	if err != nil {
		return nil, err
	}
	if _, ok := schema["type"]; !ok {
		if _, exists := schema["properties"]; exists {
			schema["type"] = "object"
		}
	}
	if schema["type"] != "object" {
		return nil, fmt.Errorf("settings schema must be an object")
	}
	bindings := map[string]string{}
	var visit func(Schema, string, string)
	visit = func(s Schema, field, ptr string) {
		props, _ := s["properties"].(map[string]any)
		if s["type"] == "object" && len(props) > 0 {
			for k, raw := range props {
				child, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				part := strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
				next := k
				if field != "" {
					next = field + "." + k
				}
				visit(child, next, ptr+"/"+part)
			}
			return
		}
		if field != "" {
			bindings[field] = ptr
		}
	}
	visit(schema, "", "")
	return &Package{Schema: schema, Bindings: bindings, Defaults: map[string]any{}}, nil
}
func infer(value any, name string) map[string]any {
	if secretName.MatchString(name) {
		return map[string]any{"type": "string", "writeOnly": true, "x-selfhost": map[string]any{"widget": "secretRef"}}
	}
	switch v := value.(type) {
	case map[string]any:
		props := map[string]any{}
		for k, x := range v {
			props[k] = infer(x, k)
		}
		return map[string]any{"type": "object", "properties": props}
	case []any:
		var item any = map[string]any{}
		if len(v) > 0 {
			item = infer(v[0], "")
		}
		return map[string]any{"type": "array", "items": item}
	case bool:
		return map[string]any{"type": "boolean"}
	case float64:
		if v == float64(int64(v)) {
			return map[string]any{"type": "integer"}
		}
		return map[string]any{"type": "number"}
	default:
		return map[string]any{"type": "string"}
	}
}

// Draft derives types only; it never includes values from the chart.
func Draft(root, id string) ([]byte, error) {
	if !regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`).MatchString(id) {
		return nil, fmt.Errorf("invalid package ID")
	}
	base := filepath.Join(root, "kubernetes", "catalog", id)
	values, e := confined(base, "values.yaml")
	if os.IsNotExist(e) {
		base = filepath.Join(root, "kubernetes", "charts", id)
		values, e = confined(base, "values.yaml")
	}
	if e != nil {
		return nil, e
	}
	info, e := os.Stat(values)
	if e != nil || info.Size() > 4<<20 {
		return nil, fmt.Errorf("invalid values file")
	}
	raw, e := os.ReadFile(values)
	if e != nil {
		return nil, e
	}
	var data map[string]any
	if yaml.Unmarshal(raw, &data) != nil {
		return nil, fmt.Errorf("invalid values YAML")
	}
	normalized, e := json.Marshal(data)
	if e != nil {
		return nil, fmt.Errorf("invalid values")
	}
	if e = json.Unmarshal(normalized, &data); e != nil {
		return nil, e
	}
	schema := infer(data, "")
	schema["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	b, e := json.MarshalIndent(schema, "", "  ")
	if e != nil {
		return nil, e
	}
	return append(b, '\n'), nil
}
func NamesSorted(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
