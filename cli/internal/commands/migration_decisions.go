package commands

import (
	"fmt"
	"os"
	"sort"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/spf13/cobra"
)

type migrationConsumer struct {
	Namespace        string `json:"namespace"`
	Release          string `json:"release"`
	Package          string `json:"package"`
	DeclaredNeed     string `json:"declaredNeed"`
	SelectedProvider string `json:"selectedProvider,omitempty"`
}

type migrationInstance struct {
	Namespace string `json:"namespace"`
	Release   string `json:"release"`
	Version   string `json:"version"`
}

type migrationDecision struct {
	Component        string              `json:"component"`
	LegacyRelease    string              `json:"legacyRelease,omitempty"`
	Registered       bool                `json:"registered"`
	Decision         string              `json:"decision"`
	EnabledInstances []migrationInstance `json:"enabledInstances"`
	Consumers        []migrationConsumer `json:"declaredConsumers"`
	EvidenceNeeded   []string            `json:"evidenceNeeded"`
}

// migrationDecisionsCmd is an offline inventory and review aid. It does not
// persist approvals or infer that a provider switch has already taken effect.
func migrationDecisionsCmd(g *Global) *cobra.Command {
	return &cobra.Command{
		Use: "migration-decisions", Short: "Report legacy retention and per-consumer cutover evidence", Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			paths, err := repoRoot()
			if err != nil {
				return err
			}
			c, err := catalog.Load(paths.Root)
			if err != nil {
				return err
			}
			state, persisted, err := desired(g)
			if err != nil {
				return err
			}
			if persisted {
				for _, warning := range c.Warnings {
					fmt.Fprintln(os.Stderr, "warning:", warning)
				}
			}
			names := []string{"vault", "consul", "valkey", "minio", "bytebase", "youtrack", "hub", "teamcity"}
			decisions := make([]migrationDecision, 0, len(names))
			for _, name := range names {
				legacy, registered := c.Legacy[name]
				d := migrationDecision{Component: name, Registered: registered, Decision: "retain", EnabledInstances: []migrationInstance{}, Consumers: []migrationConsumer{}, EvidenceNeeded: []string{
					"Name an accountable owner and identify each affected consumer and its replacement.",
					"Record a verified backup and a restoration exercise for this consumer's data and configuration.",
					"Document a rollback procedure, trigger, and recovery owner before cutover.",
				}}
				if registered {
					d.LegacyRelease = legacy.Namespace + "/" + name
				}
				for _, i := range state.Instances {
					if i.Cluster != g.Cluster || !i.Enabled {
						continue
					}
					if i.PackageRef == name {
						d.EnabledInstances = append(d.EnabledInstances, migrationInstance{i.Namespace, i.Release, i.Version})
					}
					entry, found := c.Legacy[i.PackageRef]
					if !registered || !found {
						continue
					}
					for _, need := range entry.Needs {
						if need != d.LegacyRelease {
							continue
						}
						capability := map[string]string{"valkey": "redis", "minio": "s3"}[name]
						d.Consumers = append(d.Consumers, migrationConsumer{i.Namespace, i.Release, i.PackageRef, need, i.Providers[capability]})
					}
				}
				sort.Slice(d.EnabledInstances, func(a, b int) bool {
					x, y := d.EnabledInstances[a], d.EnabledInstances[b]
					return x.Namespace+"/"+x.Release < y.Namespace+"/"+y.Release
				})
				sort.Slice(d.Consumers, func(a, b int) bool {
					x, y := d.Consumers[a], d.Consumers[b]
					return x.Namespace+"/"+x.Release < y.Namespace+"/"+y.Release
				})
				switch name {
				case "youtrack":
					d.EvidenceNeeded = append(d.EvidenceNeeded, "Export issues, history, attachments and permissions; reconcile counts and links in the destination.")
				case "hub":
					d.EvidenceNeeded = append(d.EvidenceNeeded, "Export users, groups, identity mappings and grants; verify access and recovery with the owner.")
				case "teamcity":
					d.EvidenceNeeded = append(d.EvidenceNeeded, "Export CI configuration, build history and credential references; verify equivalent pipelines and access.")
				}
				if name == "youtrack" || name == "hub" || name == "teamcity" {
					d.EvidenceNeeded = append(d.EvidenceNeeded, "Inventory and export repositories, branches, tags and permissions; verify a destination clone and restore.")
				}
				decisions = append(decisions, d)
			}
			return printJSON(map[string]any{
				"apiVersion": "selfhost.io/v1alpha1", "kind": "MigrationDecisionReport", "cluster": g.Cluster, "environment": g.Environment,
				"desiredStatePersisted": persisted, "decisions": decisions,
				"scope":   "Offline desired state and direct legacy registry needs only; running workloads, implicit connections, Vault injection, and data have not been inspected. A selected provider is intent, not evidence of cutover.",
				"cutover": "Retain each legacy component. Review one consumer at a time; do not remove shared services until all consumers and recovery evidence are accounted for.",
			})
		},
	}
}
