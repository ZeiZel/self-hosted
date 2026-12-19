package commands

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
	"github.com/charmbracelet/huh"
)

func editableFields(schema settings.Schema, prefix string) []string {
	var result []string
	for _, key := range settings.Names(schema) {
		if strings.Contains(key, ".") {
			continue
		}
		field, e := settings.Field(schema, key)
		if e != nil || field["readOnly"] == true || field["writeOnly"] == true {
			continue
		}
		x, _ := field["x-selfhost"].(map[string]any)
		if x["sensitive"] == true || x["widget"] == "secretRef" || x["locked"] == true {
			continue
		}
		switch field["type"] {
		case "object":
			result = append(result, editableFields(field, prefix+key+".")...)
		case "number", "integer", "string", "boolean":
			result = append(result, prefix+key)
		}
	}
	return result
}
func wizardField(field settings.Schema, path string, previous any) (any, error) {
	var value any
	switch {
	case field["type"] == "boolean":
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
		if previous != nil {
			raw = fmt.Sprint(previous)
		}
		parse := func(input string) (any, error) {
			if field["type"] == "string" {
				return input, nil
			}
			return strconv.ParseFloat(input, 64)
		}
		desc, _ := field["description"].(string)
		input := huh.NewInput().Title(path).Description(desc).Value(&raw).Validate(func(s string) error {
			v, e := parse(s)
			if e != nil {
				return e
			}
			return settings.Validate(field, v, path)
		})
		if e := input.Run(); e != nil {
			return nil, e
		}
		v, e := parse(raw)
		if e != nil {
			return nil, e
		}
		value = v
	}
	return value, settings.Validate(field, value, path)
}
func wizardSettings(root, cluster string, state *instances.State) ([]map[string]any, error) {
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
		if e := huh.NewSelect[int]().Title("Edit service settings").Description("Only supported, unlocked fields are editable.").Options(options...).Value(&index).Run(); e != nil {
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
		names := editableFields(pkg.Schema, "")
		sort.Strings(names)
		for {
			choices := []huh.Option[string]{huh.NewOption("Back to services", "")}
			for _, name := range names {
				if pkg.Bindings[name] == "" {
					continue
				}
				v, ok := settings.Get(fields, name)
				label := name
				if ok {
					label += " = " + fmt.Sprint(v)
				}
				choices = append(choices, huh.NewOption(label, name))
			}
			name := ""
			if e = huh.NewSelect[string]().Title(item.Namespace + "/" + item.Release).Options(choices...).Value(&name).Run(); e != nil {
				return nil, e
			}
			if name == "" {
				break
			}
			field, e := settings.Field(pkg.Schema, name)
			if e != nil {
				return nil, e
			}
			old, ok := settings.Get(fields, name)
			if !ok {
				old = field["default"]
			}
			value, e := wizardField(field, name, old)
			if e != nil {
				return nil, e
			}
			settings.Set(fields, name, value, false)
			if e = settings.Validate(pkg.Schema, fields, "settings"); e != nil {
				return nil, e
			}
			item.Settings = fields
			changes = append(changes, map[string]any{"release": item.Release, "namespace": item.Namespace, "field": name, "before": old, "after": value})
		}
	}
}
