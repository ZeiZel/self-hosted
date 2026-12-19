package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/dependencies"
	"github.com/ZeiZel/self-hosted/cli/internal/profiles"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
	"sort"
)

func wizardCmd(g *Global) *cobra.Command {
	return &cobra.Command{Use: "wizard", Short: "Preview a guided installation configuration", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		paths, e := repoRoot()
		if e != nil {
			return e
		}
		c, e := catalog.Load(paths.Root)
		if e != nil {
			return e
		}
		state, exists, e := desired(g)
		if e != nil {
			return e
		}
		nodes, e := buildNodes()
		if e != nil {
			return e
		}
		profile := "minimal"
		options := []huh.Option[string]{}
		for _, name := range profiles.Names {
			options = append(options, huh.NewOption(name, name))
		}
		if e = huh.NewForm(huh.NewGroup(huh.NewNote().Title("Inventory").Description(fmt.Sprintf("%d nodes have fresh, reachable allocatable observations. Capacity impact is unknown until workload manifests are supplied.", len(nodes))), huh.NewSelect[string]().Title("Installation profile").Options(options...).Value(&profile))).Run(); e != nil {
			return e
		}
		p, e := profiles.Read(paths.Root, profile, c)
		if e != nil {
			return e
		}
		known, e := profiles.Catalog(c)
		if e != nil {
			return e
		}
		choices := make([]huh.Option[string], 0, len(known))
		for _, pkg := range known {
			label := pkg.ID
			if pkg.License == "" {
				label += " (license unknown)"
			} else {
				label += " (" + pkg.License + ")"
			}
			choices = append(choices, huh.NewOption(label, pkg.ID))
		}
		selected := append([]string(nil), p.Packages...)
		if e = huh.NewForm(huh.NewGroup(huh.NewMultiSelect[string]().Title("Select packages (resource impact unknown)").Options(choices...).Value(&selected))).Run(); e != nil {
			return e
		}
		sort.Strings(selected)
		selectedSet := map[string]bool{}
		for _, id := range selected {
			selectedSet[id] = true
		}
		unknown := []string{}
		for _, pkg := range known {
			if selectedSet[pkg.ID] && pkg.License == "" {
				unknown = append(unknown, pkg.ID)
			}
		}
		if len(unknown) > 0 {
			accepted, e := confirm(fmt.Sprintf("Continue preview with unknown licenses for %v?", unknown))
			if e != nil {
				return e
			}
			if !accepted {
				return fmt.Errorf("preview cancelled; license decisions are required")
			}
		}
		candidate := *state
		candidate.Instances = append(candidate.Instances[:0:0], state.Instances...)
		found := map[string]bool{}
		changes := []map[string]any{}
		for i := range candidate.Instances {
			item := &candidate.Instances[i]
			if item.Cluster != g.Cluster {
				continue
			}
			wanted := selectedSet[item.PackageRef]
			found[item.PackageRef] = true
			if item.Enabled != wanted {
				changes = append(changes, map[string]any{"namespace": item.Namespace, "release": item.Release, "enabled": wanted})
			}
			item.Enabled = wanted
		}
		for _, id := range selected {
			if !found[id] {
				return fmt.Errorf("package %s has no instance; create an instance before planning", id)
			}
		}
		edits, e := wizardSettings(paths.Root, g.Cluster, &candidate)
		if e != nil {
			return e
		}
		providers, e := dependencies.Providers(paths.Root, g.Environment)
		if e != nil {
			return e
		}
		ordered, e := dependencies.Resolve(c, &candidate, g.Cluster, providers)
		if e != nil {
			return e
		}
		review := ""
		if e = huh.NewForm(huh.NewGroup(huh.NewNote().Title("Networking, VPN and telemetry").Description("Review these integrations separately; this preview does not modify them."), huh.NewNote().Title("Security, backups and updates").Description("Review policies separately. These integrations are not configured by this preview."), huh.NewInput().Title("Type PREVIEW to display the final diff").Value(&review))).Run(); e != nil {
			return e
		}
		if review != "PREVIEW" {
			return fmt.Errorf("preview cancelled")
		}
		if e = printJSON(map[string]any{"profile": profile, "instances": changes, "settings": edits, "orderedReleases": ordered, "resourceImpact": "unknown", "integrations": "review required", "applied": false}); e != nil {
			return e
		}
		save := false
		if e = huh.NewConfirm().Title("Save this desired state locally?").Description("Review the Git diff before committing. Deployment is a separate step.").Affirmative("Save").Negative("Leave unchanged").Value(&save).Run(); e != nil {
			return e
		}
		if !save {
			return nil
		}
		return saveDesired(g, &candidate, exists)
	}}
}
