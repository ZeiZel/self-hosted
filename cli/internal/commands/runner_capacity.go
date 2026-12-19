package commands

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/ZeiZel/self-hosted/cli/internal/runner"
	"github.com/spf13/cobra"
)

func init() { extraCommands = append(extraCommands, newRunnerCapacityCmd) }

func newRunnerCapacityCmd(_ *Global) *cobra.Command {
	return &cobra.Command{
		Use: "runner-capacity FILE", Short: "Calculate peak capacity for a runner pool", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer f.Close()
			var pool runner.Pool
			decoder := json.NewDecoder(f)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&pool); err != nil {
				return fmt.Errorf("read runner pool: %w", err)
			}
			capacity, err := pool.Peak()
			if err != nil {
				return err
			}
			encoder := json.NewEncoder(cmd.OutOrStdout())
			encoder.SetIndent("", "  ")
			return encoder.Encode(capacity)
		},
	}
}
