// Package aigateway routes requests to explicitly approved model endpoints.
package aigateway

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/identityverify"
	_ "modernc.org/sqlite"
)

type Identity struct {
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
}
type Route struct {
	Model    string   `json:"model"`
	URL      string   `json:"url"`
	Internal bool     `json:"internal"`
	TokenEnv string   `json:"tokenEnv"`
	Classes  []string `json:"classes"`
}
type Grant struct {
	Identity      Identity `json:"identity"`
	Application   string   `json:"application"`
	Project       string   `json:"project"`
	Models        []string `json:"models"`
	DailyRequests int      `json:"dailyRequests"`
}
type Config struct {
	Authentication identityverify.Config `json:"authentication"`
	Socket         string                `json:"socket"`
	Database       string                `json:"database"`
	Routes         []Route               `json:"routes"`
	Grants         []Grant               `json:"grants"`
	InternalCIDRs  []string              `json:"internalCIDRs"`
}
type Gateway struct {
	config  Config
	db      *sql.DB
	clients map[string]*http.Client
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}
func Open(c Config) (*Gateway, error) {
	if c.Database == "" || len(c.Routes) == 0 || len(c.Grants) == 0 {
		return nil, errors.New("database, routes and grants are required")
	}
	cidrs := []netip.Prefix{}
	for _, raw := range c.InternalCIDRs {
		p, err := netip.ParsePrefix(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid internal CIDR")
		}
		cidrs = append(cidrs, p.Masked())
	}
	clients := map[string]*http.Client{}
	models := map[string]bool{}
	for _, route := range c.Routes {
		u, e := url.Parse(route.URL)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || route.Model == "" || models[route.Model] || len(route.Classes) == 0 {
			return nil, fmt.Errorf("invalid or duplicate model route")
		}
		for _, class := range route.Classes {
			if class != "public" && class != "internal" && class != "confidential" {
				return nil, fmt.Errorf("invalid data classification")
			}
			if !route.Internal && class != "public" {
				return nil, fmt.Errorf("external routes may only accept public data")
			}
		}
		if route.TokenEnv != "" && os.Getenv(route.TokenEnv) == "" {
			return nil, fmt.Errorf("route credential is unavailable")
		}
		if route.Internal && len(cidrs) == 0 {
			return nil, fmt.Errorf("internal routes require approved CIDRs")
		}
		transport := &http.Transport{}
		if route.Internal {
			transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(address)
				if err != nil {
					return nil, err
				}
				ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
				if err != nil {
					return nil, err
				}
				for _, ip := range ips {
					for _, prefix := range cidrs {
						if prefix.Contains(ip.Unmap()) {
							return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
						}
					}
				}
				return nil, fmt.Errorf("endpoint resolved outside approved internal networks")
			}
		}
		clients[route.Model] = &http.Client{Timeout: 2 * time.Minute, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		models[route.Model] = true
	}
	identities := map[string]bool{}
	for _, g := range c.Grants {
		key := g.Identity.Issuer + "\x00" + g.Identity.Subject + "\x00" + g.Application + "\x00" + g.Project
		if g.Identity.Issuer == "" || g.Identity.Subject == "" || g.Application == "" || g.Project == "" || g.DailyRequests <= 0 || len(g.Models) == 0 || identities[key] {
			return nil, fmt.Errorf("invalid or duplicate grant")
		}
		for _, m := range g.Models {
			if !models[m] {
				return nil, fmt.Errorf("grant references unknown model")
			}
		}
		identities[key] = true
	}
	f, e := os.OpenFile(c.Database, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = f.Chmod(0600); e != nil {
		f.Close()
		return nil, e
	}
	if e = f.Close(); e != nil {
		return nil, e
	}
	db, e := sql.Open("sqlite", c.Database)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`CREATE TABLE IF NOT EXISTS quota (issuer TEXT NOT NULL, subject TEXT NOT NULL, application TEXT NOT NULL, project TEXT NOT NULL, day TEXT NOT NULL, requests INTEGER NOT NULL, PRIMARY KEY(issuer,subject,application,project,day))`)
	if e != nil {
		db.Close()
		return nil, e
	}
	return &Gateway{config: c, db: db, clients: clients}, nil
}
func (g *Gateway) Close() error { return g.db.Close() }
func single(h http.Header, name string) string {
	values := h.Values(name)
	if len(values) != 1 {
		return ""
	}
	return strings.TrimSpace(values[0])
}
func (g *Gateway) reserve(ctx context.Context, grant Grant) error {
	day := time.Now().UTC().Format("2006-01-02")
	res, err := g.db.ExecContext(ctx, `INSERT INTO quota(issuer,subject,application,project,day,requests) VALUES(?,?,?,?,?,1) ON CONFLICT(issuer,subject,application,project,day) DO UPDATE SET requests=requests+1 WHERE requests<?`, grant.Identity.Issuer, grant.Identity.Subject, grant.Application, grant.Project, day, grant.DailyRequests)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("quota exhausted")
	}
	return nil
}
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
		http.NotFound(w, r)
		return
	}
	id := Identity{Issuer: single(r.Header, "X-Authentik-Issuer"), Subject: single(r.Header, "X-Authentik-Sub")}
	app := single(r.Header, "X-Selfhost-Application")
	project := single(r.Header, "X-Selfhost-Project")
	class := single(r.Header, "X-Selfhost-Data-Class")
	if id.Issuer == "" || id.Subject == "" || app == "" || project == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if class != "public" && class != "internal" && class != "confidential" {
		http.Error(w, "data classification required", http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	var request struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
	}
	if json.Unmarshal(body, &request) != nil || request.Model == "" || request.Stream {
		http.Error(w, "invalid or streaming request", 400)
		return
	}
	var grant *Grant
	for i := range g.config.Grants {
		item := &g.config.Grants[i]
		if item.Identity == id && item.Application == app && item.Project == project {
			grant = item
			break
		}
	}
	if grant == nil || !contains(grant.Models, request.Model) {
		http.Error(w, "forbidden", 403)
		return
	}
	var route *Route
	for i := range g.config.Routes {
		if g.config.Routes[i].Model == request.Model {
			route = &g.config.Routes[i]
			break
		}
	}
	if route == nil || !contains(route.Classes, class) || (!route.Internal && class != "public") {
		http.Error(w, "model unavailable for classification", 403)
		return
	}
	if err = g.reserve(r.Context(), *grant); err != nil {
		http.Error(w, "quota exhausted or unavailable", 429)
		return
	}
	upstream, err := http.NewRequestWithContext(r.Context(), http.MethodPost, route.URL, bytes.NewReader(body))
	if err != nil {
		http.Error(w, "endpoint unavailable", 502)
		return
	}
	upstream.Header.Set("Content-Type", "application/json")
	upstream.Header.Set("Accept", "application/json")
	if route.TokenEnv != "" {
		token := os.Getenv(route.TokenEnv)
		if token == "" {
			http.Error(w, "endpoint unavailable", 503)
			return
		}
		upstream.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := g.clients[route.Model].Do(upstream)
	if err != nil {
		http.Error(w, "endpoint unavailable", 502)
		return
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, (16<<20)+1))
	if err != nil || len(data) > 16<<20 {
		http.Error(w, "endpoint unavailable", 502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(data)
}
