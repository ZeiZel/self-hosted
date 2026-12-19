package commands

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/ui"
	"github.com/spf13/cobra"
)

type appEntry = catalog.LegacyEntry

func loadAppRegistry() (map[string]appEntry, error) {
	paths, err := repoRoot()
	if err != nil {
		return nil, err
	}
	c, err := catalog.Load(paths.Root)
	if err != nil {
		return nil, err
	}
	for _, warning := range c.Warnings {
		fmt.Fprintln(os.Stderr, "warning:", warning)
	}
	return c.Legacy, nil
}
func sortedKeys(m map[string]appEntry) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func newServicesCmd(g *Global) *cobra.Command {
	cmd := &cobra.Command{Use: "services", Aliases: []string{"svc"}, Short: "Manage service selection"}

	var asJSON bool
	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List available services",
		RunE: func(c *cobra.Command, _ []string) error {
			reg, err := loadAppRegistry()
			if err != nil {
				return err
			}
			paths, err := repoRoot()
			if err != nil {
				return err
			}
			c, err := catalog.Load(paths.Root)
			if err != nil {
				return err
			}
			packages := map[string]catalog.Package{}
			for _, p := range c.Packages {
				packages[p.ID] = p
			}
			state, _, err := desired(g)
			if err != nil {
				return err
			}
			selected := map[string]appEntry{}
			counts := map[string]int{}
			for _, item := range state.Instances {
				if item.Cluster == g.Cluster {
					counts[item.Release]++
				}
			}
			for _, item := range state.Instances {
				if item.Cluster != g.Cluster {
					continue
				}
				e, ok := reg[item.PackageRef]
				if !ok {
					if p, found := packages[item.PackageRef]; found {
						e.Repo = p.Source.Type
						e.Chart = p.ID
					}
				}
				enabled := item.Enabled
				e.Installed = &enabled
				e.Namespace = item.Namespace
				e.Version = item.Version
				name := item.Release
				if counts[name] > 1 {
					name = item.Namespace + "/" + name
				}
				selected[name] = e
			}
			reg = selected
			if asJSON {
				return printJSON(reg)
			}
			rows := [][]string{}
			for _, name := range sortedKeys(reg) {
				e := reg[name]
				installed := "yes"
				if e.Installed != nil && !*e.Installed {
					installed = "no"
				}
				rows = append(rows, []string{name, e.Namespace, e.Repo, e.Chart, e.Version, installed})
			}
			ui.Header(fmt.Sprintf("Services (%d)", len(reg)))
			fmt.Println(ui.Table([]string{"Name", "Namespace", "Repo", "Chart", "Version", "Desired"}, rows))
			return nil
		},
	}
	list.Flags().BoolVar(&asJSON, "json", false, "Output as JSON")

	toggle := func(use, short, status string, enabled int) *cobra.Command {
		return &cobra.Command{
			Use: use + " <name>", Short: short, Args: cobra.ExactArgs(1),
			RunE: func(c *cobra.Command, args []string) error {
				state, exists, err := desired(g)
				if err != nil {
					return err
				}
				item, err := instances.Find(state, g.Cluster, args[0])
				if err != nil {
					return err
				}
				item.Enabled = enabled == 1
				if err := saveDesired(g, state, exists); err != nil {
					return err
				}
				ui.OK("%s %s", status, args[0])
				return nil
			},
		}
	}

	summary := &cobra.Command{
		Use: "summary", Short: "Summarise enabled/disabled services",
		RunE: func(c *cobra.Command, _ []string) error {
			state, _, err := desired(g)
			if err != nil {
				return err
			}
			enabled, disabled := 0, 0
			for _, item := range state.Instances {
				if item.Cluster != g.Cluster {
					continue
				}
				if item.Enabled {
					enabled++
				} else {
					disabled++
				}
			}

			ui.Header("Services Summary")
			ui.Info("total: %d   enabled: %d   disabled: %d", enabled+disabled, enabled, disabled)
			return nil
		},
	}

	selectCmd := &cobra.Command{
		Use: "select", Short: "Interactively choose which services to enable",
		RunE: func(c *cobra.Command, _ []string) error {
			state, exists, err := desired(g)
			if err != nil {
				return err
			}
			names := []string{}
			for _, item := range state.Instances {
				if item.Cluster == g.Cluster {
					names = append(names, item.Namespace+"/"+item.Release)
				}
			}
			sort.Strings(names)
			chosen, err := askMultiSelect("Select services to enable", names)
			if err != nil {
				return err
			}
			selected := map[string]bool{}
			for _, name := range chosen {
				selected[name] = true
			}
			for n := range state.Instances {
				if state.Instances[n].Cluster == g.Cluster {
					state.Instances[n].Enabled = selected[state.Instances[n].Namespace+"/"+state.Instances[n].Release]
				}
			}
			if err := saveDesired(g, state, exists); err != nil {
				return err
			}
			ui.OK("enabled %d service(s)", len(chosen))
			return nil
		},
	}

	configure := &cobra.Command{
		Use: "configure <name>", Aliases: []string{"config"}, Short: "Configure a service", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			state, exists, err := desired(g)
			if err != nil {
				return err
			}
			item, err := instances.Find(state, g.Cluster, args[0])
			if err != nil {
				return err
			}
			enable, err := confirm(fmt.Sprintf("Enable %s?", args[0]))
			if err != nil {
				return err
			}
			ns, err := askString("Namespace", item.Namespace)
			if err != nil {
				return err
			}
			if ns == "" {
				ns = item.Namespace
			}
			item.Namespace, item.Enabled = ns, enable
			if err := saveDesired(g, state, exists); err != nil {
				return err
			}
			ui.OK("configured %s (namespace=%s, enabled=%t)", args[0], ns, enable)
			return nil
		},
	}

	validate := &cobra.Command{
		Use: "validate", Short: "Validate service dependencies resolve within the registry",
		RunE: func(c *cobra.Command, _ []string) error {
			reg, err := loadAppRegistry()
			if err != nil {
				return err
			}
			problems := 0
			for _, name := range sortedKeys(reg) {
				for _, need := range reg[name].Needs {
					// needs are "namespace/service"; check the service half exists
					dep := need
					if i := strings.LastIndex(need, "/"); i >= 0 {
						dep = need[i+1:]
					}
					if _, ok := reg[dep]; !ok && !knownInfraDep(dep) {
						ui.Warn("%s needs %q which is not in the registry", name, need)
						problems++
					}
				}
			}
			if problems == 0 {
				ui.OK("all service dependencies resolve (%d services)", len(reg))
				return nil
			}
			return fmt.Errorf("%d unresolved dependency reference(s)", problems)
		},
	}

	cmd.AddCommand(
		list,
		selectCmd,
		configure,
		validate,
		toggle("enable", "Enable a service", "enabled", 1),
		toggle("disable", "Disable a service", "disabled", 0),
		summary,
		migrateInstancesCmd(g),
	)
	cmd.AddCommand(serviceObservationCommands(g)...)
	cmd.AddCommand(serviceLifecycleCommands(g)...)
	return cmd
}

// knownInfraDep lists dependency names that are platform components, not registry apps.
func knownInfraDep(name string) bool {
	switch name {
	case "traefik", "vault", "consul", "cert-manager", "authentik", "namespaces", "postgres", "postgresql":
		return true
	}
	return false
}
