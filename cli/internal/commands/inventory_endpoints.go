package commands

import (
	"github.com/ZeiZel/self-hosted/cli/internal/db"
	"github.com/spf13/cobra"
)

func inventoryEndpointsCmd() *cobra.Command {
	root := &cobra.Command{Use: "endpoints", Short: "Manage external AI and service endpoints"}
	var kind, address, credentials string
	add := &cobra.Command{Use: "add <name>", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		d, e := openDB()
		if e != nil {
			return e
		}
		defer d.Close()
		return d.AddEndpoint(db.Endpoint{Name: args[0], Kind: kind, URL: address, CredentialsRef: credentials})
	}}
	add.Flags().StringVar(&kind, "kind", "openai-compatible", "Endpoint protocol")
	add.Flags().StringVar(&address, "url", "", "Endpoint URL without credentials")
	add.Flags().StringVar(&credentials, "credentials-ref", "", "Vault reference for endpoint credentials")
	list := &cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(_ *cobra.Command, _ []string) error {
		d, e := openDB()
		if e != nil {
			return e
		}
		defer d.Close()
		items, e := d.ListEndpoints()
		if e != nil {
			return e
		}
		return printJSON(items)
	}}
	remove := &cobra.Command{Use: "remove <name>", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		d, e := openDB()
		if e != nil {
			return e
		}
		defer d.Close()
		return d.DeleteEndpoint(args[0])
	}}
	root.AddCommand(add, list, remove)
	return root
}
