package commands

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type socketProxyConfig struct {
	Socket      string `json:"socket"`
	Listen      string `json:"listen"`
	Certificate string `json:"certificate"`
	PrivateKey  string `json:"privateKey"`
	ClientCA    string `json:"clientCA"`
	ClientURI   string `json:"clientURI"`
	PathPrefix  string `json:"pathPrefix"`
}

func init() { extraCommands = append(extraCommands, newSocketProxyCmd) }

// socket-proxy trusts identity headers only from the explicitly authorized TLS client.
func newSocketProxyCmd(_ *Global) *cobra.Command {
	return &cobra.Command{Use: "socket-proxy CONFIG", Short: "Bridge an authenticated TLS client to a private socket", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, args []string) error {
		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer f.Close()
		var cfg socketProxyConfig
		dec := json.NewDecoder(f)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return err
		}
		if !filepath.IsAbs(cfg.Socket) || !filepath.IsAbs(cfg.Certificate) || !filepath.IsAbs(cfg.PrivateKey) || !filepath.IsAbs(cfg.ClientCA) || cfg.Listen == "" || cfg.ClientURI == "" || !strings.HasPrefix(cfg.PathPrefix, "/") {
			return errors.New("absolute socket and TLS paths, listen address, client URI and path prefix are required")
		}
		uri, err := url.Parse(cfg.ClientURI)
		if err != nil || uri.Scheme == "" || uri.Host == "" {
			return errors.New("invalid client URI")
		}
		ca, err := os.ReadFile(cfg.ClientCA)
		if err != nil {
			return err
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(ca) {
			return errors.New("invalid client CA")
		}
		cert, err := tls.LoadX509KeyPair(cfg.Certificate, cfg.PrivateKey)
		if err != nil {
			return err
		}
		transport := &http.Transport{DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext}
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", cfg.Socket)
		}
		proxy := &httputil.ReverseProxy{Transport: transport, Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&url.URL{Scheme: "http", Host: "unix"})
			// Do not let the reverse proxy derive authority from forwarded headers.
			r.Out.Host = "localhost"
		}, ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "backend unavailable", http.StatusBadGateway)
		}}
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != cfg.PathPrefix && !strings.HasPrefix(r.URL.Path, strings.TrimSuffix(cfg.PathPrefix, "/")+"/") {
				http.NotFound(w, r)
				return
			}
			proxy.ServeHTTP(w, r)
		})
		server := &http.Server{Addr: cfg.Listen, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 3 * time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10,
			TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool, VerifyConnection: func(cs tls.ConnectionState) error {
				if len(cs.VerifiedChains) == 0 || len(cs.PeerCertificates) == 0 {
					return errors.New("client certificate required")
				}
				for _, u := range cs.PeerCertificates[0].URIs {
					if u.String() == cfg.ClientURI {
						return nil
					}
				}
				return fmt.Errorf("client identity is not authorized")
			}}}
		return server.ListenAndServeTLS("", "")
	}}
}
