package commands

import (
	"fmt"
	"strings"
)

// disableBundled verifies each declared target exists and is Boolean before
// adding the explicit false override, rejecting conflicts with user settings.
func disableBundled(values, output map[string]any, pointers []string) error {
	for _, pointer := range pointers {
		if !strings.HasPrefix(pointer, "/") || pointer == "/" {
			return fmt.Errorf("invalid bundled dependency pointer")
		}
		parts := strings.Split(pointer[1:], "/")
		source := values
		target := output
		for index, encoded := range parts {
			if strings.Contains(encoded, "~") {
				for i := 0; i < len(encoded); i++ {
					if encoded[i] == '~' {
						if i+1 >= len(encoded) || (encoded[i+1] != '0' && encoded[i+1] != '1') {
							return fmt.Errorf("invalid bundled dependency pointer")
						}
						i++
					}
				}
			}
			part := strings.NewReplacer("~1", "/", "~0", "~").Replace(encoded)
			value, exists := source[part]
			if !exists {
				return fmt.Errorf("bundled dependency target does not exist")
			}
			last := index == len(parts)-1
			if last {
				if _, ok := value.(bool); !ok {
					return fmt.Errorf("bundled dependency target is not Boolean")
				}
				if existing, ok := target[part]; ok {
					flag, ok := existing.(bool)
					if !ok || flag {
						return fmt.Errorf("bundled dependency conflicts with explicit settings")
					}
				}
				target[part] = false
				break
			}
			next, ok := value.(map[string]any)
			if !ok {
				return fmt.Errorf("bundled dependency path must traverse objects")
			}
			source = next
			if _, ok = target[part]; !ok {
				target[part] = map[string]any{}
			}
			target, ok = target[part].(map[string]any)
			if !ok {
				return fmt.Errorf("bundled dependency conflicts with settings")
			}
		}
	}
	return nil
}
