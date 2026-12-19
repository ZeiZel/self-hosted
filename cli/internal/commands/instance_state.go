package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/chartimport"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/spf13/cobra"
	"os"
	"path/filepath"
)

func desired(g *Global) (*instances.State, bool, error) {
	p, e := repoRoot()
	if e != nil {
		return nil, false, e
	}
	s, exists, e := instances.Load(p.Root, g.Environment)
	if e != nil {
		return nil, false, e
	}
	if exists {
		return s, true, nil
	}
	c, e := catalog.Load(p.Root)
	if e != nil {
		return nil, false, e
	}
	for _, w := range c.Warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
	s = instances.Defaults(c, g.Environment, g.Cluster)
	if e = instances.ApplyLegacyEnvironment(p.Root, g.Environment, s); e != nil {
		return nil, false, e
	}
	return s, false, nil
}
func saveDesired(g *Global, s *instances.State, existed bool) error {
	if !existed {
		d, e := openDB()
		if e != nil {
			return e
		}
		defer d.Close()
		var n int
		if e = d.Conn().QueryRow("SELECT COUNT(*) FROM service_configs").Scan(&n); e != nil {
			return e
		}
		if n > 0 {
			return fmt.Errorf("local SQLite service preferences exist; preview and resolve with services migrate before saving desired state")
		}
	}
	p, e := repoRoot()
	if e != nil {
		return e
	}
	return instances.Save(p.Root, g.Environment, s)
}

// migrateInstancesCmd previews SQLite preferences before any desired-state write.
func migrateInstancesCmd(g *Global) *cobra.Command {
	var choice string
	var apply, asJSON bool
	cmd := &cobra.Command{Use: "migrate", Short: "Preview or migrate local service preferences", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		state, exists, err := desired(g)
		if err != nil {
			return err
		}
		d, err := openDB()
		if err != nil {
			return err
		}
		defer d.Close()
		rows, err := d.Conn().Query("SELECT name, namespace, enabled FROM service_configs ORDER BY name")
		if err != nil {
			return err
		}
		defer rows.Close()
		type change struct {
			Name             string `json:"name"`
			DesiredNamespace string `json:"desiredNamespace"`
			LocalNamespace   string `json:"localNamespace"`
			DesiredEnabled   bool   `json:"desiredEnabled"`
			LocalEnabled     bool   `json:"localEnabled"`
			DesiredVersion   string `json:"desiredVersion"`
			LocalVersion     string `json:"localVersion"`
			DesiredSource    string `json:"desiredSource"`
			Conflict         bool   `json:"conflict"`
		}
		changes := []change{}
		for rows.Next() {
			var name, ns string
			var enabled bool
			if err = rows.Scan(&name, &ns, &enabled); err != nil {
				return err
			}
			item, e := instances.Find(state, g.Cluster, name)
			if e != nil {
				return fmt.Errorf("local preference %q: %w", name, e)
			}
			source := "env.yaml and legacy registry"
			if exists {
				source = "selfhost-instances.yaml"
			}
			changes = append(changes, change{Name: name, DesiredNamespace: item.Namespace, LocalNamespace: ns, DesiredEnabled: item.Enabled, LocalEnabled: enabled, DesiredVersion: item.Version, LocalVersion: "unknown", DesiredSource: source, Conflict: item.Namespace != ns || item.Enabled != enabled})
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if asJSON {
			if err = printJSON(changes); err != nil {
				return err
			}
		} else {
			for _, c := range changes {
				fmt.Printf("%s: %s namespace=%s enabled=%t version=%s; SQLite namespace=%s enabled=%t version=unknown\n", c.Name, c.DesiredSource, c.DesiredNamespace, c.DesiredEnabled, c.DesiredVersion, c.LocalNamespace, c.LocalEnabled)
			}
			if len(changes) == 0 {
				fmt.Println("No local service preferences.")
			}
		}
		if !apply {
			return nil
		}
		if choice != "git" && choice != "sqlite" {
			return fmt.Errorf("choose --prefer=git or --prefer=sqlite when applying")
		}
		if choice == "sqlite" {
			for _, c := range changes {
				i, e := instances.Find(state, g.Cluster, c.Name)
				if e != nil {
					return e
				}
				i.Namespace = c.LocalNamespace
				i.Enabled = c.LocalEnabled
			}
		}
		if exists {
			fmt.Fprintln(os.Stderr, "warning: applying this migration replaces the current desired-state file")
		}
		p, err := repoRoot()
		if err != nil {
			return err
		}
		return instances.Save(p.Root, g.Environment, state)
	}}
	cmd.Flags().BoolVar(&apply, "apply", false, "Write resolved desired state")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output comparison as JSON")
	cmd.Flags().StringVar(&choice, "prefer", "", "Conflict resolution: git or sqlite")
	return cmd
}

func instancesCmd(g *Global) *cobra.Command {
	cmd := &cobra.Command{Use: "instances", Short: "Manage environment-scoped application instances"}
	list := &cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		s, _, e := desired(g)
		if e != nil {
			return e
		}
		out := []instances.Instance{}
		for _, i := range s.Instances {
			if i.Cluster == g.Cluster {
				i.Settings = nil
				out = append(out, i)
			}
		}
		return printJSON(out)
	}}
	var namespace, version, lockfile, profile string
	var enabled bool
	add := &cobra.Command{Use: "add <package> <release>", Args: cobra.ExactArgs(2), RunE: func(_ *cobra.Command, args []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		c, e := catalog.Load(p.Root)
		if e != nil {
			return e
		}
		found := false
		for _, pkg := range c.Packages {
			if pkg.ID == args[0] {
				if pkg.Source.Type != "local" && pkg.Source.Type != "legacy" {
					return fmt.Errorf("package %s uses unsupported deployment source %q; import a reviewed local chart first", pkg.ID, pkg.Source.Type)
				}
				found = true
				if version == "" {
					version = pkg.Version
				}
				if pkg.Source.Type == "local" {
					_, versioned, err := chartimport.ResolveVersion(filepath.Join(p.Root, "kubernetes", "catalog", pkg.ID), version)
					if err != nil {
						return err
					}
					if !versioned && version != pkg.Version {
						return fmt.Errorf("package %s version %s is unavailable", pkg.ID, version)
					}
				}
				break
			}
		}
		if !found {
			return fmt.Errorf("unknown package %q", args[0])
		}
		if namespace == "" {
			return fmt.Errorf("--namespace is required")
		}
		s, exists, e := desired(g)
		if e != nil {
			return e
		}
		s.Instances = append(s.Instances, instances.Instance{Cluster: g.Cluster, Environment: g.Environment, Namespace: namespace, Release: args[1], PackageRef: args[0], Version: version, Enabled: enabled, Lockfile: lockfile, Profile: profile})
		return saveDesired(g, s, exists)
	}}
	add.Flags().StringVar(&namespace, "namespace", "", "Instance namespace")
	add.Flags().StringVar(&version, "version", "", "Pinned package version")
	add.Flags().StringVar(&profile, "profile", "", "Profile supplying default settings")
	add.Flags().StringVar(&lockfile, "lockfile", "", "Lockfile reference")
	add.Flags().BoolVar(&enabled, "enabled", true, "Enable the instance")
	cmd.AddCommand(list, add, instanceProviderCmd(g))
	return cmd
}
