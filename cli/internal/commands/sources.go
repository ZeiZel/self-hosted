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
				if e = sources.ValidateLocal(p.Root, s); e != nil {
					return e
				}
				fmt.Println("Source configuration is valid.")
				return nil
			}
		}
		return fmt.Errorf("unknown source %q", args[0])
	}}
	var approve bool
	update := &cobra.Command{Use: "update <id>", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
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
				idx, e := sources.UpdateLocal(p.Root, s, approve)
				if e != nil {
					return e
				}
				return printJSON(idx)
			}
		}
		return fmt.Errorf("unknown source %q", args[0])
	}}
	update.Flags().BoolVar(&approve, "approve-change", false, "Approve changed source contents")
	root.AddCommand(list, add, validate, update)
	return root
}
