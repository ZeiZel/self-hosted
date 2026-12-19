package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
	"github.com/charmbracelet/huh"
)

var wizardSecretName = regexp.MustCompile(`(?i)(password|passwd|secret|token|credential|private.?key|api.?key)`)

func wizardSensitive(field settings.Schema, path string) bool {
	x, _ := field["x-selfhost"].(map[string]any)
	return wizardSecretName.MatchString(path) || field["writeOnly"] == true || x["sensitive"] == true || x["widget"] == "secretRef"
}
func wizardContainsSecrets(field settings.Schema, path string) bool {
	if wizardSensitive(field, path) {
		return true
	}
	if item, ok := field["items"].(map[string]any); ok && wizardContainsSecrets(item, path) {
		return true
	}
	props, _ := field["properties"].(map[string]any)
	for name, raw := range props {
		if sub, ok := raw.(map[string]any); ok && wizardContainsSecrets(sub, path+"."+name) {
			return true
		}
	}
	return false
}
func wizardRedact(field settings.Schema, path string, value any) any {
	if wizardSensitive(field, path) {
		return "[redacted]"
	}
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, child := range v {
			sub, e := settings.Field(field, k)
			if e != nil {
				out[k] = "[redacted]"
			} else {
				out[k] = wizardRedact(sub, path+"."+k, child)
			}
		}
		return out
	case []any:
		sub, ok := field["items"].(map[string]any)
		if !ok {
			return "[redacted]"
		}
		out := make([]any, 0, len(v))
		for _, child := range v {
			out = append(out, wizardRedact(sub, path, child))
		}
		return out
	default:
		return value
	}
}
func wizardSafeSettings(schema settings.Schema, values map[string]any) map[string]any {
	out := map[string]any{}
	for name, value := range values {
		field, e := settings.Field(schema, name)
		if e != nil {
			out[name] = "[redacted]"
		} else {
			out[name] = wizardRedact(field, name, value)
		}
	}
	return out
}

func wizardFieldType(field settings.Schema) string {
	if kind, ok := field["type"].(string); ok {
		return kind
	}
	if kinds, ok := field["type"].([]any); ok {
		result := ""
		for _, raw := range kinds {
			kind, ok := raw.(string)
			if !ok || kind == "null" {
				continue
			}
			if result != "" {
				return ""
			}
			result = kind
		}
		return result
	}
	return ""
}
func editableFields(schema settings.Schema, prefix string) []string {
	out := []string{}
	for _, key := range settings.Names(schema) {
		if strings.Contains(key, ".") {
			continue
		}
		field, e := settings.Field(schema, key)
		if e != nil || field["readOnly"] == true {
			continue
		}
		path := prefix + key
		switch wizardFieldType(field) {
		case "object":
			out = append(out, editableFields(field, path+".")...)
		case "number", "integer", "string", "boolean", "array":
			out = append(out, path)
		}
	}
	return out
}
func wizardField(field settings.Schema, path string, previous any) (any, error) {
	secret := wizardSensitive(field, path)
	var value any
	switch {
	case secret:
		raw := ""
		input := huh.NewInput().Title(path).Description("Enter a Vault reference; the value is hidden.").EchoMode(huh.EchoModePassword).Value(&raw).Validate(func(s string) error {
			if !strings.HasPrefix(s, "vault://") || len(s) <= len("vault://") {
				return fmt.Errorf("a vault:// reference is required")
			}
			return settings.Validate(field, s, path)
		})
		if e := input.Run(); e != nil {
			return nil, e
		}
		value = raw
	case wizardFieldType(field) == "boolean":
		b, _ := previous.(bool)
		if e := huh.NewConfirm().Title(path).Value(&b).Run(); e != nil {
			return nil, e
		}
		value = b
	case field["enum"] != nil:
		allowed, ok := field["enum"].([]any)
		if !ok || len(allowed) == 0 {
			return nil, fmt.Errorf("invalid choices for %s", path)
		}
		options := []huh.Option[int]{}
		selected := 0
		for n, v := range allowed {
			if fmt.Sprint(v) == fmt.Sprint(previous) {
				selected = n
			}
			options = append(options, huh.NewOption(fmt.Sprint(v), n))
		}
		if e := huh.NewSelect[int]().Title(path).Options(options...).Value(&selected).Run(); e != nil {
			return nil, e
		}
		value = allowed[selected]
	default:
		raw := ""
		if previous != nil && !wizardContainsSecrets(field, path) {
			if wizardFieldType(field) == "array" {
				data, e := json.Marshal(previous)
				if e != nil {
					return nil, e
				}
				raw = string(data)
			} else {
				raw = fmt.Sprint(previous)
			}
		}
		parse := func(input string) (any, error) {
			switch wizardFieldType(field) {
			case "string":
				return input, nil
			case "array":
				var a []any
				if e := json.Unmarshal([]byte(input), &a); e != nil {
					return nil, fmt.Errorf("enter a JSON array")
				}
				return a, nil
			default:
				return strconv.ParseFloat(input, 64)
			}
		}
		desc, _ := field["description"].(string)
		if wizardFieldType(field) == "array" {
			desc = "Enter a JSON array. " + desc
		}
		input := huh.NewInput().Title(path).Description(desc).Value(&raw).Validate(func(s string) error {
			v, e := parse(s)
			if e != nil {
				return e
			}
			return settings.Validate(field, v, path)
		})
		if wizardContainsSecrets(field, path) {
			input = input.EchoMode(huh.EchoModePassword)
		}
		if e := input.Run(); e != nil {
			return nil, e
		}
		v, e := parse(raw)
		if e != nil {
			return nil, e
		}
		value = v
	}
	if e := settings.Validate(field, value, path); e != nil {
		return nil, e
	}
	return value, nil
}
func hasWizardLock(item *instances.Instance, name string) bool {
	if item.Optimization == nil {
		return false
	}
	for _, key := range item.Optimization.Locked {
		if key == name {
			return true
		}
	}
	return false
}
func toggleWizardLock(item *instances.Instance, name string) bool {
	if item.Optimization == nil {
		item.Optimization = &instances.Optimization{}
	}
	out := []string{}
	found := false
	for _, key := range item.Optimization.Locked {
		if key == name {
			found = true
		} else {
			out = append(out, key)
		}
	}
	if !found {
		out = append(out, name)
	}
	sort.Strings(out)
	item.Optimization.Locked = out
	return !found
}
func wizardSettings(root, cluster string, state *instances.State, recommendations map[string]map[string]string) ([]map[string]any, error) {
	packages := map[int]*settings.Package{}
	options := []huh.Option[int]{huh.NewOption("Continue to plan", -1)}
	for n, item := range state.Instances {
		if !item.Enabled || item.Cluster != cluster {
			continue
		}
		p, e := settings.Load(root, item.PackageRef)
		if e != nil || len(editableFields(p.Schema, "")) == 0 {
			continue
		}
		packages[n] = p
		options = append(options, huh.NewOption(item.Namespace+"/"+item.Release, n))
	}
	changes := []map[string]any{}
	if len(packages) == 0 {
		return changes, nil
	}
	for {
		index := -1
		if e := huh.NewSelect[int]().Title("Edit service settings").Description("Review explicit settings and locks; cancel leaves Git unchanged.").Options(options...).Value(&index).Run(); e != nil {
			return nil, e
		}
		if index < 0 {
			return changes, nil
		}
		item, pkg := &state.Instances[index], packages[index]
		raw, e := json.Marshal(item.Settings)
		if e != nil {
			return nil, e
		}
		var fields map[string]any
		if e = json.Unmarshal(raw, &fields); e != nil {
			return nil, e
		}
		if fields == nil {
			fields = map[string]any{}
		}
		profile, e := settings.ProfileValues(root, item.Profile, item.PackageRef)
		if e != nil {
			return nil, e
		}
		names := editableFields(pkg.Schema, "")
		sort.Strings(names)
		query := ""
		for {
			effective, e := settings.Resolve(pkg, profile, fields)
			if e != nil {
				return nil, e
			}
			choices := []huh.Option[string]{huh.NewOption("Back to services", ""), huh.NewOption("Search fields", "#search")}
			for _, name := range names {
				if pkg.Bindings[name] == "" || query != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(query)) {
					continue
				}
				field, e := settings.Field(pkg.Schema, name)
				if e != nil {
					return nil, e
				}
				label := name
				ext, _ := field["x-selfhost"].(map[string]any)
				if ext["locked"] == true {
					label += " [schema locked]"
				}
				if hasWizardLock(item, name) {
					label += " [locked]"
				}
				if value, ok := settings.Get(effective, name); ok {
					label += " = " + fmt.Sprint(wizardRedact(field, name, value))
				}
				if auto := recommendations[item.Namespace+"/"+item.Release][name]; auto != "" {
					label += " (observed recommendation " + auto + ")"
				}
				choices = append(choices, huh.NewOption(label, name))
			}
			name := ""
			if e = huh.NewSelect[string]().Title(item.Namespace + "/" + item.Release).Description("Search, edit, reset or lock a supported field.").Options(choices...).Value(&name).Run(); e != nil {
				return nil, e
			}
			if name == "" {
				break
			}
			if name == "#search" {
				query, e = askString("Search field names (empty clears search)", query)
				if e != nil {
					return nil, e
				}
				continue
			}
			field, e := settings.Field(pkg.Schema, name)
			if e != nil {
				return nil, e
			}
			choicesActions := []string{"Edit", "Reset", "Lock automatic changes", "Unlock automatic changes", "Back"}
			action, e := askSelect("Action for "+name, choicesActions)
			if e != nil {
				return nil, e
			}
			if action == "Back" {
				continue
			}
			if action == "Lock automatic changes" || action == "Unlock automatic changes" {
				locked := hasWizardLock(item, name)
				if action == "Lock automatic changes" && !locked || action == "Unlock automatic changes" && locked {
					locked = toggleWizardLock(item, name)
					changes = append(changes, map[string]any{"release": item.Release, "namespace": item.Namespace, "field": name, "locked": locked})
				}
				continue
			}
			before, had := settings.Get(fields, name)
			var after any
			if action == "Edit" {
				current, ok := settings.Get(effective, name)
				if !ok {
					current = nil
				}
				after, e = wizardField(field, name, current)
				if e != nil {
					return nil, e
				}
			}
			snapshot, _ := json.Marshal(fields)
			settings.Set(fields, name, after, action == "Reset")
			next, e := settings.Resolve(pkg, profile, fields)
			if e == nil {
				e = settings.Validate(pkg.Schema, next, "settings")
			}
			if e != nil {
				_ = json.Unmarshal(snapshot, &fields)
				fmt.Fprintln(os.Stderr, "Invalid setting:", e)
				continue
			}
			item.Settings = fields
			change := map[string]any{"release": item.Release, "namespace": item.Namespace, "field": name, "action": strings.ToLower(action)}
			if had {
				change["before"] = wizardRedact(field, name, before)
			}
			if action == "Edit" {
				change["after"] = wizardRedact(field, name, after)
			}
			changes = append(changes, change)
		}
	}
}
