package commands

import (
	"encoding/json"
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

func settingsCmd(g *Global) *cobra.Command {
	root := &cobra.Command{Use: "settings", Short: "Inspect and edit instance settings"}
	load := func(name string) (*instances.State, bool, *instances.Instance, *settings.Package, error) {
		state, exists, e := desired(g)
		if e != nil {
			return nil, false, nil, nil, e
		}
		item, e := instances.Find(state, g.Cluster, name)
		if e != nil {
			return nil, false, nil, nil, e
		}
		paths, e := repoRoot()
		if e != nil {
			return nil, false, nil, nil, e
		}
		pkg, e := settings.Load(paths.Root, item.PackageRef)
		if e != nil {
			return nil, false, nil, nil, e
		}
		if item.Settings == nil {
			item.Settings = map[string]any{}
		}
		b, e := json.Marshal(item.Settings)
		if e != nil {
			return nil, false, nil, nil, e
		}
		if e = json.Unmarshal(b, &item.Settings); e != nil {
			return nil, false, nil, nil, e
		}
		return state, exists, item, pkg, nil
	}
	for _, action := range []string{"list", "describe", "get", "set", "validate", "diff", "export", "reset"} {
		action := action
		arity := 1
		if action == "describe" || action == "get" || action == "reset" {
			arity = 2
		}
		if action == "set" {
			arity = 3
		}
		cmd := &cobra.Command{Use: action + " <instance> [setting] [json-value]", Args: cobra.ExactArgs(arity), RunE: func(_ *cobra.Command, args []string) error {
			state, exists, item, pkg, e := load(args[0])
			if e != nil {
				return e
			}
			paths, e := repoRoot()
			if e != nil {
				return e
			}
			profile, e := settings.ProfileValues(paths.Root, item.Profile, item.PackageRef)
			if e != nil {
				return e
			}
			effective, e := settings.Resolve(pkg, profile, item.Settings)
			if e != nil {
				return e
			}
			switch action {
			case "list":
				return printJSON(settings.Names(pkg.Schema))
			case "describe":
				field, e := settings.Field(pkg.Schema, args[1])
				if e != nil {
					return e
				}
				safe := map[string]any{}
				for _, k := range []string{"type", "title", "description", "minimum", "maximum", "x-selfhost"} {
					if v, ok := field[k]; ok {
						safe[k] = v
					}
				}
				return printJSON(safe)
			case "get":
				if _, e = settings.Field(pkg.Schema, args[1]); e != nil {
					return e
				}
				redacted := settings.Redact(pkg.Schema, effective)
				v, ok := settings.Get(redacted, args[1])
				if !ok {
					return fmt.Errorf("setting %q has no effective value", args[1])
				}
				return printJSON(v)
			case "diff":
				baseline, e := settings.Resolve(pkg, profile, nil)
				if e != nil {
					return e
				}
				return printJSON(map[string]any{"defaults": settings.Redact(pkg.Schema, baseline), "effective": settings.Redact(pkg.Schema, effective), "explicit": settings.Redact(pkg.Schema, item.Settings)})
			case "export":
				data, e := yaml.Marshal(settings.Redact(pkg.Schema, effective))
				if e != nil {
					return e
				}
				fmt.Print(string(data))
				return nil
			case "validate":
				if e = settings.Validate(pkg.Schema, effective, "settings"); e != nil {
					return e
				}
				fmt.Println("Settings are valid.")
				return nil
			case "set":
				field, e := settings.Field(pkg.Schema, args[1])
				if e != nil {
					return e
				}
				var value any
				if e = json.Unmarshal([]byte(args[2]), &value); e != nil {
					return fmt.Errorf("value must be valid JSON")
				}
				if e = settings.Validate(field, value, args[1]); e != nil {
					return e
				}
				x, _ := field["x-selfhost"].(map[string]any)
				if x["sensitive"] == true || field["writeOnly"] == true {
					str, ok := value.(string)
					if !ok || len(str) < 8 || str[:8] != "vault://" {
						return fmt.Errorf("sensitive settings must use a vault:// reference")
					}
				}
				settings.Set(item.Settings, args[1], value, false)
			case "reset":
				if _, e = settings.Field(pkg.Schema, args[1]); e != nil {
					return e
				}
				settings.Set(item.Settings, args[1], nil, true)
			}
			effective, e = settings.Resolve(pkg, profile, item.Settings)
			if e != nil {
				return e
			}
			if e = settings.Validate(pkg.Schema, effective, "settings"); e != nil {
				return e
			}
			return saveDesired(g, state, exists)
		}}
		root.AddCommand(cmd)
	}
	root.AddCommand(automaticSettings(g))
	root.AddCommand(settingsEditorCommands(g)...)
	return root
}
