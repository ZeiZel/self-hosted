package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"github.com/spf13/cobra"
	"os"
)

func resourcesCmd(g *Global) *cobra.Command {
	var file, service, namespace string
	var asJSON bool
	var prometheus, tokenPath, node string
	var hours int
	var nodes int64
	cmd := &cobra.Command{Use: "resources", Short: "Account for supplied desired workload manifests", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if file == "" {
			return fmt.Errorf("--file with workload manifests is required")
		}
		f, e := os.Open(file)
		if e != nil {
			return e
		}
		defer f.Close()
		var count *int64
		if cmdFlag := nodes; cmdFlag >= 0 {
			count = &cmdFlag
		}
		r, e := resources.Parse(f, file, count)
		if e != nil {
			return e
		}
		filtered := []resources.Report{}
		for _, x := range r {
			if service != "" && x.Name != service {
				continue
			}
			if namespace != "" && x.Namespace != namespace {
				continue
			}
			filtered = append(filtered, x)
		}
		if node != "" && prometheus == "" {
			return fmt.Errorf("--node requires --prometheus for placement data")
		}
		if prometheus != "" {
			if e := resources.Observe(cmd.Context(), filtered, prometheus, tokenPath, node, hours); e != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), e)
			}
		}
		_ = asJSON // JSON is currently the sole output format.
		return printJSON(filtered)
	}}
	cmd.Flags().StringVar(&prometheus, "prometheus", "", "Trusted HTTPS Prometheus base URL")
	cmd.Flags().StringVar(&tokenPath, "prometheus-token-file", "", "Read-only bearer credential file")
	cmd.Flags().StringVar(&node, "node", "", "Restrict observed usage to a node")
	cmd.Flags().IntVar(&hours, "window-hours", 24, "P95 and OOM lookback in hours")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output as JSON")
	cmd.Flags().StringVar(&file, "file", "", "Local rendered workload YAML")
	cmd.Flags().StringVar(&service, "service", "", "Filter workload name")
	cmd.Flags().StringVar(&namespace, "namespace", "", "Filter namespace")
	cmd.Flags().Int64Var(&nodes, "eligible-nodes", -1, "Eligible DaemonSet node count")
	return cmd
}
