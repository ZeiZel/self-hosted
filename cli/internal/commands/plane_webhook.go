package commands

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/integrations/plane"
	"github.com/spf13/cobra"
)

type planeServerConfig struct {
	Socket string       `json:"socket"`
	Plane  plane.Config `json:"plane"`
}

func init() { extraCommands = append(extraCommands, newPlaneWebhookCmd) }
func newPlaneWebhookCmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "plane-webhook CONFIG", Short: "Serve GitLab-to-Plane webhook on a private Unix socket", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer f.Close()
		var cfg planeServerConfig
		dec := json.NewDecoder(f)
		dec.DisallowUnknownFields()
		if err = dec.Decode(&cfg); err != nil {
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
		handler, err := plane.Open(cfg.Plane, os.Getenv("GITLAB_WEBHOOK_TOKEN"), os.Getenv("PLANE_API_KEY"))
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
		server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
		return server.Serve(listener)
	}}
}
