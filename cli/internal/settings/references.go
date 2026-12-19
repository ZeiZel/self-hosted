package settings

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// ExpandReferences resolves only local JSON Pointer references and rejects cycles.
// It never fetches schemas from a URL or outside the declared document.
func ExpandReferences(root Schema) (Schema, error) {
	var walk func(map[string]any, map[string]bool, int) (map[string]any, error)
	walk = func(input map[string]any, active map[string]bool, depth int) (map[string]any, error) {
		if depth > 64 {
			return nil, fmt.Errorf("schema reference nesting limit exceeded")
		}
		out := map[string]any{}
		if raw, ok := input["$ref"]; ok {
			ref, ok := raw.(string)
			if !ok || !strings.HasPrefix(ref, "#/") {
				return nil, fmt.Errorf("only local schema references are supported")
			}
			if active[ref] {
				return nil, fmt.Errorf("cyclic schema reference")
			}
			var current any = map[string]any(root)
			for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
				part = strings.NewReplacer("~1", "/", "~0", "~").Replace(part)
				switch x := current.(type) {
				case map[string]any:
					var exists bool
					current, exists = x[part]
					if !exists {
						return nil, fmt.Errorf("schema reference does not exist")
					}
				case []any:
					n, e := strconv.Atoi(part)
					if e != nil || n < 0 || n >= len(x) || strconv.Itoa(n) != part {
						return nil, fmt.Errorf("invalid schema reference index")
					}
					current = x[n]
				default:
					return nil, fmt.Errorf("invalid schema reference path")
				}
			}
			target, ok := current.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("schema reference is not an object")
			}
			next := map[string]bool{}
			for k, v := range active {
				next[k] = v
			}
			next[ref] = true
			resolved, e := walk(target, next, depth+1)
			if e != nil {
				return nil, e
			}
			for k, v := range resolved {
				out[k] = v
			}
		}
		for key, value := range input {
			if key == "$ref" || key == "$defs" || key == "definitions" {
				continue
			}
			var resolved any = value
			switch key {
			case "properties", "patternProperties":
				props, ok := value.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("invalid schema properties")
				}
				result := map[string]any{}
				for name, raw := range props {
					sub, ok := raw.(map[string]any)
					if !ok {
						return nil, fmt.Errorf("invalid schema property")
					}
					child, e := walk(sub, active, depth+1)
					if e != nil {
						return nil, e
					}
					result[name] = child
				}
				resolved = result
			case "items", "if", "then", "else", "not", "additionalProperties":
				if sub, ok := value.(map[string]any); ok {
					child, e := walk(sub, active, depth+1)
					if e != nil {
						return nil, e
					}
					resolved = child
				}
			case "allOf", "anyOf", "oneOf":
				items, ok := value.([]any)
				if !ok {
					return nil, fmt.Errorf("invalid schema alternatives")
				}
				result := make([]any, 0, len(items))
				for _, raw := range items {
					sub, ok := raw.(map[string]any)
					if !ok {
						return nil, fmt.Errorf("invalid schema alternative")
					}
					child, e := walk(sub, active, depth+1)
					if e != nil {
						return nil, e
					}
					result = append(result, child)
				}
				resolved = result
			}
			if previous, exists := out[key]; exists && !reflect.DeepEqual(previous, resolved) {
				switch key {
				case "title", "description", "default", "examples":
				default:
					return nil, fmt.Errorf("conflicting sibling schema constraints for %s", key)
				}
			}
			out[key] = resolved
		}
		return out, nil
	}
	return walk(map[string]any(root), map[string]bool{}, 0)
}
