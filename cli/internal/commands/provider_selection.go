package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/dependencies"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/spf13/cobra"
)

func instanceProviderCmd(g *Global) *cobra.Command {
	var clear bool
	cmd := &cobra.Command{Use: "provider <instance> <capability> [provider]", Short: "Choose an explicit capability provider", Args: cobra.RangeArgs(2, 3), RunE: func(_ *cobra.Command, args []string) error {
		state, exists, e := desired(g)
		if e != nil {
			return e
		}
		item, e := instances.Find(state, g.Cluster, args[0])
		if e != nil {
			return e
		}
		if clear {
			if len(args) != 2 {
				return fmt.Errorf("--clear does not take a provider")
			}
			delete(item.Providers, args[1])
		} else {
			if len(args) != 3 {
				return fmt.Errorf("provider ID is required")
			}
			p, e := repoRoot()
			if e != nil {
				return e
			}
			providers, e := dependencies.Providers(p.Root, g.Environment)
			if e != nil {
				return e
			}
			provider, ok := providers[args[2]]
			if !ok || provider.Capability != args[1] {
				return fmt.Errorf("provider does not supply the requested capability")
			}
			if item.Providers == nil {
				item.Providers = map[string]string{}
			}
			item.Providers[args[1]] = args[2]
		}
		return saveDesired(g, state, exists)
	}}
	cmd.Flags().BoolVar(&clear, "clear", false, "Remove the explicit provider selection")
	return cmd
}
