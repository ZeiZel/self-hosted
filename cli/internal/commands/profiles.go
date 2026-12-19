package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/dependencies"
	"github.com/ZeiZel/self-hosted/cli/internal/profiles"
	"github.com/spf13/cobra"
	"strings"
)

func profileCmd(g *Global) *cobra.Command {
	root := &cobra.Command{Use: "profile", Short: "Inspect installation profiles"}
	root.AddCommand(&cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error { return printJSON(profiles.Names) }})
	for _, name := range []string{"plan", "export"} {
		var add, remove, choose []string
		var oss, allowUnknown, allowRestricted, newInstall bool
		var availability, resourcePolicy, security string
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
			state, exists, e := desired(g)
			if e != nil {
				return e
			}
			fresh := state.FreshClusters[g.Cluster]
			if newInstall && exists && !fresh {
				return fmt.Errorf("cannot convert persisted installations with --fresh")
			}
			fresh = fresh || newInstall
			all = profiles.InstallationCatalog(all, fresh)
			p = profiles.InstallationProfile(p, fresh)
			selected, e := profiles.SelectDetailed(p, all, add, remove, choose, oss, allowUnknown, allowRestricted)
			if e != nil {
				return e
			}
			if availability != "" {
				switch availability {
				case "single-node", "high-availability", "custom":
					p.Availability = availability
				default:
					return fmt.Errorf("invalid availability policy")
				}
			}
			if resourcePolicy != "" {
				switch resourcePolicy {
				case "minimal", "balanced", "performance", "custom":
					p.Resources = resourcePolicy
				default:
					return fmt.Errorf("invalid resource policy")
				}
			}
			if security != "" {
				switch security {
				case "minimal", "maximum", "custom":
					p.Security = security
				default:
					return fmt.Errorf("invalid security policy")
				}
			}
			candidate := *state
			if fresh && !exists {
				candidate.FreshClusters = map[string]bool{g.Cluster: true}
			}
			candidate.Instances = append(candidate.Instances[:0:0], state.Instances...)
			selectedSet := map[string]bool{}
			present := map[string]bool{}
			for _, pkg := range selected.Packages {
				selectedSet[pkg.ID] = true
			}
			for n := range candidate.Instances {
				i := &candidate.Instances[n]
				if i.Cluster == g.Cluster {
					i.Enabled = selectedSet[i.PackageRef]
					present[i.PackageRef] = true
				}
			}
			blockers := []string{}
			for _, pkg := range selected.Packages {
				if !present[pkg.ID] {
					blockers = append(blockers, "create an instance for "+pkg.ID)
				}
			}
			var resolution any
			if len(blockers) == 0 {
				providers, e := dependencies.Providers(paths.Root, g.Environment)
				if e != nil {
					return e
				}
				resolved, e := dependencies.ResolveDetailed(c, &candidate, g.Cluster, providers)
				if e != nil {
					blockers = append(blockers, e.Error())
				} else {
					resolution = resolved
				}
			}
			return printJSON(map[string]any{"profile": p.Name, "freshInstallation": fresh, "availability": p.Availability, "resources": p.Resources, "security": p.Security, "selection": selected, "resolution": resolution, "blockers": blockers, "resourceImpact": "unknown"})
		}}
		cmd.Flags().StringSliceVar(&add, "add", nil, "Add package IDs")
		cmd.Flags().StringSliceVar(&remove, "remove", nil, "Exclude package IDs")
		cmd.Flags().StringSliceVar(&choose, "choose", nil, "Explicitly choose a package in a conflict")
		cmd.Flags().BoolVar(&allowRestricted, "allow-restricted", false, "Record an owner decision for restricted editions")
		cmd.Flags().StringVar(&availability, "availability", "", "Availability policy, independent of profile")
		cmd.Flags().StringVar(&resourcePolicy, "resource-policy", "", "Resource policy, independent of profile")
		cmd.Flags().StringVar(&security, "security", "", "Security policy, independent of profile")
		cmd.Flags().BoolVar(&newInstall, "fresh", false, "Preview a new installation without legacy providers")
		cmd.Flags().BoolVar(&oss, "oss-only", false, "Include recognized open source licenses only")
		cmd.Flags().BoolVar(&allowUnknown, "allow-unknown-license", false, "Record an owner decision to include unknown licenses")
		root.AddCommand(cmd)
	}
	return root
}
func catalogCmd(g *Global) *cobra.Command {
	root := &cobra.Command{Use: "catalog", Short: "Search local package metadata"}
	for _, name := range []string{"search", "info", "dependencies"} {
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
				if ((name == "info" || name == "dependencies") && i.ID == args[0]) || (name == "search" && strings.Contains(strings.ToLower(i.ID), strings.ToLower(args[0]))) {
					found = append(found, i)
				}
			}
			if (name == "info" || name == "dependencies") && len(found) == 0 {
				return fmt.Errorf("unknown package %q", args[0])
			}
			if name == "dependencies" {
				item := found[0]
				return printJSON(map[string]any{"package": item.ID, "releaseDependencies": item.Dependencies, "unresolved": item.Unresolved, "capabilities": item.Capabilities})
			}
			return printJSON(found)
		}}
		root.AddCommand(cmd)
	}
	return root
}
