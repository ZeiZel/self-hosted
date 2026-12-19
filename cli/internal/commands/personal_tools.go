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
	"github.com/ZeiZel/self-hosted/cli/internal/integrations/personal"
	"github.com/spf13/cobra"
)

func init() {
	extraCommands = append(extraCommands, newPersonalToolsCmd, func(_ *Global) *cobra.Command {
		return &cobra.Command{Use: "plane-stdio", Hidden: true, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
			return personal.RunPlane(cmd.InOrStdin(), cmd.OutOrStdout())
		}}
	})
}
func newPersonalToolsCmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "personal-tools CONFIG", Short: "Serve scoped personal service tools on a private Unix socket", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer f.Close()
		var cfg personal.Config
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
		handler, err := personal.Open(cfg)
		if err != nil {
			return err
		}
		defer handler.Close()
		listener, err := net.Listen("unix", cfg.Socket)
		if err != nil {
			return err
		}
		defer listener.Close()
		if err = os.Chmod(cfg.Socket, 0600); err != nil {
			return err
		}
		server := &http.Server{Handler: verifier.Wrap(handler), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
		return server.Serve(listener)
	}}
}
