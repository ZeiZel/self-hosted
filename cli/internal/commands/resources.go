package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/resources"
	"github.com/spf13/cobra"
	"os"
	"text/tabwriter"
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
			if service != "" && x.Name != service && x.Release != service {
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
		for i := range filtered {
			filtered[i].Recommended = resources.Recommendation(filtered[i].Metrics)
		}
		totals := resources.ByService(filtered)
		if asJSON {
			return printJSON(totals)
		}
		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
		fmt.Fprintln(w, "SERVICE\tREQUESTS\tLIMITS\tROLLOUT PEAK\tACTUAL\tP95\tRECOMMENDED")
		for _, row := range totals {
			fmt.Fprintf(w, "%s/%s\t%s\t%s\t%s\n", row.Namespace, row.Release, resources.Display(row.Requests), resources.Display(row.Limits), resources.Display(row.Peak))
			for _, r := range row.Workloads {
				var actual, p95 resources.Amount
				if r.Metrics != nil {
					actual = r.Metrics.Actual
					p95 = r.Metrics.P95
				}
				fmt.Fprintf(w, "  %s/%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.Kind, r.Name, resources.Display(r.Requests), resources.Display(r.Limits), resources.Display(r.PeakRequests), resources.Display(actual), resources.Display(p95), resources.Display(r.Recommended))
			}
		}
		return w.Flush()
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
