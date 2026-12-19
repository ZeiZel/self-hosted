package commands

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/ZeiZel/self-hosted/cli/internal/api"
	"github.com/spf13/cobra"
)

func init() { extraCommands = append(extraCommands, newAPICmd, newAPIWorkerCmd, newAPIConsumerCmd) }
func newAPICmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "api-serve CONFIG", Short: "Serve the local Selfhost API", Args: cobra.ExactArgs(1), RunE: runAPI}
}
func newAPIWorkerCmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "api-approve CONFIG OPERATION REVIEWED-DIGEST", Short: "Queue one explicitly reviewed operation for the local worker", Args: cobra.ExactArgs(3), RunE: runAPI}
}
func runAPI(cmd *cobra.Command, args []string) error {
	file, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer file.Close()
	var config api.ServerConfig
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return fmt.Errorf("read API configuration: %w", err)
	}
	if len(args) == 3 {
		return config.QueueApproval(cmd.Context(), args[1], args[2])
	}
	return api.Serve(config)
}

func newAPIConsumerCmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "api-worker CONFIG", Short: "Execute explicitly approved operations", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer f.Close()
		var config api.ServerConfig
		dec := json.NewDecoder(f)
		dec.DisallowUnknownFields()
		if err = dec.Decode(&config); err != nil {
			return err
		}
		return config.RunWorker(cmd.Context())
	}}
}
