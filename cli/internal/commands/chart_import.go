package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/chartimport"
	"github.com/ZeiZel/self-hosted/cli/internal/sources"
	"github.com/spf13/cobra"
	"path/filepath"
	"strings"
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
	var sourceID string
	register := &cobra.Command{Use: "import <chart-directory>", Aliases: []string{"add"}, Short: "Register an isolated and manually reviewed local chart", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		chartPath := args[0]
		var selectedSource *sources.Source
		var sourceIndex sources.Index
		if sourceID != "" {
			registry, err := sources.Load(p.Root)
			if err != nil {
				return err
			}
			for _, source := range registry.Sources {
				if source.ID == sourceID {
					copy := source
					selectedSource = &copy
					break
				}
			}
			if selectedSource == nil {
				return fmt.Errorf("unknown source %q", sourceID)
			}
			sourceIndex, err = sources.VerifyIndex(p.Root, *selectedSource)
			if err != nil {
				return err
			}
			if sourceIndex.SourceType != "oci" || sourceIndex.SignedIndex == "" || sourceIndex.TrustKeyDigest == "" {
				return fmt.Errorf("source must be fetched from a verified signed OCI index")
			}
			if len(sourceIndex.Charts) != 1 || sourceIndex.Charts[0].Name != args[0] {
				return fmt.Errorf("chart is not present in the signed source")
			}
			rel := filepath.Clean(filepath.FromSlash(sourceIndex.Charts[0].Path))
			if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return fmt.Errorf("invalid cached chart path")
			}
			chartPath = filepath.Join(p.Root, "kubernetes", filepath.FromSlash(sourceIndex.Cache), rel)
		}
		report, e := chartimport.Render(cmd.Context(), p.Root, chartPath, importImage)
		if e != nil {
			return e
		}
		if e = printJSON(report); e != nil {
			return e
		}
		if selectedSource != nil {
			if report.Name != sourceIndex.Charts[0].Name || report.Version != sourceIndex.Charts[0].Version {
				return fmt.Errorf("reviewed chart does not match the signed source index")
			}
			again, err := sources.VerifyIndex(p.Root, *selectedSource)
			if err != nil {
				return err
			}
			if again.Digest != sourceIndex.Digest || again.Reference != sourceIndex.Reference || again.SignedIndex != sourceIndex.SignedIndex || again.TrustKeyDigest != sourceIndex.TrustKeyDigest {
				return fmt.Errorf("source changed during review")
			}
		}
		var origin any
		if selectedSource != nil {
			origin = map[string]string{"source": selectedSource.ID, "sourceDigest": sourceIndex.Digest, "chartDigest": sourceIndex.Reference, "indexDigest": sourceIndex.SignedIndex, "trustKeyDigest": sourceIndex.TrustKeyDigest}
		}
		path, e := chartimport.RegisterVersion(p.Root, chartPath, report, approved, origin)
		if e != nil {
			return e
		}
		fmt.Printf("Registered reviewed chart at %s.\n", path)
		return nil
	}}
	register.Flags().BoolVar(&approved, "approve-review", false, "Confirm review of chart risks")
	register.Flags().StringVar(&sourceID, "source", "", "Import chart name from a verified signed OCI source")
	register.Flags().StringVar(&importImage, "sandbox-image", "", "Preloaded trusted digest-pinned Helm sandbox image")
	return []*cobra.Command{inspect, validate, register}
}
