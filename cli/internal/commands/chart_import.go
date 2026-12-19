package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/chartimport"
	"github.com/spf13/cobra"
)

func chartInspectionCommands() []*cobra.Command {
	var inspectImage, validateImage, importImage string
	inspect := &cobra.Command{Use: "inspect <chart-directory>", Short: "Inspect a chart and optionally render in isolation", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		var r chartimport.Report
		var e error
		if inspectImage == "" {
			r, e = chartimport.Inspect(args[0])
		} else {
			p, err := repoRoot()
			if err != nil {
				return err
			}
			r, e = chartimport.Render(cmd.Context(), p.Root, args[0], inspectImage)
		}
		if e != nil {
			return e
		}
		return printJSON(r)
	}}
	inspect.Flags().StringVar(&inspectImage, "sandbox-image", "", "Preloaded trusted digest-pinned Helm sandbox image")
	validate := &cobra.Command{Use: "validate <chart-directory>", Short: "Render and assess chart import blockers", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		r, e := chartimport.Render(cmd.Context(), p.Root, args[0], validateImage)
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
	validate.Flags().StringVar(&validateImage, "sandbox-image", "", "Preloaded trusted digest-pinned Helm sandbox image")
	var approved bool
	register := &cobra.Command{Use: "import <chart-directory>", Aliases: []string{"add"}, Short: "Register an isolated and manually reviewed local chart", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		report, e := chartimport.Render(cmd.Context(), p.Root, args[0], importImage)
		if e != nil {
			return e
		}
		if e = printJSON(report); e != nil {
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
		path, e := chartimport.Register(p.Root, args[0], report, approved)
		if e != nil {
			return e
		}
		fmt.Printf("Registered reviewed chart at %s.\n", path)
		return nil
	}}
	register.Flags().BoolVar(&approved, "approve-review", false, "Confirm review of chart risks")
	register.Flags().StringVar(&importImage, "sandbox-image", "", "Preloaded trusted digest-pinned Helm sandbox image")
	return []*cobra.Command{inspect, validate, register}
}
