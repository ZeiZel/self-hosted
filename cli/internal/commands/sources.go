package commands

import (
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/sources"
	"github.com/spf13/cobra"
)

func reposCmd(g *Global) *cobra.Command {
	root := &cobra.Command{Use: "repos", Short: "Manage catalog sources"}
	list := &cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		r, e := sources.Load(p.Root)
		if e != nil {
			return e
		}
		return printJSON(r.Sources)
	}}
	var kind, typ, credentials string
	add := &cobra.Command{Use: "add <id> <location>", Args: cobra.ExactArgs(2), RunE: func(_ *cobra.Command, args []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		r, e := sources.Load(p.Root)
		if e != nil {
			return e
		}
		s := sources.Source{ID: args[0], Kind: kind, Type: typ, Location: args[1], CredentialsRef: credentials}
		if e = sources.Validate(s); e != nil {
			return e
		}
		for _, x := range r.Sources {
			if x.ID == s.ID {
				return fmt.Errorf("source %q already exists", s.ID)
			}
		}
		r.Sources = append(r.Sources, s)
		return sources.Save(p.Root, r)
	}}
	add.Flags().StringVar(&kind, "kind", "external", "Source classification")
	add.Flags().StringVar(&typ, "type", "local", "Source type")
	add.Flags().StringVar(&credentials, "credentials-ref", "", "Vault reference for source credentials")
	validate := &cobra.Command{Use: "validate <id>", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		r, e := sources.Load(p.Root)
		if e != nil {
			return e
		}
		for _, s := range r.Sources {
			if s.ID == args[0] {
				if s.Type == "local" {
					if e = sources.ValidateLocal(p.Root, s); e != nil {
						return e
					}
				}
				if _, e = sources.VerifyIndex(p.Root, s); e != nil {
					return e
				}
				fmt.Println("Source configuration and cached content are valid.")
				return nil
			}
		}
		return fmt.Errorf("unknown source %q", args[0])
	}}
	var approve bool
	var reference, artifact, fetchImage, subdir, trustKey string
	update := &cobra.Command{Use: "update <id>", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		p, e := repoRoot()
		if e != nil {
			return e
		}
		r, e := sources.Load(p.Root)
		if e != nil {
			return e
		}
		for _, s := range r.Sources {
			if s.ID == args[0] {
				var idx sources.Index
				if s.Type == "local" {
					idx, e = sources.UpdateLocal(p.Root, s, approve)
				} else if trustKey != "" {
					idx, e = sources.FetchSignedIndex(cmd.Context(), p.Root, s, reference, fetchImage, trustKey, approve)
				} else {
					idx, e = sources.Fetch(cmd.Context(), p.Root, s, reference, artifact, fetchImage, subdir, approve)
				}
				if e != nil {
					return e
				}
				return printJSON(idx)
			}
		}
		return fmt.Errorf("unknown source %q", args[0])
	}}
	update.Flags().StringVar(&subdir, "subdir", "", "Git subdirectory within the pinned commit")
	update.Flags().StringVar(&reference, "ref", "", "Pinned Git commit, chart version, or OCI digest")
	update.Flags().StringVar(&artifact, "artifact", "", "Chart name for Helm repositories")
	update.Flags().StringVar(&fetchImage, "fetch-image", "", "Preloaded digest-pinned isolated fetch image")
	update.Flags().StringVar(&trustKey, "trust-key", "", "Trusted cosign public key for a signed OCI index digest")
	update.Flags().BoolVar(&approve, "approve-change", false, "Approve changed source contents")
	root.AddCommand(list, add, validate, update)
	return root
}
