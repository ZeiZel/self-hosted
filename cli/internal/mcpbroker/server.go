package mcpbroker

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/delegation"
	"github.com/ZeiZel/self-hosted/cli/internal/identityverify"
	"github.com/ZeiZel/self-hosted/cli/internal/oauthdelegate"
)

type Tool struct {
	Name     string `json:"name"`
	Scope    string `json:"scope"`
	ReadOnly bool   `json:"readOnly"`
}
type Connection struct {
	Identity         Identity `json:"identity"`
	Audience         string   `json:"audience"`
	URL              string   `json:"url"`
	CredentialTarget string   `json:"credentialTarget"`
	ProviderSubject  string   `json:"providerSubject"`
	ProviderAudience string   `json:"providerAudience"`
	Tools            []Tool   `json:"tools"`
}
type Config struct {
	Authentication identityverify.Config    `json:"authentication"`
	Vault          delegation.Config        `json:"vault"`
	OAuthProviders []oauthdelegate.Provider `json:"oauthProviders"`
	Socket         string                   `json:"socket"`
	Database       string                   `json:"database"`
	Grants         []Grant                  `json:"grants"`
	Connections    []Connection             `json:"connections"`
}
type Server struct {
	vault       *delegation.Vault
	oauth       *oauthdelegate.Manager
	broker      *Broker
	connections []Connection
	client      *http.Client
}

func NewServer(cfg Config) (*Server, error) {
	if len(cfg.Connections) == 0 {
		return nil, errors.New("personal connections are required")
	}
	vault, err := delegation.New(cfg.Vault)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, c := range cfg.Connections {
		u, err := url.Parse(c.URL)
		key := c.Identity.Issuer + "\x00" + c.Identity.Subject + "\x00" + c.Audience + "\x00" + c.CredentialTarget
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || c.Identity.Issuer == "" || c.Identity.Subject == "" || c.Audience == "" || c.CredentialTarget == "" || c.ProviderSubject == "" || c.ProviderAudience == "" || seen[key] {
			return nil, errors.New("invalid personal connection")
		}
		seen[key] = true
		names := map[string]bool{}
		for _, tool := range c.Tools {
			if tool.Name == "" || tool.Scope == "" || !tool.ReadOnly || names[tool.Name] {
				return nil, errors.New("tools must be unique and read-only")
			}
			names[tool.Name] = true
		}
	}
	broker, err := Open(cfg.Database, cfg.Grants)
	if err != nil {
		return nil, err
	}
	oauth, err := oauthdelegate.Open(vault, cfg.Database, cfg.OAuthProviders)
	if err != nil {
		broker.Close()
		return nil, err
	}
	return &Server{vault: vault, oauth: oauth, broker: broker, connections: cfg.Connections, client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (s *Server) Close() error {
	err := s.oauth.Close()
	other := s.broker.Close()
	if err != nil {
		return err
	}
	return other
}
func header(h http.Header, name string) string {
	values := h.Values(name)
	if len(values) != 1 {
		return ""
	}
	return strings.TrimSpace(values[0])
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && !(r.Method == http.MethodGet && r.URL.Path == "/oauth/callback") {
		http.Error(w, "method not allowed", 405)
		return
	}
	id := Identity{Issuer: header(r.Header, "X-Authentik-Issuer"), Subject: header(r.Header, "X-Authentik-Sub")}
	if id.Issuer == "" || id.Subject == "" {
		http.Error(w, "unauthorized", 401)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/oauth/callback" {
		s.oauthCallback(w, r, id)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	switch r.URL.Path {
	case "/oauth/start":
		s.oauthStart(w, r, id, body)
		return
	case "/oauth/revoke":
		s.oauthRevoke(w, r, id, body)
		return
	case "/session":
		var req struct {
			Audience string   `json:"audience"`
			Scopes   []string `json:"scopes"`
			TTL      int      `json:"ttlSeconds"`
		}
		if json.Unmarshal(body, &req) != nil || req.TTL <= 0 || req.TTL > 900 {
			http.Error(w, "invalid session", 400)
			return
		}
		token, session, err := s.broker.Issue(r.Context(), id, req.Audience, req.Scopes, time.Duration(req.TTL)*time.Second)
		if err != nil {
			http.Error(w, "forbidden", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"token": token, "expiresAt": session.ExpiresAt})
		return
	case "/revoke":
		token := header(r.Header, "X-Selfhost-Session")
		if err := s.broker.Revoke(r.Context(), token, id); err != nil {
			http.Error(w, "forbidden", 403)
			return
		}
		w.WriteHeader(204)
		return
	case "/mcp":
	default:
		http.NotFound(w, r)
		return
	}
	var req struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if json.Unmarshal(body, &req) != nil || req.JSONRPC != "2.0" || len(req.ID) == 0 {
		http.Error(w, "invalid JSON-RPC", 400)
		return
	}
	audience := header(r.Header, "X-Selfhost-Audience")
	session := header(r.Header, "X-Selfhost-Session")
	target := header(r.Header, "X-Selfhost-Target")
	if target == "" {
		http.Error(w, "target required", 400)
		return
	}
	var connection *Connection
	for i := range s.connections {
		c := &s.connections[i]
		if c.Identity == id && c.Audience == audience && c.CredentialTarget == target {
			connection = c
			break
		}
	}
	if connection == nil {
		http.Error(w, "forbidden", 403)
		return
	}
	scope := "mcp:connect"
	var toolName string
	switch req.Method {
	case "initialize":
	case "tools/list":
		scope = "mcp:list"
	case "tools/call":
		var p struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(req.Params, &p) != nil {
			http.Error(w, "invalid tool", 400)
			return
		}
		toolName = p.Name
		scope = ""
		for _, tool := range connection.Tools {
			if tool.Name == toolName {
				scope = tool.Scope
				break
			}
		}
		if scope == "" {
			http.Error(w, "tool unavailable", 403)
			return
		}
	default:
		http.Error(w, "method unavailable", 403)
		return
	}
	if _, err := s.broker.Authorize(r.Context(), session, id, audience, scope); err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	token, err := s.oauth.Token(r.Context(), id.Issuer, id.Subject, connection.ProviderAudience, connection.CredentialTarget, connection.ProviderSubject)
	if err != nil {
		http.Error(w, "connector unavailable", 503)
		return
	}
	upstream, err := http.NewRequestWithContext(r.Context(), http.MethodPost, connection.URL, bytes.NewReader(body))
	if err != nil {
		http.Error(w, "connector unavailable", 502)
		return
	}
	upstream.Header.Set("Content-Type", "application/json")
	upstream.Header.Set("Accept", "application/json")
	upstream.Header.Set("Authorization", "Bearer "+token)
	res, err := s.client.Do(upstream)
	if err != nil {
		http.Error(w, "connector unavailable", 502)
		return
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
	if err != nil || len(data) > 4<<20 || res.StatusCode != 200 {
		http.Error(w, "connector unavailable", 502)
		return
	}
	if bytes.Contains(data, []byte(token)) {
		http.Error(w, "connector response rejected", 502)
		return
	}
	if req.Method == "tools/list" {
		var response struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
			Result  struct {
				Tools []json.RawMessage `json:"tools"`
			} `json:"result"`
		}
		if json.Unmarshal(data, &response) != nil || response.JSONRPC != "2.0" {
			http.Error(w, "invalid connector response", 502)
			return
		}
		filtered := []json.RawMessage{}
		for _, raw := range response.Result.Tools {
			var desc struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(raw, &desc) != nil {
				continue
			}
			for _, tool := range connection.Tools {
				if tool.Name == desc.Name {
					if _, err := s.broker.Authorize(r.Context(), session, id, audience, tool.Scope); err == nil {
						filtered = append(filtered, raw)
					}
					break
				}
			}
		}
		response.Result.Tools = filtered
		data, err = json.Marshal(response)
		if err != nil {
			http.Error(w, "invalid connector response", 502)
			return
		}
	}
	if !json.Valid(data) {
		http.Error(w, "invalid connector response", 502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}
