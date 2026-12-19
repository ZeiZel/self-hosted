// Package settings validates explicit settings and applies declared value bindings.
package settings

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type Schema map[string]any
type Package struct {
	Native   bool
	Schema   Schema
	Bindings map[string]string
}

func confined(base, name string) (string, error) {
	if name == "" || filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return "", fmt.Errorf("invalid package path")
	}
	root, e := filepath.EvalSymlinks(base)
	if e != nil {
		return "", e
	}
	path, e := filepath.EvalSymlinks(filepath.Join(root, name))
	if e != nil {
		return "", e
	}
	rel, e := filepath.Rel(root, path)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("package path escapes package root")
	}
	return path, nil
}
func Load(root, id string) (*Package, error) {
	if id == "" || filepath.Base(id) != id || id == "." || id == ".." {
		return nil, fmt.Errorf("invalid package ID")
	}
	base := filepath.Join(root, "kubernetes", "catalog", id)
	if _, err := os.Lstat(filepath.Join(base, "selfhost.yaml")); os.IsNotExist(err) {
		return nativeSettings(root, id)
	}
	file, e := confined(base, "selfhost.yaml")
	if e != nil {
		return nil, e
	}
	data, e := os.ReadFile(file)
	if e != nil {
		return nil, e
	}
	var manifest struct {
		Spec struct {
			Settings struct {
				Schema any `yaml:"schema"`
			} `yaml:"settings"`
			Bindings map[string]struct {
				Target string `yaml:"target"`
			} `yaml:"bindings"`
		} `yaml:"spec"`
	}
	if e = yaml.Unmarshal(data, &manifest); e != nil {
		return nil, fmt.Errorf("invalid package manifest")
	}
	var schema Schema
	switch v := manifest.Spec.Settings.Schema.(type) {
	case string:
		path, e := confined(base, v)
		if e != nil {
			return nil, e
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &schema); e != nil {
			return nil, fmt.Errorf("invalid settings schema")
		}
	case map[string]any:
		schema = v
	case nil:
		for _, name := range []string{"settings.schema.json", "values.schema.json"} {
			path, e := confined(base, name)
			if os.IsNotExist(e) {
				continue
			}
			if e != nil {
				return nil, e
			}
			b, e := os.ReadFile(path)
			if e != nil {
				return nil, e
			}
			if e = json.Unmarshal(b, &schema); e != nil {
				return nil, fmt.Errorf("invalid settings schema")
			}
			break
		}
	default:
		return nil, fmt.Errorf("invalid schema declaration")
	}
	if schema == nil {
		return nil, fmt.Errorf("package has no settings schema; create a draft schema before editing")
	}
	if schema["type"] != "object" {
		return nil, fmt.Errorf("settings schema must be an object")
	}
	bindings := map[string]string{}
	targets := map[string]string{}
	for k, b := range manifest.Spec.Bindings {
		if b.Target == "" || !strings.HasPrefix(b.Target, "/") {
			return nil, fmt.Errorf("invalid binding for %s", k)
		}
		for path := range targets {
			if strings.HasPrefix(path, b.Target+"/") || strings.HasPrefix(b.Target, path+"/") {
				return nil, fmt.Errorf("overlapping targets for %s", k)
			}
		}
		if previous, ok := targets[b.Target]; ok {
			return nil, fmt.Errorf("settings %s and %s bind the same path", previous, k)
		}
		targets[b.Target] = k
		bindings[k] = b.Target
	}
	return &Package{Schema: schema, Bindings: bindings}, nil
}
func Field(schema Schema, path string) (Schema, error) {
	cur := schema
	for _, p := range strings.Split(path, ".") {
		props, ok := cur["properties"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("unknown setting %q", path)
		}
		next, ok := props[p].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("unknown setting %q", path)
		}
		cur = next
	}
	return cur, nil
}
func Validate(schema Schema, v any, path string) error {
	if _, ok := schema["$ref"]; ok {
		return fmt.Errorf("%s: schema references are unsupported", path)
	}
	for _, key := range []string{"if", "then", "else", "allOf", "anyOf", "oneOf", "not", "dependentSchemas"} {
		if _, exists := schema[key]; exists {
			return fmt.Errorf("%s: unsupported schema condition %s", path, key)
		}
	}
	ext, _ := schema["x-selfhost"].(map[string]any)
	if ext["sensitive"] == true || schema["writeOnly"] == true {
		ref, ok := v.(string)
		if !ok || !strings.HasPrefix(ref, "vault://") {
			return fmt.Errorf("%s: sensitive settings require a vault:// reference", path)
		}
	}
	t, _ := schema["type"].(string)
	switch t {
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: expected object", path)
		}
		props, _ := schema["properties"].(map[string]any)
		for k, x := range m {
			sub, ok := props[k].(map[string]any)
			if !ok {
				return fmt.Errorf("%s.%s: unknown setting", path, k)
			}
			if e := Validate(sub, x, path+"."+k); e != nil {
				return e
			}
		}
	case "array":
		a, ok := v.([]any)
		if !ok {
			return fmt.Errorf("%s: expected array", path)
		}
		sub, _ := schema["items"].(map[string]any)
		if sub == nil {
			return fmt.Errorf("%s: array schema has no items", path)
		}
		for _, x := range a {
			if e := Validate(sub, x, path); e != nil {
				return e
			}
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s: expected string", path)
		}
		if min, ok := schema["minLength"].(float64); ok && len([]rune(str)) < int(min) {
			return fmt.Errorf("%s: string too short", path)
		}
		if max, ok := schema["maxLength"].(float64); ok && len([]rune(str)) > int(max) {
			return fmt.Errorf("%s: string too long", path)
		}
		if pat, ok := schema["pattern"].(string); ok {
			re, e := regexp.Compile(pat)
			if e != nil || !re.MatchString(str) {
				return fmt.Errorf("%s: invalid string format", path)
			}
		}
	case "number", "integer":
		n, ok := v.(float64)
		if !ok || (t == "integer" && math.Trunc(n) != n) {
			return fmt.Errorf("%s: expected %s", path, t)
		}
		if min, ok := schema["minimum"].(float64); ok && n < min {
			return fmt.Errorf("%s: below minimum", path)
		}
		if max, ok := schema["maximum"].(float64); ok && n > max {
			return fmt.Errorf("%s: above maximum", path)
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("%s: expected boolean", path)
		}
	default:
		return fmt.Errorf("%s: unsupported schema type", path)
	}
	if opts, ok := schema["enum"].([]any); ok {
		valid := false
		for _, o := range opts {
			if reflect.DeepEqual(o, v) {
				valid = true
			}
		}
		if !valid {
			return fmt.Errorf("%s: value is not in enum", path)
		}
	}
	if x, ok := schema["x-selfhost"].(map[string]any); ok {
		widget, _ := x["widget"].(string)
		if widget == "secretRef" {
			str, ok := v.(string)
			if !ok || !strings.HasPrefix(str, "vault://") {
				return fmt.Errorf("%s: expected vault secret reference", path)
			}
		}
		if widget == "cpu" || widget == "memory" || widget == "storage" {
			str, ok := v.(string)
			if !ok || !regexp.MustCompile(`^[0-9]+(\\.[0-9]+)?(m|Ki|Mi|Gi|Ti)?$`).MatchString(str) {
				return fmt.Errorf("%s: invalid quantity", path)
			}
		}
	}
	return nil
}
func Get(m map[string]any, path string) (any, bool) {
	var v any = m
	for _, p := range strings.Split(path, ".") {
		x, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		v, ok = x[p]
		if !ok {
			return nil, false
		}
	}
	return v, true
}
func Set(m map[string]any, path string, value any, remove bool) {
	parts := strings.Split(path, ".")
	for _, p := range parts[:len(parts)-1] {
		next, ok := m[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[p] = next
		}
		m = next
	}
	if remove {
		delete(m, parts[len(parts)-1])
	} else {
		m[parts[len(parts)-1]] = value
	}
}
func Redact(schema Schema, m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		sub, e := Field(schema, k)
		if e != nil {
			out[k] = "[redacted]"
			continue
		}
		x, _ := sub["x-selfhost"].(map[string]any)
		if x["sensitive"] == true || x["widget"] == "secretRef" || sub["writeOnly"] == true {
			out[k] = "[redacted]"
			continue
		}
		if child, ok := v.(map[string]any); ok {
			out[k] = Redact(sub, child)
		} else if _, ok := v.([]any); ok {
			// Array items can contain nested sensitive fields.
			out[k] = "[redacted]"
		} else {
			out[k] = v
		}
	}
	return out
}
func Names(s Schema) []string {
	p, _ := s["properties"].(map[string]any)
	out := make([]string, 0, len(p))
	for k := range p {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Bind materializes declared targets without inventing target paths.
func Bind(p *Package, values, fields map[string]any) error {
	for name, target := range p.Bindings {
		value, ok := Get(fields, name)
		if !ok {
			continue
		}
		parts := strings.Split(strings.TrimPrefix(target, "/"), "/")
		var cursor any = values
		for index, part := range parts {
			part = strings.NewReplacer("~1", "/", "~0", "~").Replace(part)
			last := index == len(parts)-1
			switch current := cursor.(type) {
			case map[string]any:
				old, exists := current[part]
				if !exists {
					return fmt.Errorf("binding %s: target does not exist", name)
				}
				if last {
					current[part] = value
				}
				cursor = old
			case []any:
				n, err := strconv.Atoi(part)
				if err != nil || n < 0 || n >= len(current) || strconv.Itoa(n) != part {
					return fmt.Errorf("binding %s: invalid list index", name)
				}
				cursor = current[n]
				if last {
					current[n] = value
				}
			default:
				return fmt.Errorf("binding %s: target is a scalar", name)
			}
		}
	}
	return nil
}
