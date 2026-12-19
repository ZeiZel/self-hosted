package commands

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/ZeiZel/self-hosted/cli/internal/gitlabvault"
	"github.com/spf13/cobra"
)

func init() { extraCommands = append(extraCommands, newGitLabVaultRenderCmd) }
func newGitLabVaultRenderCmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "gitlab-vault-render CONFIG", Short: "Render explicitly mapped GitLab 8.8.2 secrets through Vault", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer f.Close()
		var cfg gitlabvault.Config
		decoder := json.NewDecoder(f)
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&cfg); err != nil {
			return fmt.Errorf("invalid Vault mapping configuration")
		}
		return gitlabvault.Render(cmd.InOrStdin(), cmd.OutOrStdout(), cfg)
	}}
}
