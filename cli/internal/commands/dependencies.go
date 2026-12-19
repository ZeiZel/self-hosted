package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/dependencies"
	"github.com/spf13/cobra"
	"os"
)

func dependenciesCmd(g *Global) *cobra.Command {
	return &cobra.Command{Use: "dependencies", Short: "Resolve desired release dependencies", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		c, e := catalog.Load(p.Root)
		if e != nil {
			return e
		}
		for _, w := range c.Warnings {
			fmt.Fprintln(os.Stderr, "warning:", w)
		}
		s, _, e := desired(g)
		if e != nil {
			return e
		}
		providers, e := dependencies.Providers(p.Root, g.Environment)
		if e != nil {
			return e
		}
		ordered, e := dependencies.ResolveDetailed(c, s, g.Cluster, providers)
		if e != nil {
			return e
		}
		return printJSON(ordered)
	}}
}
