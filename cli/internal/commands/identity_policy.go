package commands

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/ZeiZel/self-hosted/cli/internal/identity"
	"github.com/spf13/cobra"
)

type identityPolicyInput struct {
	Integrations []identity.Integration `json:"integrations"`
	Exceptions   []identity.Exception   `json:"exceptions"`
}
type identityPolicyResult struct {
	Integration identity.Integration `json:"integration"`
	Allowed     bool                 `json:"allowed"`
	Reason      string               `json:"reason,omitempty"`
}

func init() { extraCommands = append(extraCommands, newIdentityPolicyCmd) }
func newIdentityPolicyCmd(_ *Global) *cobra.Command {
	return &cobra.Command{
		Use: "identity-policy FILE", Short: "Review application sign-in policy", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer f.Close()
			var input identityPolicyInput
			decoder := json.NewDecoder(f)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&input); err != nil {
				return fmt.Errorf("read identity policy: %w", err)
			}
			results := make([]identityPolicyResult, 0, len(input.Integrations))
			for _, integration := range input.Integrations {
				result := identityPolicyResult{Integration: integration, Allowed: true}
				if err := identity.CheckMaximumSecurity(integration, input.Exceptions); err != nil {
					result.Allowed = false
					result.Reason = err.Error()
				}
				results = append(results, result)
			}
			encoder := json.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent("", "  ")
			return encoder.Encode(results)
		},
	}
}
