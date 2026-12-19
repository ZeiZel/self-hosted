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
	Endpoint string   `json:"endpoint"`
	Proxy    string   `json:"remnawaveProxy"`
	Model    string   `json:"model"`
	URL      string   `json:"url"`
	Internal bool     `json:"internal"`
	TokenEnv string   `json:"tokenEnv"`
	Classes  []string `json:"classes"`
}
type Grant struct {
	Identity          Identity `json:"identity"`
	Application       string   `json:"application"`
	Project           string   `json:"project"`
	Models            []string `json:"models"`
	DailyRequests     int      `json:"dailyRequests"`
	DailyOutputTokens int      `json:"dailyOutputTokens"`
	RequestsPerMinute int      `json:"requestsPerMinute"`
	Classification    string   `json:"classification"`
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
		if route.Endpoint != "" && route.Endpoint != "chat" && route.Endpoint != "embeddings" {
			return nil, errors.New("unsupported model endpoint")
		}
		transport := &http.Transport{}
		if route.Proxy != "" {
			proxy, e := url.Parse(route.Proxy)
			if e != nil || route.Internal || proxy.Hostname() == "" || proxy.User != nil || proxy.Path != "" || proxy.RawQuery != "" || proxy.Fragment != "" || (proxy.Scheme != "socks5" && proxy.Scheme != "https" && proxy.Scheme != "http") {
				return nil, errors.New("invalid egress proxy")
			}
			transport.Proxy = http.ProxyURL(proxy)
		}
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
	subjectLimits := map[Identity][3]int{}
	for _, g := range c.Grants {
		key := g.Identity.Issuer + "\x00" + g.Identity.Subject + "\x00" + g.Application + "\x00" + g.Project
		if g.Identity.Issuer == "" || g.Identity.Subject == "" || g.Application == "" || g.Project == "" || g.DailyRequests <= 0 || g.DailyOutputTokens <= 0 || g.RequestsPerMinute <= 0 || (g.Classification != "public" && g.Classification != "internal" && g.Classification != "confidential") || len(g.Models) == 0 || identities[key] {
			return nil, fmt.Errorf("invalid or duplicate grant")
		}
		for _, m := range g.Models {
			if !models[m] {
				return nil, fmt.Errorf("grant references unknown model")
			}
		}
		limits := [3]int{g.DailyRequests, g.DailyOutputTokens, g.RequestsPerMinute}
		if previous, exists := subjectLimits[g.Identity]; exists && previous != limits {
			return nil, fmt.Errorf("inconsistent subject budgets")
		}
		subjectLimits[g.Identity] = limits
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
	_, e = db.Exec(`CREATE TABLE IF NOT EXISTS subject_quota (issuer TEXT NOT NULL, subject TEXT NOT NULL, day TEXT NOT NULL, requests INTEGER NOT NULL, output_tokens INTEGER NOT NULL, PRIMARY KEY(issuer,subject,day)); CREATE TABLE IF NOT EXISTS minute_quota (issuer TEXT NOT NULL, subject TEXT NOT NULL, minute TEXT NOT NULL, requests INTEGER NOT NULL, PRIMARY KEY(issuer,subject,minute))`)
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
func (g *Gateway) reserve(ctx context.Context, grant Grant, tokens int) error {
	if tokens <= 0 || tokens > grant.DailyOutputTokens {
		return errors.New("quota exhausted")
	}
	now := time.Now().UTC()
	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO subject_quota(issuer,subject,day,requests,output_tokens) VALUES(?,?,?,1,?) ON CONFLICT(issuer,subject,day) DO UPDATE SET requests=requests+1,output_tokens=output_tokens+excluded.output_tokens WHERE requests<? AND output_tokens<=?-excluded.output_tokens`, grant.Identity.Issuer, grant.Identity.Subject, now.Format("2006-01-02"), tokens, grant.DailyRequests, grant.DailyOutputTokens)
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
	res, err = tx.ExecContext(ctx, `INSERT INTO minute_quota(issuer,subject,minute,requests) VALUES(?,?,?,1) ON CONFLICT(issuer,subject,minute) DO UPDATE SET requests=requests+1 WHERE requests<?`, grant.Identity.Issuer, grant.Identity.Subject, now.Format("2006-01-02T15:04"), grant.RequestsPerMinute)
	if err != nil {
		return err
	}
	n, err = res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("rate exceeded")
	}
	return tx.Commit()
}
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	embeddings := r.URL.Path == "/v1/embeddings"
	models := r.URL.Path == "/v1/models" && r.Method == "GET"
	if !models && (r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" && !embeddings) {
		http.NotFound(w, r)
		return
	}
	id := Identity{Issuer: single(r.Header, "X-Authentik-Issuer"), Subject: single(r.Header, "X-Authentik-Sub")}
	app := single(r.Header, "X-Selfhost-Application")
	project := single(r.Header, "X-Selfhost-Project")
	requestedClass := single(r.Header, "X-Selfhost-Data-Class")
	if id.Issuer == "" || id.Subject == "" || app == "" || project == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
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
	if grant == nil || requestedClass != "" && requestedClass != grant.Classification {
		http.Error(w, "forbidden", 403)
		return
	}
	if models {
		visible := []map[string]string{}
		for _, route := range g.config.Routes {
			if contains(grant.Models, route.Model) && contains(route.Classes, grant.Classification) {
				kind := route.Endpoint
				if kind == "" {
					kind = "chat"
				}
				visible = append(visible, map[string]string{"id": route.Model, "object": "model", "endpoint": kind})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": visible})
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	var request struct {
		Input               json.RawMessage `json:"input"`
		Count               int             `json:"n"`
		Model               string          `json:"model"`
		Stream              bool            `json:"stream"`
		MaxTokens           int             `json:"max_tokens"`
		MaxCompletionTokens int             `json:"max_completion_tokens"`
	}
	if json.Unmarshal(body, &request) != nil || request.Model == "" || request.Stream || request.Count < 0 || request.Count > 1 || request.MaxTokens < 0 || request.MaxCompletionTokens < 0 || (!embeddings && (request.MaxTokens > 0) == (request.MaxCompletionTokens > 0)) || (embeddings && (len(request.Input) == 0 || request.MaxTokens != 0 || request.MaxCompletionTokens != 0)) {
		http.Error(w, "invalid or streaming request", 400)
		return
	}
	if grant == nil || !contains(grant.Models, request.Model) {
		http.Error(w, "forbidden", 403)
		return
	}
	class := grant.Classification
	if requestedClass != "" && requestedClass != class {
		http.Error(w, "classification mismatch", 403)
		return
	}
	tokens := request.MaxTokens
	if request.MaxCompletionTokens > 0 {
		tokens = request.MaxCompletionTokens
	}
	var route *Route
	for i := range g.config.Routes {
		if g.config.Routes[i].Model == request.Model {
			route = &g.config.Routes[i]
			break
		}
	}
	if route == nil || (route.Endpoint == "embeddings") != embeddings || !contains(route.Classes, class) || (!route.Internal && class != "public") {
		http.Error(w, "model unavailable for classification", 403)
		return
	}
	if embeddings {
		tokens = 1
	}
	if tokens > grant.DailyOutputTokens {
		http.Error(w, "budget exceeded", 429)
		return
	}
	if err = g.reserve(r.Context(), *grant, tokens); err != nil {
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
	if err != nil || len(data) > 16<<20 || response.StatusCode/100 != 2 || !json.Valid(data) || route.TokenEnv != "" && bytes.Contains(data, []byte(os.Getenv(route.TokenEnv))) {
		http.Error(w, "endpoint unavailable", 502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(data)
}
