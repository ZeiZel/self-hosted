package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/chartimport"
	"github.com/ZeiZel/self-hosted/cli/internal/dependencies"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/profiles"
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"
)

func wizardCmd(g *Global) *cobra.Command {
	var placement placementInput
	var prometheus, token string
	var hours int
	cmd := &cobra.Command{Use: "wizard", Short: "Build a reviewable installation draft", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		paths, e := repoRoot()
		if e != nil {
			return e
		}
		c, e := catalog.Load(paths.Root)
		if e != nil {
			return e
		}
		original, exists, e := desired(g)
		if e != nil {
			return e
		}
		known, e := profiles.Catalog(c)
		if e != nil {
			return e
		}
		fresh := original.FreshClusters[g.Cluster]
		if !exists {
			mode, err := askSelect("Installation mode for "+g.Cluster, []string{"Preserve existing provider bindings", "New installation with OpenBao, Redis and SeaweedFS on demand", "Cancel"})
			if err != nil {
				return err
			}
			if mode == "Cancel" {
				return nil
			}
			fresh = strings.HasPrefix(mode, "New installation")
		}
		known = profiles.InstallationCatalog(known, fresh)
		snapshot, e := loadWizardResources(cmd.Context(), placement, prometheus, token, hours)
		if e != nil {
			return e
		}
		nodes, e := capacityNodes()
		if e != nil {
			return e
		}
		step := 0
		profile := ""
		search := ""
		selected := []string{}
		var p profiles.Profile
		var chosenSelection profiles.Selection
		var draft *instances.State
		stamp := ""
		edits := []map[string]any{}
		var ordered []dependencies.Release
		for {
			switch step {
			case 0:
				action, e := askSelect(fmt.Sprintf("Inventory: %d nodes have current allocatable observations", len(nodes)), []string{"Continue", "Cancel"})
				if e != nil {
					return e
				}
				if action == "Cancel" {
					fmt.Println("Wizard cancelled; desired state is unchanged.")
					return nil
				}
				step = 1
			case 1:
				options := append([]string{"Back"}, profiles.Names...)
				next, e := askSelect("Installation profile (availability is independent)", options)
				if e != nil {
					return e
				}
				if next == "Back" {
					step = 0
					continue
				}
				if profile != next {
					profile = next
					p, e = profiles.Read(paths.Root, profile, c)
					if e != nil {
						return e
					}
					p = profiles.InstallationProfile(p, fresh)
					selected = append([]string(nil), p.Packages...)
					stamp = ""
				}
				step = 2
			case 2:
				action, e := askSelect("Catalog: "+profile, []string{"Select visible packages", "Search", "Continue", "Back", "Cancel"})
				if e != nil {
					return e
				}
				switch action {
				case "Cancel":
					fmt.Println("Wizard cancelled; desired state is unchanged.")
					return nil
				case "Back":
					step = 1
					continue
				case "Search":
					search, e = askString("Search package names (empty clears search)", search)
					if e != nil {
						return e
					}
					continue
				case "Select visible packages":
					options := wizardCatalogOptions(known, original, g.Cluster, search, snapshot)
					if len(options) == 0 {
						fmt.Println("No packages match the search.")
						continue
					}
					visible := map[string]bool{}
					for _, item := range known {
						if search == "" || strings.Contains(strings.ToLower(item.ID), strings.ToLower(search)) {
							visible[item.ID] = true
						}
					}
					picked := []string{}
					for _, id := range selected {
						if visible[id] {
							picked = append(picked, id)
						}
					}
					if e = huh.NewMultiSelect[string]().Title("Packages (baseline CPU / memory shown when available)").Options(options...).Value(&picked).Run(); e != nil {
						return e
					}
					merged := map[string]bool{}
					for _, id := range selected {
						if !visible[id] {
							merged[id] = true
						}
					}
					for _, id := range picked {
						merged[id] = true
					}
					selected = selected[:0]
					for id := range merged {
						selected = append(selected, id)
					}
					sort.Strings(selected)
					continue
				case "Continue":
					step = 3
				}
			case 3:
				selectedSet := map[string]bool{}
				for _, id := range selected {
					selectedSet[id] = true
				}
				chosen, removed, e := wizardConflicts(known, selectedSet)
				if e != nil {
					fmt.Fprintln(os.Stderr, e)
					step = 2
					continue
				}
				profileInput := p
				profileInput.Packages = append([]string(nil), selected...)
				preliminary, e := profiles.SelectDetailed(profileInput, known, nil, removed, chosen, false, true, true)
				if e != nil {
					fmt.Fprintln(os.Stderr, "Profile:", e)
					step = 2
					continue
				}
				unknown, restricted := []string{}, []string{}
				for _, info := range preliminary.Packages {
					switch info.LicenseClass {
					case profiles.LicenseUnknown:
						unknown = append(unknown, info.ID)
					case profiles.LicenseRestricted:
						restricted = append(restricted, info.ID)
					}
				}
				allowUnknown, allowRestricted := false, false
				if len(unknown) > 0 {
					allowUnknown, e = confirm(fmt.Sprintf("Approve unknown licenses for %v?", unknown))
					if e != nil {
						return e
					}
					if !allowUnknown {
						removed = append(removed, unknown...)
					}
				}
				if len(restricted) > 0 {
					allowRestricted, e = confirm(fmt.Sprintf("Approve restricted editions for %v?", restricted))
					if e != nil {
						return e
					}
					if !allowRestricted {
						removed = append(removed, restricted...)
					}
				}
				chosenSelection, e = profiles.SelectDetailed(profileInput, known, nil, removed, chosen, false, allowUnknown, allowRestricted)
				if e != nil {
					fmt.Fprintln(os.Stderr, "Profile:", e)
					step = 2
					continue
				}
				if len(chosenSelection.Packages) == 0 {
					fmt.Fprintln(os.Stderr, "Profile selection contains no packages.")
					step = 2
					continue
				}
				fmt.Printf("Profile resolves to %d packages; %d exclusions require review.\n", len(chosenSelection.Packages), len(chosenSelection.Excluded))
				action, e := askSelect("Review selection and dependencies", []string{"Continue", "Back", "Cancel"})
				if e != nil {
					return e
				}
				if action == "Cancel" {
					fmt.Println("Wizard cancelled; desired state is unchanged.")
					return nil
				}
				if action == "Back" {
					step = 2
					continue
				}
				ids := []string{}
				for _, item := range chosenSelection.Packages {
					ids = append(ids, item.ID)
				}
				sort.Strings(ids)
				nextStamp := profile + "/" + strings.Join(ids, ",")
				if draft == nil || stamp != nextStamp {
					draft, e = copyWizardState(original)
					if e != nil {
						return e
					}
					if fresh && !exists {
						draft.FreshClusters = map[string]bool{g.Cluster: true}
					}
					active := map[string]bool{}
					for _, id := range ids {
						active[id] = true
					}
					present := map[string]bool{}
					for n := range draft.Instances {
						i := &draft.Instances[n]
						if i.Cluster == g.Cluster {
							i.Enabled = active[i.PackageRef]
							if i.Enabled {
								i.Profile = profile
							}
							present[i.PackageRef] = true
						}
					}
					for _, pkg := range chosenSelection.Packages {
						if !present[pkg.ID] {
							item, e := createWizardInstance(g, c, pkg)
							if e != nil {
								return e
							}
							item.Profile = profile
							draft.Instances = append(draft.Instances, item)
						}
					}
					if e = instances.Validate(draft, g.Environment); e != nil {
						return e
					}
					edits = nil
					stamp = nextStamp
				}
				licenseInfo := map[string]profiles.Info{}
				for _, pkg := range chosenSelection.Packages {
					licenseInfo[pkg.ID] = pkg
				}
				for n := range draft.Instances {
					i := &draft.Instances[n]
					if i.Cluster == g.Cluster && i.Enabled {
						info, ok := licenseInfo[i.PackageRef]
						if !ok {
							return fmt.Errorf("license metadata is missing for %s/%s", i.Namespace, i.Release)
						}
						_, versioned, err := chartimport.ResolveVersion(filepath.Join(paths.Root, "kubernetes", "catalog", i.PackageRef), i.Version)
						if err != nil {
							return fmt.Errorf("%s/%s: %w", i.Namespace, i.Release, err)
						}
						if !versioned && i.Version != info.Version {
							return fmt.Errorf("instance %s/%s has no reviewed chart for version %s", i.Namespace, i.Release, i.Version)
						}
						info.Version = i.Version
						if !profiles.Approved(info, i.LicenseApproval) {
							ok, err := confirm(fmt.Sprintf("Approve %s version %s for %s/%s? License %s (%s). Edition %s. Restrictions %v", info.ID, info.Version, i.Namespace, i.Release, info.License, info.LicenseSource, info.Edition, info.Restrictions))
							if err != nil {
								return err
							}
							if !ok {
								return fmt.Errorf("license approval declined for %s/%s", i.Namespace, i.Release)
							}
							i.LicenseApproval = profiles.Approval(info)
						}
					}
				}
				step = 4
			case 4:
				changed, e := wizardSettings(paths.Root, g.Cluster, draft, snapshot.recommendations)
				if e != nil {
					return e
				}
				edits = append(edits, changed...)
				action, e := askSelect("Settings draft", []string{"Continue", "Back", "Cancel"})
				if e != nil {
					return e
				}
				switch action {
				case "Cancel":
					fmt.Println("Wizard cancelled; desired state is unchanged.")
					return nil
				case "Back":
					step = 2
				default:
					step = 5
				}
			case 5:
				providers, e := dependencies.Providers(paths.Root, g.Environment)
				if e != nil {
					return e
				}
				if e = wizardProviders(known, draft, g.Cluster, providers); e != nil {
					return e
				}
				ordered, e = dependencies.Resolve(c, draft, g.Cluster, providers)
				if e != nil {
					fmt.Fprintln(os.Stderr, "Dependency resolution:", e)
					action, err := askSelect("Resolve dependency configuration", []string{"Back to settings", "Back to catalog", "Cancel"})
					if err != nil {
						return err
					}
					switch action {
					case "Back to settings":
						step = 4
					case "Back to catalog":
						step = 2
					default:
						fmt.Println("Wizard cancelled; desired state is unchanged.")
						return nil
					}
					continue
				}
				action, e := askSelect(fmt.Sprintf("Dependencies: %d ordered releases", len(ordered)), []string{"Continue", "Back", "Cancel"})
				if e != nil {
					return e
				}
				switch action {
				case "Cancel":
					fmt.Println("Wizard cancelled; desired state is unchanged.")
					return nil
				case "Back":
					step = 4
				default:
					step = 6
				}
			case 6:
				action, e := askSelect("Networking and VPN integration", []string{"Configure", "Keep current", "Back", "Cancel"})
				if e != nil {
					return e
				}
				switch action {
				case "Cancel":
					fmt.Println("Wizard cancelled; desired state is unchanged.")
					return nil
				case "Back":
					step = 5
					continue
				case "Configure":
					options := wizardClusterOptions(draft, g.Cluster)
					if e = wizardNetwork(&options); e == nil {
						e = instances.ValidateClusterOptions(options)
					}
					if e != nil {
						fmt.Fprintln(os.Stderr, "Invalid networking options:", e)
						continue
					}
					setWizardOptions(draft, g.Cluster, options)
				}
				step = 7
			case 7:
				action, e := askSelect("Telemetry integration", []string{"Configure", "Keep current", "Back", "Cancel"})
				if e != nil {
					return e
				}
				switch action {
				case "Cancel":
					fmt.Println("Wizard cancelled; desired state is unchanged.")
					return nil
				case "Back":
					step = 6
					continue
				case "Configure":
					options := wizardClusterOptions(draft, g.Cluster)
					if e = wizardTelemetry(&options); e == nil {
						e = instances.ValidateClusterOptions(options)
					}
					if e != nil {
						fmt.Fprintln(os.Stderr, "Invalid telemetry options:", e)
						continue
					}
					setWizardOptions(draft, g.Cluster, options)
				}
				step = 8
			case 8:
				action, e := askSelect("Security, backups and updates", []string{"Configure security", "Configure backups", "Configure updates", "Continue", "Back", "Cancel"})
				if e != nil {
					return e
				}
				switch action {
				case "Cancel":
					fmt.Println("Wizard cancelled; desired state is unchanged.")
					return nil
				case "Back":
					step = 7
					continue
				case "Continue":
					step = 9
					continue
				default:
					options := wizardClusterOptions(draft, g.Cluster)
					switch action {
					case "Configure security":
						e = wizardSecurity(&options)
					case "Configure backups":
						e = wizardBackup(&options)
					case "Configure updates":
						e = wizardUpdates(&options)
					}
					if e == nil {
						e = instances.ValidateClusterOptions(options)
					}
					if e != nil {
						fmt.Fprintln(os.Stderr, "Invalid options:", e)
						continue
					}
					setWizardOptions(draft, g.Cluster, options)
					continue
				}
			case 9:
				estimate, status := snapshot.placement(draft, g.Cluster, ordered, edits)
				optionsDiff := wizardOptionsDiff(original, draft, g.Cluster)
				if optionsDiff != nil {
					estimate = nil
					status = "integration options changed; render the candidate before estimating capacity"
				}
				preview := map[string]any{"profile": profile, "freshInstallation": fresh, "selection": chosenSelection, "changes": wizardDiff(paths.Root, g.Cluster, original, draft), "orderedReleases": ordered, "resourceImpact": status, "placement": estimate, "options": optionsDiff, "deployed": false}
				if e = printJSON(preview); e != nil {
					return e
				}
				action, e := askSelect("Final desired-state diff", []string{"Save desired state", "Back", "Cancel"})
				if e != nil {
					return e
				}
				switch action {
				case "Cancel":
					fmt.Println("Wizard cancelled; desired state is unchanged.")
					return nil
				case "Back":
					step = 8
				default:
					return saveDesired(g, draft, exists)
				}
			}
		}
	}}
	placement.flags(cmd)
	cmd.Flags().StringVar(&prometheus, "prometheus", "", "Trusted HTTPS Prometheus endpoint for recommendations")
	cmd.Flags().StringVar(&token, "prometheus-token-file", "", "Private Prometheus credential file")
	cmd.Flags().IntVar(&hours, "window-hours", 168, "Recommendation history window")
	return cmd
}
