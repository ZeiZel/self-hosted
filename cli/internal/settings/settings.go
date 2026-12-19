// Package settings validates explicit settings and applies declared value bindings.
package settings

import (
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"gopkg.in/yaml.v3"
)

type Schema map[string]any
type Package struct {
	Native          bool
	Schema          Schema
	Bindings        map[string]string
	Defaults        map[string]any
	providerTargets map[string]bool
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
		if _, e := confined(base, "Chart.yaml"); e == nil {
			return basicSettings(base)
		}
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
			Source struct {
				Type string `yaml:"type"`
			} `yaml:"source"`
			Settings struct {
				Schema   any            `yaml:"schema"`
				Defaults map[string]any `yaml:"defaults"`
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
		if manifest.Spec.Source.Type == "legacy" {
			return nativeSettings(root, id)
		}
		return nil, fmt.Errorf("package has no settings schema; create a draft schema before editing")
	}
	normalized, e := json.Marshal(schema)
	if e != nil {
		return nil, fmt.Errorf("invalid settings schema")
	}
	if e = json.Unmarshal(normalized, &schema); e != nil {
		return nil, fmt.Errorf("invalid settings schema")
	}
	defaults := manifest.Spec.Settings.Defaults
	if defaults == nil {
		defaults = map[string]any{}
	}
	normalized, e = json.Marshal(defaults)
	if e != nil {
		return nil, fmt.Errorf("invalid package defaults")
	}
	if e = json.Unmarshal(normalized, &defaults); e != nil {
		return nil, fmt.Errorf("invalid package defaults")
	}
	schema, e = ExpandReferences(schema)
	if e != nil {
		return nil, e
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
	if manifest.Spec.Source.Type == "legacy" {
		return mergeLegacySettings(root, id, schema, bindings, defaults)
	}
	return &Package{Schema: schema, Bindings: bindings, Defaults: defaults}, nil
}
func Field(schema Schema, path string) (Schema, error) {
	cur := schema
	for _, p := range strings.Split(path, ".") {
		props, _ := cur["properties"].(map[string]any)
		next, ok := props[p].(map[string]any)
		if !ok {
			next, ok = cur["additionalProperties"].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("unknown setting %q", path)
			}
		}
		cur = next
	}
	return cur, nil
}

func checkSchema(schema Schema, depth int) error {
	if depth > 64 {
		return fmt.Errorf("schema nesting limit exceeded")
	}
	for key, value := range schema {
		switch key {
		case "type":
			allowed := map[string]bool{"object": true, "array": true, "string": true, "boolean": true, "integer": true, "number": true, "null": true}
			switch t := value.(type) {
			case string:
				if !allowed[t] {
					return fmt.Errorf("unsupported schema type")
				}
			case []any:
				if len(t) == 0 {
					return fmt.Errorf("empty schema type")
				}
				for _, raw := range t {
					x, ok := raw.(string)
					if !ok || !allowed[x] {
						return fmt.Errorf("unsupported schema type")
					}
				}
			default:
				return fmt.Errorf("invalid schema type")
			}
		case "properties":
			props, ok := value.(map[string]any)
			if !ok {
				return fmt.Errorf("invalid schema properties")
			}
			for _, raw := range props {
				sub, ok := raw.(map[string]any)
				if !ok {
					return fmt.Errorf("invalid schema property")
				}
				if e := checkSchema(sub, depth+1); e != nil {
					return e
				}
			}
		case "items", "if", "then", "else", "not":
			sub, ok := value.(map[string]any)
			if !ok {
				return fmt.Errorf("invalid schema %s", key)
			}
			if e := checkSchema(sub, depth+1); e != nil {
				return e
			}
		case "allOf", "anyOf", "oneOf":
			items, ok := value.([]any)
			if !ok || len(items) == 0 {
				return fmt.Errorf("invalid schema %s", key)
			}
			for _, raw := range items {
				sub, ok := raw.(map[string]any)
				if !ok {
					return fmt.Errorf("invalid schema %s", key)
				}
				if e := checkSchema(sub, depth+1); e != nil {
					return e
				}
			}
		case "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf", "minLength", "maxLength", "minItems", "maxItems":
			n, ok := value.(float64)
			if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
				return fmt.Errorf("invalid numeric schema keyword %s", key)
			}
			if (key == "minLength" || key == "maxLength" || key == "minItems" || key == "maxItems") && (n < 0 || math.Trunc(n) != n) {
				return fmt.Errorf("invalid schema bound %s", key)
			}
			if key == "multipleOf" && n <= 0 {
				return fmt.Errorf("invalid multipleOf")
			}
		case "required":
			fields, ok := value.([]any)
			if !ok {
				return fmt.Errorf("invalid required schema")
			}
			for _, field := range fields {
				if _, ok := field.(string); !ok {
					return fmt.Errorf("invalid required schema")
				}
			}
		case "pattern":
			pattern, ok := value.(string)
			if !ok {
				return fmt.Errorf("invalid schema pattern")
			}
			if _, e := regexp.Compile(pattern); e != nil {
				return fmt.Errorf("invalid schema pattern")
			}
		case "format":
			format, ok := value.(string)
			if !ok {
				return fmt.Errorf("invalid schema format")
			}
			switch format {
			case "uri", "email", "date-time", "hostname", "ipv4", "ipv6", "int32", "int64", "float", "double":
			default:
				return fmt.Errorf("unsupported schema format %s", format)
			}
		case "additionalProperties":
			switch x := value.(type) {
			case bool:
			case map[string]any:
				if e := checkSchema(x, depth+1); e != nil {
					return e
				}
			default:
				return fmt.Errorf("invalid additionalProperties schema")
			}
		case "$schema", "$id", "title", "description", "default", "examples", "readOnly", "writeOnly", "deprecated", "x-selfhost", "enum", "const", "uniqueItems":
		default:
			if !strings.HasPrefix(key, "x-") {
				return fmt.Errorf("unsupported schema keyword %s", key)
			}
		}
	}
	return nil
}

// Validate checks a complete effective settings object.
func Validate(schema Schema, v any, path string) error {
	if e := checkSchema(schema, 0); e != nil {
		return e
	}
	return validate(schema, v, path, 0, true, false)
}

// ValidatePartial checks edits while allowing required values to be supplied later.
func ValidatePartial(schema Schema, v any, path string) error {
	if e := checkSchema(schema, 0); e != nil {
		return e
	}
	return validate(schema, v, path, 0, false, false)
}
func validate(schema Schema, v any, path string, depth int, required, allowUnknown bool) error {
	if depth > 64 {
		return fmt.Errorf("%s: schema nesting limit exceeded", path)
	}
	for _, key := range []string{"$ref", "patternProperties", "dependentSchemas", "dependentRequired", "contains", "unevaluatedProperties"} {
		if _, ok := schema[key]; ok {
			return fmt.Errorf("%s: unsupported schema keyword %s", path, key)
		}
	}
	ext, _ := schema["x-selfhost"].(map[string]any)
	if ext["sensitive"] == true || schema["writeOnly"] == true {
		ref, ok := v.(string)
		if !ok || !strings.HasPrefix(ref, "vault://") || len(ref) <= len("vault://") {
			return fmt.Errorf("%s: sensitive settings require a vault:// reference", path)
		}
	}
	matches := func(t string) bool {
		switch t {
		case "object":
			_, ok := v.(map[string]any)
			return ok
		case "array":
			_, ok := v.([]any)
			return ok
		case "string":
			_, ok := v.(string)
			return ok
		case "boolean":
			_, ok := v.(bool)
			return ok
		case "number":
			_, ok := v.(float64)
			return ok
		case "integer":
			n, ok := v.(float64)
			return ok && math.Trunc(n) == n
		case "null":
			return v == nil
		}
		return false
	}
	if t, ok := schema["type"].(string); ok && !matches(t) {
		return fmt.Errorf("%s: expected %s", path, t)
	}
	if types, ok := schema["type"].([]any); ok {
		valid := false
		for _, raw := range types {
			if t, ok := raw.(string); ok && matches(t) {
				valid = true
			}
		}
		if !valid {
			return fmt.Errorf("%s: invalid type", path)
		}
	}
	if opts, ok := schema["enum"].([]any); ok {
		valid := false
		for _, option := range opts {
			if reflect.DeepEqual(option, v) {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf("%s: value is not in enum", path)
		}
	}
	if expected, ok := schema["const"]; ok && !reflect.DeepEqual(expected, v) {
		return fmt.Errorf("%s: value does not match required constant", path)
	}
	switch value := v.(type) {
	case map[string]any:
		props, _ := schema["properties"].(map[string]any)
		if required {
			if fields, ok := schema["required"].([]any); ok {
				for _, raw := range fields {
					field, ok := raw.(string)
					if !ok {
						return fmt.Errorf("%s: invalid required schema", path)
					}
					if _, exists := value[field]; !exists {
						return fmt.Errorf("%s.%s: required setting is missing", path, field)
					}
				}
			}
		}
		for key, child := range value {
			sub, ok := props[key].(map[string]any)
			if !ok {
				if extra, ok := schema["additionalProperties"].(map[string]any); ok {
					sub = extra
				} else if allowUnknown && schema["additionalProperties"] != false {
					continue
				} else if _, hasProps := schema["properties"]; !hasProps && schema["additionalProperties"] != false {
					continue
				} else {
					return fmt.Errorf("%s.%s: unknown setting", path, key)
				}
			}
			if e := validate(sub, child, path+"."+key, depth+1, required, false); e != nil {
				return e
			}
		}
	case []any:
		if n, ok := schema["minItems"].(float64); ok && len(value) < int(n) {
			return fmt.Errorf("%s: too few items", path)
		}
		if n, ok := schema["maxItems"].(float64); ok && len(value) > int(n) {
			return fmt.Errorf("%s: too many items", path)
		}
		if schema["uniqueItems"] == true {
			for i := range value {
				for j := 0; j < i; j++ {
					if reflect.DeepEqual(value[i], value[j]) {
						return fmt.Errorf("%s: duplicate array item", path)
					}
				}
			}
		}
		if raw, exists := schema["items"]; exists {
			sub, ok := raw.(map[string]any)
			if !ok {
				return fmt.Errorf("%s: unsupported array schema", path)
			}
			for i, item := range value {
				if e := validate(sub, item, fmt.Sprintf("%s[%d]", path, i), depth+1, required, false); e != nil {
					return e
				}
			}
		}
	case string:
		if min, ok := schema["minLength"].(float64); ok && len([]rune(value)) < int(min) {
			return fmt.Errorf("%s: string too short", path)
		}
		if max, ok := schema["maxLength"].(float64); ok && len([]rune(value)) > int(max) {
			return fmt.Errorf("%s: string too long", path)
		}
		if pattern, ok := schema["pattern"].(string); ok {
			re, e := regexp.Compile(pattern)
			if e != nil {
				return fmt.Errorf("%s: invalid schema pattern", path)
			}
			if !re.MatchString(value) {
				return fmt.Errorf("%s: invalid string format", path)
			}
		}
		if format, ok := schema["format"].(string); ok {
			valid := false
			switch format {
			case "uri":
				u, e := url.Parse(value)
				valid = e == nil && u.IsAbs()
			case "email":
				address, e := mail.ParseAddress(value)
				valid = e == nil && address.Address == value
			case "date-time":
				_, e := time.Parse(time.RFC3339, value)
				valid = e == nil
			case "hostname":
				valid = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`).MatchString(value) && !strings.Contains(value, "..")
			case "ipv4":
				ip := net.ParseIP(value)
				valid = ip != nil && ip.To4() != nil
			case "ipv6":
				ip := net.ParseIP(value)
				valid = ip != nil && ip.To4() == nil
			}
			if !valid {
				return fmt.Errorf("%s: invalid %s format", path, format)
			}
		}
	case float64:
		if format, ok := schema["format"].(string); ok {
			if format == "int32" && (math.Trunc(value) != value || value < -2147483648 || value > 2147483647) {
				return fmt.Errorf("%s: outside int32 range", path)
			}
			if format == "int64" && (math.Trunc(value) != value || value < -9223372036854775808.0 || value >= 9223372036854775808.0) {
				return fmt.Errorf("%s: outside int64 range", path)
			}
		}
		if min, ok := schema["minimum"].(float64); ok && value < min {
			return fmt.Errorf("%s: below minimum", path)
		}
		if max, ok := schema["maximum"].(float64); ok && value > max {
			return fmt.Errorf("%s: above maximum", path)
		}
		if min, ok := schema["exclusiveMinimum"].(float64); ok && value <= min {
			return fmt.Errorf("%s: below exclusive minimum", path)
		}
		if max, ok := schema["exclusiveMaximum"].(float64); ok && value >= max {
			return fmt.Errorf("%s: above exclusive maximum", path)
		}
		if step, ok := schema["multipleOf"].(float64); ok && (step <= 0 || math.Abs(value/step-math.Round(value/step)) > 1e-9) {
			return fmt.Errorf("%s: invalid numeric increment", path)
		}
	}
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		if raw, exists := schema[key]; exists {
			options, ok := raw.([]any)
			if !ok || len(options) == 0 {
				return fmt.Errorf("%s: invalid %s schema", path, key)
			}
			matches := 0
			for _, option := range options {
				sub, ok := option.(map[string]any)
				if !ok {
					return fmt.Errorf("%s: invalid %s schema", path, key)
				}
				if validate(sub, v, path, depth+1, required, true) == nil {
					matches++
				}
			}
			if key == "allOf" && matches != len(options) || key == "anyOf" && matches == 0 || key == "oneOf" && matches != 1 {
				return fmt.Errorf("%s: does not satisfy %s", path, key)
			}
		}
	}
	if raw, exists := schema["not"]; exists {
		sub, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: invalid not schema", path)
		}
		if validate(sub, v, path, depth+1, true, true) == nil {
			return fmt.Errorf("%s: excluded value", path)
		}
	}
	if raw, exists := schema["if"]; exists {
		condition, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: invalid condition", path)
		}
		branch := "else"
		if validate(condition, v, path, depth+1, true, true) == nil {
			branch = "then"
		}
		if b, exists := schema[branch]; exists {
			sub, ok := b.(map[string]any)
			if !ok {
				return fmt.Errorf("%s: invalid condition branch", path)
			}
			if e := validate(sub, v, path, depth+1, required, true); e != nil {
				return e
			}
		}
	}
	if ext != nil {
		widget, _ := ext["widget"].(string)
		switch widget {
		case "secretRef":
			ref, ok := v.(string)
			if !ok || !strings.HasPrefix(ref, "vault://") || len(ref) <= len("vault://") {
				return fmt.Errorf("%s: expected vault secret reference", path)
			}
		case "cpu", "memory", "storage":
			text, ok := v.(string)
			if !ok {
				return fmt.Errorf("%s: expected resource quantity", path)
			}
			if _, e := resources.Quantity(text, widget == "cpu"); e != nil {
				return fmt.Errorf("%s: invalid quantity", path)
			}
		case "cron":
			text, ok := v.(string)
			if !ok || !validCron(text) {
				return fmt.Errorf("%s: invalid cron expression", path)
			}
		}
	}
	return nil
}
func validCron(value string) bool {
	parts := strings.Fields(value)
	if len(parts) != 5 {
		return false
	}
	for i, part := range parts {
		max := []int{59, 23, 31, 12, 7}[i]
		min := 0
		if i == 2 || i == 3 {
			min = 1
		}
		for _, entry := range strings.Split(part, ",") {
			bits := strings.Split(entry, "/")
			if len(bits) > 2 {
				return false
			}
			if len(bits) == 2 {
				step, e := strconv.Atoi(bits[1])
				if e != nil || step <= 0 {
					return false
				}
			}
			if bits[0] == "*" {
				continue
			}
			bounds := strings.Split(bits[0], "-")
			if len(bounds) > 2 {
				return false
			}
			previous := -1
			for _, bound := range bounds {
				n, e := strconv.Atoi(bound)
				if e != nil || n < min || n > max || n < previous {
					return false
				}
				previous = n
			}
		}
	}
	return true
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
func redactValue(schema Schema, v any) any {
	x, _ := schema["x-selfhost"].(map[string]any)
	if x["sensitive"] == true || x["widget"] == "secretRef" || schema["writeOnly"] == true {
		return "[redacted]"
	}
	switch value := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, child := range value {
			sub, e := Field(schema, k)
			if e != nil {
				out[k] = "[redacted]"
			} else {
				out[k] = redactValue(sub, child)
			}
		}
		return out
	case []any:
		sub, ok := schema["items"].(map[string]any)
		if !ok {
			return "[redacted]"
		}
		out := make([]any, 0, len(value))
		for _, child := range value {
			out = append(out, redactValue(sub, child))
		}
		return out
	default:
		return value
	}
}
func Redact(schema Schema, m map[string]any) map[string]any {
	out, _ := redactValue(schema, m).(map[string]any)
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
