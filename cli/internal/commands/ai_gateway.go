package commands

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/aigateway"
	"github.com/ZeiZel/self-hosted/cli/internal/identityverify"
	"github.com/spf13/cobra"
)

func init() { extraCommands = append(extraCommands, newAIGatewayCmd) }
func newAIGatewayCmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "ai-gateway CONFIG", Short: "Serve the approved model gateway on a private Unix socket", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		file, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer file.Close()
		var cfg aigateway.Config
		decoder := json.NewDecoder(file)
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&cfg); err != nil {
			return err
		}
		if !filepath.IsAbs(cfg.Socket) {
			return fmt.Errorf("absolute socket path required")
		}
		dir, err := os.Stat(filepath.Dir(cfg.Socket))
		if err != nil {
			return err
		}
		if !dir.IsDir() || dir.Mode().Perm()&0077 != 0 {
			return fmt.Errorf("socket directory must be private")
		}
		verifier, err := identityverify.New(cfg.Authentication)
		if err != nil {
			return err
		}
		gateway, err := aigateway.Open(cfg)
		if err != nil {
			return err
		}
		defer gateway.Close()
		listener, err := net.Listen("unix", cfg.Socket)
		if err != nil {
			return err
		}
		defer listener.Close()
		if err = os.Chmod(cfg.Socket, 0600); err != nil {
			return err
		}
		server := &http.Server{Handler: verifier.Wrap(gateway), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 3 * time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
		return server.Serve(listener)
	}}
}
