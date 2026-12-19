package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/profiles"
	"github.com/spf13/cobra"
	"strings"
)

func profileCmd(g *Global) *cobra.Command {
	root := &cobra.Command{Use: "profile", Short: "Inspect installation profiles"}
	root.AddCommand(&cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error { return printJSON(profiles.Names) }})
	for _, name := range []string{"plan", "export"} {
		var add, remove []string
		var oss, allowUnknown bool
		cmd := &cobra.Command{Use: name + " <profile>", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
			paths, e := repoRoot()
			if e != nil {
				return e
			}
			c, e := catalog.Load(paths.Root)
			if e != nil {
				return e
			}
			p, e := profiles.Read(paths.Root, args[0], c)
			if e != nil {
				return e
			}
			all, e := profiles.Catalog(c)
			if e != nil {
				return e
			}
			selected, e := profiles.Select(p, all, add, remove, oss, allowUnknown)
			if e != nil {
				return e
			}
			return printJSON(map[string]any{"profile": p.Name, "availability": p.Availability, "resources": p.Resources, "security": p.Security, "packages": selected})
		}}
		cmd.Flags().StringSliceVar(&add, "add", nil, "Add package IDs")
		cmd.Flags().StringSliceVar(&remove, "remove", nil, "Exclude package IDs")
		cmd.Flags().BoolVar(&oss, "oss-only", false, "Include recognized open source licenses only")
		cmd.Flags().BoolVar(&allowUnknown, "allow-unknown-license", false, "Record an owner decision to include unknown licenses")
		root.AddCommand(cmd)
	}
	return root
}
func catalogCmd(g *Global) *cobra.Command {
	root := &cobra.Command{Use: "catalog", Short: "Search local package metadata"}
	for _, name := range []string{"search", "info"} {
		name := name
		cmd := &cobra.Command{Use: name + " <query>", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
			p, e := repoRoot()
			if e != nil {
				return e
			}
			c, e := catalog.Load(p.Root)
			if e != nil {
				return e
			}
			all, e := profiles.Catalog(c)
			if e != nil {
				return e
			}
			found := []profiles.Info{}
			for _, i := range all {
				if (name == "info" && i.ID == args[0]) || (name == "search" && strings.Contains(strings.ToLower(i.ID), strings.ToLower(args[0]))) {
					found = append(found, i)
				}
			}
			if name == "info" && len(found) == 0 {
				return fmt.Errorf("unknown package %q", args[0])
			}
			return printJSON(found)
		}}
		root.AddCommand(cmd)
	}
	return root
}
