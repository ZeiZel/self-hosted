// Package personal exposes read-only service operations under personal credentials.
package personal

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/delegation"
	"github.com/ZeiZel/self-hosted/cli/internal/identityverify"
	"github.com/ZeiZel/self-hosted/cli/internal/mcpbroker"
	"github.com/ZeiZel/self-hosted/cli/internal/oauthdelegate"
)

type Connection struct {
	PersonalAPIKey         bool               `json:"personalAPIKey"`
	Identity               mcpbroker.Identity `json:"identity"`
	Service                string             `json:"service"`
	BaseURL                string             `json:"baseURL"`
	CredentialTarget       string             `json:"credentialTarget"`
	ProviderSubject        string             `json:"providerSubject"`
	CredentialAudience     string             `json:"credentialAudience"`
	Workspace              string             `json:"workspace"`
	Allowed                []string           `json:"allowed"`
	Executable             []string           `json:"executable"`
	AllowWorkflowExecution bool               `json:"allowWorkflowExecution"`
}
type Config struct {
	Authentication identityverify.Config    `json:"authentication"`
	OAuthProviders []oauthdelegate.Provider `json:"oauthProviders"`
	Vault          delegation.Config        `json:"vault"`
	Socket         string                   `json:"socket"`
	Database       string                   `json:"database"`
	Audience       string                   `json:"audience"`
	Grants         []mcpbroker.Grant        `json:"grants"`
	Connections    []Connection             `json:"connections"`
}
type Server struct {
	config    Config
	vault     *delegation.Vault
	oauth     *oauthdelegate.Manager
	approvals *sql.DB
	broker    *mcpbroker.Broker
	client    *http.Client
}

var segment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func Open(cfg Config) (*Server, error) {
	if cfg.Audience == "" || len(cfg.Connections) == 0 {
		return nil, errors.New("audience and personal connections required")
	}
	vault, err := delegation.New(cfg.Vault)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, c := range cfg.Connections {
		u, e := url.Parse(c.BaseURL)
		k := c.Identity.Issuer + "\x00" + c.Identity.Subject + "\x00" + c.Service
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" || c.Identity.Issuer == "" || c.Identity.Subject == "" || c.CredentialTarget != c.Service || c.CredentialAudience == "" || c.ProviderSubject == "" || len(c.Allowed) == 0 || seen[k] {
			return nil, errors.New("invalid personal service connection")
		}
		switch c.Service {
		case "gitlab", "plane", "affine", "n8n":
		default:
			return nil, errors.New("unsupported service")
		}
		if c.PersonalAPIKey && c.Service != "plane" {
			return nil, errors.New("personal keys require Plane CE")
		}
		if c.Service == "plane" && !segment.MatchString(c.Workspace) {
			return nil, errors.New("invalid Plane workspace")
		}
		for _, a := range c.Allowed {
			parts := strings.Split(a, "/")
			if len(parts) > 2 || len(parts) == 0 {
				return nil, errors.New("invalid resource allowance")
			}
			for _, p := range parts {
				if !segment.MatchString(p) {
					return nil, errors.New("invalid resource allowance")
				}
			}
		}
		seen[k] = true
	}
	broker, e := mcpbroker.Open(cfg.Database, cfg.Grants)
	if e != nil {
		return nil, e
	}
	var oauth *oauthdelegate.Manager
	if len(cfg.OAuthProviders) > 0 {
		oauth, e = oauthdelegate.Open(vault, cfg.Database, cfg.OAuthProviders)
		if e != nil {
			broker.Close()
			return nil, e
		}
	} else {
		for _, c := range cfg.Connections {
			if !c.PersonalAPIKey {
				broker.Close()
				return nil, errors.New("OAuth providers required")
			}
		}
	}
	db, e := sql.Open("sqlite", cfg.Database)
	if e != nil {
		func() {
			if oauth != nil {
				oauth.Close()
			}
		}()
		broker.Close()
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`CREATE TABLE IF NOT EXISTS connector_audit(issuer TEXT,subject TEXT,tool TEXT,decision TEXT,created INTEGER); CREATE TABLE IF NOT EXISTS approvals (token_hash TEXT PRIMARY KEY,issuer TEXT NOT NULL,subject TEXT NOT NULL,session_hash TEXT NOT NULL,action_hash TEXT NOT NULL,expires INTEGER NOT NULL,used INTEGER NOT NULL)`)
	if e != nil {
		db.Close()
		func() {
			if oauth != nil {
				oauth.Close()
			}
		}()
		broker.Close()
		return nil, e
	}
	return &Server{config: cfg, vault: vault, oauth: oauth, approvals: db, broker: broker, client: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (s *Server) Close() error {
	err := s.approvals.Close()
	var oauthErr error
	if s.oauth != nil {
		oauthErr = s.oauth.Close()
	}
	other := s.broker.Close()
	if oauthErr != nil {
		return oauthErr
	}
	if err != nil {
		return err
	}
	return other
}
func header(h http.Header, name string) string {
	v := h.Values(name)
	if len(v) != 1 {
		return ""
	}
	return strings.TrimSpace(v[0])
}
func allowed(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	id := mcpbroker.Identity{Issuer: header(r.Header, "X-Authentik-Issuer"), Subject: header(r.Header, "X-Authentik-Sub")}
	token := header(r.Header, "X-Selfhost-Session")
	if id.Issuer == "" || id.Subject == "" || token == "" {
		http.Error(w, "unauthorized", 401)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/confirm-workflow" {
		s.confirm(w, r, id, token)
		return
	}
	if r.URL.Path == "/mcp" {
		s.serveMCP(w, r, id, token)
		return
	}
	if r.URL.Path == "/tools/list" {
		type entry struct {
			Name    string `json:"name"`
			Service string `json:"service"`
		}
		list := []entry{}
		for _, c := range s.config.Connections {
			if c.Identity != id {
				continue
			}
			if _, err := s.credential(r.Context(), c); err != nil {
				continue
			}
			scope := c.Service + ":read"
			if _, e := s.broker.Authorize(r.Context(), token, id, s.config.Audience, scope); e != nil {
				continue
			}
			switch c.Service {
			case "gitlab":
				list = append(list, entry{"gitlab.project", c.Service}, entry{"gitlab.merge_request", c.Service})
			case "plane":
				list = append(list, entry{"plane.work_item", c.Service})
			case "affine":
				list = append(list, entry{"affine.document", c.Service})
			case "n8n":
				list = append(list, entry{"n8n.workflow", c.Service})
				if c.AllowWorkflowExecution && len(c.Executable) > 0 {
					if _, e := s.broker.Authorize(r.Context(), token, id, s.config.Audience, "n8n:execute"); e == nil {
						list = append(list, entry{"n8n.run", c.Service})
					}
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(list)
		return
	}
	if r.URL.Path != "/tools/call" {
		http.NotFound(w, r)
		return
	}
	var request struct {
		Tool     string          `json:"tool"`
		Resource string          `json:"resource"`
		Item     string          `json:"item"`
		Payload  json.RawMessage `json:"payload"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	if !regexp.MustCompile("^[a-z_]+[.][a-z_]+$").MatchString(request.Tool) {
		http.Error(w, "unknown tool", 400)
		return
	}
	if _, err := s.approvals.ExecContext(r.Context(), "INSERT INTO connector_audit VALUES(?,?,?,?,?)", id.Issuer, id.Subject, request.Tool, "attempt", time.Now().Unix()); err != nil {
		http.Error(w, "audit unavailable", 503)
		return
	}
	audit := &toolResponse{ResponseWriter: w, code: 200}
	w = audit
	defer func() {
		status := "allowed"
		if audit.code >= 500 {
			status = "provider unavailable"
		} else if audit.code >= 400 {
			status = "denied"
		}
		_, _ = s.approvals.Exec("INSERT INTO connector_audit VALUES(?,?,?,?,?)", id.Issuer, id.Subject, request.Tool, status, time.Now().Unix())
	}()
	service := ""
	switch request.Tool {
	case "gitlab.project", "gitlab.merge_request":
		service = "gitlab"
	case "plane.work_item":
		service = "plane"
	case "affine.document":
		service = "affine"
	case "n8n.workflow", "n8n.run":
		service = "n8n"
	default:
		http.Error(w, "tool unavailable", 403)
		return
	}
	scope := service + ":read"
	if request.Tool == "n8n.run" {
		scope = "n8n:execute"
	}
	if _, err := s.broker.Authorize(r.Context(), token, id, s.config.Audience, scope); err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	var conn *Connection
	for i := range s.config.Connections {
		c := &s.config.Connections[i]
		if c.Identity == id && c.Service == service {
			conn = c
			break
		}
	}
	if conn == nil || !segment.MatchString(request.Resource) {
		http.Error(w, "tool unavailable", 403)
		return
	}
	resource := request.Resource
	if service == "affine" {
		if !segment.MatchString(request.Item) {
			http.Error(w, "invalid resource", 400)
			return
		}
		resource += "/" + request.Item
	}
	if !allowed(conn.Allowed, resource) {
		http.Error(w, "forbidden", 403)
		return
	}
	if request.Tool == "n8n.run" && s.workflowConnection(id, request.Resource) == nil {
		http.Error(w, "forbidden", 403)
		return
	}
	endpoint := strings.TrimRight(conn.BaseURL, "/")
	switch request.Tool {
	case "gitlab.project":
		endpoint += "/api/v4/projects/" + url.PathEscape(request.Resource)
	case "gitlab.merge_request":
		if !segment.MatchString(request.Item) {
			http.Error(w, "invalid merge request", 400)
			return
		}
		endpoint += "/api/v4/projects/" + url.PathEscape(request.Resource) + "/merge_requests/" + url.PathEscape(request.Item)
	case "plane.work_item":
		if !segment.MatchString(request.Item) {
			http.Error(w, "Plane requires an allowed project and work item", 400)
			return
		}
	case "affine.document":
		endpoint += "/api/workspaces/" + url.PathEscape(request.Resource) + "/docs/" + url.PathEscape(request.Item)
	case "n8n.workflow", "n8n.run":
		endpoint += "/api/v1/workflows/" + url.PathEscape(request.Resource)
		if request.Tool == "n8n.run" {
			endpoint += "/run"
		}
	}
	credential, err := s.credential(r.Context(), *conn)
	if err != nil {
		http.Error(w, "connector unavailable", 503)
		return
	}
	if request.Tool == "plane.work_item" {
		result, e := planeRead(r.Context(), *conn, request.Resource, request.Item, credential)
		if e != nil || result.Status == 502 {
			http.Error(w, "Plane unavailable", 502)
			return
		}
		if result.Status != 200 {
			http.Error(w, "Plane access denied", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(result.Data)
		return
	}
	method := http.MethodGet
	var payload io.Reader
	if request.Tool == "n8n.run" {
		action := workflowAction{Resource: request.Resource, Payload: request.Payload}
		if err := s.consume(r.Context(), id, token, header(r.Header, "X-Selfhost-Confirmation"), action, conn.BaseURL); err != nil {
			http.Error(w, "confirmation required", 403)
			return
		}
		method = http.MethodPost
		payload = bytes.NewReader(request.Payload)
	}
	upstream, err := http.NewRequestWithContext(r.Context(), method, endpoint, payload)
	if err != nil {
		http.Error(w, "connector unavailable", 502)
		return
	}
	if method == http.MethodPost {
		upstream.Header.Set("Content-Type", "application/json")
	}
	switch service {
	case "gitlab":
		upstream.Header.Set("PRIVATE-TOKEN", credential)
	case "plane":
		upstream.Header.Set("X-API-Key", credential)
	case "n8n":
		upstream.Header.Set("X-N8N-API-KEY", credential)
	case "affine":
		upstream.Header.Set("Authorization", "Bearer "+credential)
	}
	res, err := s.client.Do(upstream)
	if err != nil {
		http.Error(w, "connector unavailable", 502)
		return
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 404 {
		http.Error(w, "access denied or outside scope", 403)
		return
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (4<<20)+1))
	if err != nil || len(data) > 4<<20 || (res.StatusCode < 200 || res.StatusCode >= 300) {
		http.Error(w, "resource unavailable", 502)
		return
	}
	if bytes.Contains(data, []byte(credential)) {
		http.Error(w, "connector response rejected", 502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if request.Tool == "n8n.run" {
		_ = json.NewEncoder(w).Encode(map[string]bool{"accepted": true})
		return
	}
	if service == "affine" {
		_ = json.NewEncoder(w).Encode(map[string]string{"format": "yjs-update-base64", "data": base64.StdEncoding.EncodeToString(data)})
		return
	}
	if service == "n8n" {
		var workflow struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Active bool   `json:"active"`
		}
		if json.Unmarshal(data, &workflow) != nil {
			http.Error(w, "invalid response", 502)
			return
		}
		_ = json.NewEncoder(w).Encode(workflow)
		return
	}
	if !json.Valid(data) {
		http.Error(w, "invalid response", 502)
		return
	}
	_, _ = w.Write(data)
}

type toolResponse struct {
	http.ResponseWriter
	code int
}

func (w *toolResponse) WriteHeader(code int) { w.code = code; w.ResponseWriter.WriteHeader(code) }
