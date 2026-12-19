package commands

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/identityverify"
	"github.com/ZeiZel/self-hosted/cli/internal/mcpbroker"
	"github.com/spf13/cobra"
)

func init() { extraCommands = append(extraCommands, newMCPBrokerCmd) }
func newMCPBrokerCmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "mcp-broker CONFIG", Short: "Serve personal MCP sessions on a private Unix socket", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer f.Close()
		var cfg mcpbroker.Config
		decoder := json.NewDecoder(f)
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
		broker, err := mcpbroker.NewServer(cfg)
		if err != nil {
			return err
		}
		defer broker.Close()
		listener, err := net.Listen("unix", cfg.Socket)
		if err != nil {
			return err
		}
		defer listener.Close()
		if err = os.Chmod(cfg.Socket, 0600); err != nil {
			return err
		}
		server := &http.Server{Handler: verifier.Wrap(broker), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
		return server.Serve(listener)
	}}
}
