package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"

	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

func settingsEditorCommands(g *Global) []*cobra.Command {
	var write bool
	draft := &cobra.Command{Use: "draft <package>", Short: "Generate a type-only draft schema from chart values", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		b, e := settings.Draft(p.Root, args[0])
		if e != nil {
			return e
		}
		if !write {
			fmt.Print(string(b))
			return nil
		}
		dir := filepath.Join(p.Root, "kubernetes", "catalog", args[0])
		info, e := os.Lstat(dir)
		if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("writing a draft requires an existing catalog package directory")
		}
		path := filepath.Join(dir, "settings.schema.json")
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if e != nil {
			return e
		}
		if _, e = f.Write(b); e != nil {
			f.Close()
			os.Remove(path)
			return e
		}
		if e = f.Close(); e != nil {
			os.Remove(path)
			return e
		}
		fmt.Println("Draft schema written; review bindings and sensitive fields before use.")
		return nil
	}}
	draft.Flags().BoolVar(&write, "write", false, "Write a new schema file without overwriting an existing file")
	edit := &cobra.Command{Use: "edit <instance>", Short: "Edit explicit settings in a YAML editor", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		state, exists, e := desired(g)
		if e != nil {
			return e
		}
		item, e := instances.Find(state, g.Cluster, args[0])
		if e != nil {
			return e
		}
		p, e := repoRoot()
		if e != nil {
			return e
		}
		pkg, e := settings.Load(p.Root, item.PackageRef)
		if e != nil {
			return e
		}
		profile, e := settings.ProfileValues(p.Root, item.Profile, item.PackageRef)
		if e != nil {
			return e
		}
		current, e := settings.Resolve(pkg, profile, item.Settings)
		if e != nil {
			return e
		}
		if e = settings.ValidatePartial(pkg.Schema, current, "settings"); e != nil {
			return fmt.Errorf("existing settings must be valid and use secret references before editing: %w", e)
		}
		editor := os.Getenv("VISUAL")
		if editor == "" {
			editor = os.Getenv("EDITOR")
		}
		if editor == "" {
			return fmt.Errorf("set VISUAL or EDITOR to an editor executable")
		}
		binary, e := exec.LookPath(editor)
		if e != nil {
			return fmt.Errorf("editor executable is unavailable")
		}
		f, e := os.CreateTemp("", "selfhost-settings-*.yaml")
		if e != nil {
			return e
		}
		defer os.Remove(f.Name())
		if e = f.Chmod(0600); e != nil {
			f.Close()
			return e
		}
		original := item.Settings
		if original == nil {
			original = map[string]any{}
		}
		data, e := yaml.Marshal(original)
		if e != nil {
			f.Close()
			return e
		}
		if _, e = f.Write(data); e != nil {
			f.Close()
			return e
		}
		if e = f.Close(); e != nil {
			return e
		}
		run := exec.CommandContext(cmd.Context(), binary, f.Name())
		run.Stdin = os.Stdin
		run.Stdout = os.Stdout
		run.Stderr = os.Stderr
		if e = run.Run(); e != nil {
			return fmt.Errorf("editor cancelled or failed")
		}
		info, e := os.Lstat(f.Name())
		if e != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return fmt.Errorf("invalid edited settings file")
		}
		edited, e := os.ReadFile(f.Name())
		if e != nil {
			return e
		}
		var candidate map[string]any
		if yaml.Unmarshal(edited, &candidate) != nil {
			return fmt.Errorf("edited settings are not valid YAML")
		}
		if candidate == nil {
			candidate = map[string]any{}
		}
		raw, e := json.Marshal(candidate)
		if e != nil {
			return fmt.Errorf("invalid settings")
		}
		if e = json.Unmarshal(raw, &candidate); e != nil {
			return e
		}
		effective, e := settings.Resolve(pkg, profile, candidate)
		if e != nil {
			return e
		}
		if e = settings.Validate(pkg.Schema, effective, "settings"); e != nil {
			return e
		}
		old, e := json.Marshal(original)
		if e != nil {
			return e
		}
		var normalized map[string]any
		if e = json.Unmarshal(old, &normalized); e != nil {
			return e
		}
		if reflect.DeepEqual(normalized, candidate) {
			fmt.Println("Settings unchanged.")
			return nil
		}
		item.Settings = candidate
		return saveDesired(g, state, exists)
	}}
	return []*cobra.Command{draft, edit}
}
