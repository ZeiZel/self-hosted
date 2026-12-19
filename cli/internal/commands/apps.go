package commands

import (
	"fmt"
	"os"
	"strings"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/ui"
	"github.com/spf13/cobra"
)

func newAppsCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "apps", Short: "Browse application packages"}
	var asJSON bool
	list := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: "List application packages", Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			paths, err := repoRoot()
			if err != nil {
				return err
			}
			c, err := catalog.Load(paths.Root)
			if err != nil {
				return err
			}
			for _, warning := range c.Warnings {
				fmt.Fprintln(os.Stderr, "warning:", warning)
			}
			if asJSON {
				return printJSON(c.Packages)
			}
			rows := [][]string{}
			for _, p := range c.Packages {
				paths := []string{}
				for _, o := range p.Origins {
					paths = append(paths, o.Path)
				}
				rows = append(rows, []string{p.ID, p.Source.Type, p.Version, p.Level, strings.Join(paths, ", ")})
			}
			ui.Header(fmt.Sprintf("Applications (%d)", len(rows)))
			fmt.Println(ui.Table([]string{"Name", "Source", "Version", "Level", "Origin"}, rows))
			return nil
		},
	}
	list.Flags().BoolVar(&asJSON, "json", false, "Output as JSON")
	var target string
	migrate := &cobra.Command{
		Use: "migrate <id>", Short: "Print a manifest candidate without changing files", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			paths, err := repoRoot()
			if err != nil {
				return err
			}
			data, err := catalog.MigrationCandidate(paths.Root, args[0], target)
			if err != nil {
				return err
			}
			_, err = c.OutOrStdout().Write(data)
			return err
		},
	}
	migrate.Flags().StringVar(&target, "to", "", "Target manifest version")
	_ = migrate.MarkFlagRequired("to")
	cmd.AddCommand(list, migrate, removePackageCmd())
	cmd.AddCommand(chartInspectionCommands()...)
	cmd.AddCommand(scaffoldCmd())
	cmd.AddCommand(packagePipelineCommands()...)
	return cmd
}
