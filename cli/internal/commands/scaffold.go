package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/scaffold"
	"github.com/spf13/cobra"
)

func scaffoldCmd() *cobra.Command {
	var o scaffold.Options
	cmd := &cobra.Command{Use: "create <id>", Aliases: []string{"init"}, Short: "Create a local chart-base package", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		c, e := catalog.Load(p.Root)
		if e != nil {
			return e
		}
		for _, pkg := range c.Packages {
			if pkg.ID == args[0] {
				return fmt.Errorf("package %q already exists", args[0])
			}
		}
		o.ID = args[0]
		path, e := scaffold.Create(p.Root, o)
		if e != nil {
			return e
		}
		fmt.Println(path)
		return nil
	}}
	cmd.Flags().StringVar(&o.Image, "image", "", "Digest-pinned container image")
	cmd.Flags().IntVar(&o.Port, "port", 0, "HTTP container port")
	cmd.Flags().StringVar(&o.HealthPath, "health-path", "", "Existing HTTP health endpoint")
	cmd.Flags().StringVar(&o.CPURequest, "cpu-request", "", "CPU request")
	cmd.Flags().StringVar(&o.CPULimit, "cpu-limit", "", "CPU limit")
	cmd.Flags().StringVar(&o.MemoryRequest, "memory-request", "", "Memory request")
	cmd.Flags().StringVar(&o.MemoryLimit, "memory-limit", "", "Memory limit")
	return cmd
}
