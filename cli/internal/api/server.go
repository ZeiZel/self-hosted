package api

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/ZeiZel/self-hosted/cli/internal/identityverify"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

type SessionGrant struct {
	DirectoryID string   `json:"directoryId"`
	Issuer      string   `json:"issuer"`
	Subject     string   `json:"subject"`
	Environment string   `json:"environment"`
	Namespace   string   `json:"namespace"`
	Features    []string `json:"features"`
	Permissions []string `json:"permissions"`
}
type ServerConfig struct {
	Owners           []Notification
	PanelLinks       []PanelLink
	Revokers         []Revoker              `json:"revokers"`
	OAuth            *identityverify.Config `json:"oauth"`
	TrustedAuthProxy bool                   `json:"trustedAuthProxy"`
	Observations     string                 `json:"observations"`
	InstancePolicies []InstancePolicy       `json:"instancePolicies"`
	Directories      []DirectoryPolicy      `json:"directories"`
	Cost             CostConfig             `json:"cost"`
	KubeContext      string                 `json:"kubeContext"`
	Kubeconfig       string                 `json:"kubeconfig"`
	Repository       string                 `json:"repository"`
	Database         string                 `json:"database"`
	Cluster          string                 `json:"cluster"`
	Enabled          bool                   `json:"enabled"`
	Socket           string                 `json:"socket"`
	Grants           []SessionGrant         `json:"grants"`
}

// Serve starts the private local endpoint. The socket directory must be private;
// the authenticating proxy must strip and replace both identity headers.
func Serve(config ServerConfig) error {
	if !config.Enabled {
		return fmt.Errorf("API is disabled")
	}
	if !filepath.IsAbs(config.Socket) || len(config.Grants) == 0 {
		return fmt.Errorf("absolute socket path and explicit grants are required")
	}
	dir, err := os.Stat(filepath.Dir(config.Socket))
	if err != nil {
		return err
	}
	if !dir.IsDir() || dir.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("socket directory must be private")
	}
	providers := map[string]bool{}
	for _, provider := range config.Revokers {
		if !regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$").MatchString(provider.Name) || providers[provider.Name] {
			return fmt.Errorf("invalid or duplicate connector name")
		}
		providers[provider.Name] = true
	}
	for i, grant := range config.Grants {
		if grant.Issuer == "" || grant.Subject == "" || grant.Environment == "" || grant.Namespace == "" {
			return fmt.Errorf("incomplete session grant")
		}
		for _, previous := range config.Grants[:i] {
			if previous.Issuer == grant.Issuer && previous.Subject == grant.Subject {
				return fmt.Errorf("duplicate session grant")
			}
		}
	}
	listener, err := net.Listen("unix", config.Socket)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := os.Chmod(config.Socket, 0600); err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/session", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		issuers, subjects := r.Header.Values("X-Authentik-Issuer"), r.Header.Values("X-Authentik-Sub")
		if len(issuers) != 1 || len(subjects) != 1 || issuers[0] == "" || subjects[0] == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		for _, grant := range config.Grants {
			if grant.Issuer == issuers[0] && grant.Subject == subjects[0] {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(struct {
					Environment string   `json:"environment"`
					Namespace   string   `json:"namespace"`
					Features    []string `json:"features"`
					Permissions []string `json:"permissions"`
				}{grant.Environment, grant.Namespace, grant.Features, grant.Permissions})
				return
			}
		}
		http.Error(w, "forbidden", http.StatusForbidden)
	})
	a, err := config.openControl()
	if err != nil {
		return err
	}
	defer a.Close()
	if err = a.mount(mux); err != nil {
		return err
	}
	handler := a.guard(mux)
	if config.OAuth != nil {
		verifier, e := identityverify.New(*config.OAuth)
		if e != nil {
			return e
		}
		handler = verifier.Wrap(handler)
	} else if !config.TrustedAuthProxy {
		return fmt.Errorf("configure OAuth or explicitly trust a private authenticating proxy")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err = a.scheduleDirectory(ctx); err != nil {
		return err
	}
	go a.retry(ctx)
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	return server.Serve(listener)
}
