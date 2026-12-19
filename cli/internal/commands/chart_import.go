package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/chartimport"
	"github.com/spf13/cobra"
)

func chartInspectionCommands() []*cobra.Command {
	inspect := &cobra.Command{Use: "inspect <chart-directory>", Short: "Inspect a chart without executing it", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		r, e := chartimport.Inspect(args[0])
		if e != nil {
			return e
		}
		return printJSON(r)
	}}
	validate := &cobra.Command{Use: "validate <chart-directory>", Short: "Assess chart import blockers", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		r, e := chartimport.Inspect(args[0])
		if e != nil {
			return e
		}
		if e = printJSON(r); e != nil {
			return e
		}
		if len(r.Blockers) > 0 {
			return fmt.Errorf("chart has %d unresolved blocker(s)", len(r.Blockers))
		}
		return nil
	}}
	var approved bool
	register := &cobra.Command{Use: "import <chart-directory>", Aliases: []string{"add"}, Short: "Register a manually reviewed local chart", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		report, e := chartimport.Inspect(args[0])
		if e != nil {
			return e
		}
		known, e := catalog.Load(p.Root)
		if e != nil {
			return e
		}
		for _, pkg := range known.Packages {
			if pkg.ID == report.Name {
				return fmt.Errorf("package %q already exists", report.Name)
			}
		}
		path, e := chartimport.Register(p.Root, args[0], approved)
		if e != nil {
			return e
		}
		fmt.Printf("Registered chart at %s; deployment requires separate policy review.\n", path)
		return nil
	}}
	register.Flags().BoolVar(&approved, "approve-review", false, "Confirm manual review of the chart")
	return []*cobra.Command{inspect, validate, register}
}
