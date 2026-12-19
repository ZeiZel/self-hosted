package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/optimizer"
	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"github.com/spf13/cobra"
	"os"
)

func optimizeCmd(g *Global) *cobra.Command {
	var file, strategy string
	var dryRun bool
	cmd := &cobra.Command{Use: "optimize", Short: "Preview a conservative placement recommendation", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		if !dryRun {
			return fmt.Errorf("only --dry-run recommendations are supported")
		}
		if file == "" {
			return fmt.Errorf("--file with workload manifests is required")
		}
		f, e := os.Open(file)
		if e != nil {
			return e
		}
		defer f.Close()
		work, e := resources.Parse(f, file, nil)
		if e != nil {
			return e
		}
		nodes, e := buildNodes()
		if e != nil {
			return e
		}
		candidates := []optimizer.Node{}
		for _, n := range nodes {
			candidates = append(candidates, optimizer.Node{Name: n.Label, CPU: int64(n.TotalCPU), Memory: n.TotalMemory})
		}
		plan, e := optimizer.Place(strategy, candidates, work)
		if e != nil {
			return e
		}
		return printJSON(plan)
	}}
	cmd.Flags().StringVar(&file, "file", "", "Local rendered workload YAML")
	cmd.Flags().StringVar(&strategy, "strategy", "balanced", "Placement strategy")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without applying changes")
	return cmd
}
