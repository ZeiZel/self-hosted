package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/access"
	"github.com/spf13/cobra"
)

type accessInput struct {
	Principal    access.Principal    `json:"principal"`
	Resource     string              `json:"resource"`
	Action       string              `json:"action"`
	Memberships  []access.Membership `json:"memberships"`
	Grants       []access.Grant      `json:"grants"`
	Capabilities []access.Capability `json:"capabilities"`
	Observed     access.Observation  `json:"observed"`
}

func init() { extraCommands = append(extraCommands, newAccessCmd) }

func newAccessCmd(_ *Global) *cobra.Command {
	return &cobra.Command{
		Use: "access-explain FILE", Short: "Explain effective access from a directory snapshot", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer f.Close()
			var input accessInput
			decoder := json.NewDecoder(f)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&input); err != nil {
				return fmt.Errorf("read access snapshot: %w", err)
			}
			if input.Principal.ID == "" || (input.Principal.Kind != access.Human && input.Principal.Kind != access.Service) || input.Resource == "" || input.Action == "" {
				return fmt.Errorf("principal ID, kind, resource and action are required")
			}
			if input.Observed == "" {
				input.Observed = access.Unknown
			}
			if input.Observed != access.Unknown && input.Observed != access.ObservedAllowed && input.Observed != access.ObservedDenied {
				return fmt.Errorf("invalid observation")
			}
			result := access.Evaluate(input.Principal, input.Resource, input.Action, input.Memberships, input.Grants, input.Capabilities, input.Observed, time.Now().UTC())
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			return enc.Encode(result)
		},
	}
}
