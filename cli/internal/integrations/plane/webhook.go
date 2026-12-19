// Package plane handles authenticated GitLab merge request deliveries.
package plane

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type Project struct {
	GitLabID       int64  `json:"gitlab_id"`
	Workspace      string `json:"workspace"`
	PlaneProjectID string `json:"plane_project_id"`
	Prefix         string `json:"prefix"`
	InProgress     string `json:"in_progress_state"`
	InReview       string `json:"in_review_state"`
	Approved       string `json:"approved_state"`
	Done           string `json:"done_state"`
}
type Config struct {
	BaseURL  string    `json:"base_url"`
	Database string    `json:"database"`
	Projects []Project `json:"projects"`
}
type Handler struct {
	cfg           Config
	db            *sql.DB
	token, apiKey string
	client        *http.Client
	mu            sync.Mutex
}
type event struct {
	ObjectKind string `json:"object_kind"`
	Project    struct {
		ID int64 `json:"id"`
	} `json:"project"`
	Object struct {
		ID                                                         int64 `json:"id"`
		Title, Description, SourceBranch, State, Action, UpdatedAt string
		Draft                                                      bool `json:"draft"`
	} `json:"object_attributes"`
}

// UnmarshalJSON accounts for GitLab's snake_case merge request fields.
func (e *event) UnmarshalJSON(b []byte) error {
	var raw struct {
		ObjectKind string `json:"object_kind"`
		Project    struct {
			ID int64 `json:"id"`
		} `json:"project"`
		Object struct {
			ID           int64  `json:"id"`
			Title        string `json:"title"`
			Description  string `json:"description"`
			SourceBranch string `json:"source_branch"`
			State        string `json:"state"`
			Action       string `json:"action"`
			UpdatedAt    string `json:"updated_at"`
			Draft        bool   `json:"draft"`
		} `json:"object_attributes"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	e.ObjectKind = raw.ObjectKind
	e.Project.ID = raw.Project.ID
	e.Object.ID = raw.Object.ID
	e.Object.Title = raw.Object.Title
	e.Object.Description = raw.Object.Description
	e.Object.SourceBranch = raw.Object.SourceBranch
	e.Object.State = raw.Object.State
	e.Object.Action = raw.Object.Action
	e.Object.UpdatedAt = raw.Object.UpdatedAt
	e.Object.Draft = raw.Object.Draft
	return nil
}

var segment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func Open(cfg Config, token, apiKey string) (*Handler, error) {
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("Plane URL must be an HTTPS origin")
	}
	if cfg.Database == "" || len(token) < 24 || apiKey == "" || len(cfg.Projects) == 0 {
		return nil, fmt.Errorf("database, webhook token, API key and project mappings are required")
	}
	seen := map[int64]bool{}
	for _, p := range cfg.Projects {
		if p.GitLabID <= 0 || seen[p.GitLabID] || !segment.MatchString(p.Workspace) || !segment.MatchString(p.PlaneProjectID) || !regexp.MustCompile(`^[A-Z][A-Z0-9]*$`).MatchString(p.Prefix) || p.InProgress == "" || p.InReview == "" || p.Approved == "" || p.Done == "" {
			return nil, fmt.Errorf("invalid project mapping")
		}
		seen[p.GitLabID] = true
	}
	f, err := os.OpenFile(cfg.Database, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", cfg.Database)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS deliveries (id TEXT PRIMARY KEY, digest TEXT NOT NULL); CREATE TABLE IF NOT EXISTS merge_requests (project INTEGER NOT NULL, mr INTEGER NOT NULL, updated TEXT NOT NULL, PRIMARY KEY(project,mr))`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Handler{cfg: cfg, db: db, token: token, apiKey: apiKey, client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (h *Handler) Close() error { return h.db.Close() }
func parseTime(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05 MST", "2006-01-02 15:04:05 UTC"} {
		if t, e := time.Parse(layout, s); e == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid event timestamp")
}
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	tokens := r.Header.Values("X-Gitlab-Token")
	if len(tokens) != 1 || subtle.ConstantTimeCompare([]byte(tokens[0]), []byte(h.token)) != 1 {
		http.Error(w, "unauthorized", 401)
		return
	}
	if r.Header.Get("X-Gitlab-Event") != "Merge Request Hook" {
		http.Error(w, "unsupported event", 400)
		return
	}
	delivery := r.Header.Get("Idempotency-Key")
	if delivery == "" {
		delivery = r.Header.Get("X-Gitlab-Event-UUID")
	}
	if delivery == "" || len(delivery) > 200 {
		http.Error(w, "missing delivery ID", 400)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	var e event
	if json.Unmarshal(body, &e) != nil || e.ObjectKind != "merge_request" || e.Object.ID <= 0 {
		http.Error(w, "invalid event", 400)
		return
	}
	var project *Project
	for i := range h.cfg.Projects {
		if h.cfg.Projects[i].GitLabID == e.Project.ID {
			project = &h.cfg.Projects[i]
			break
		}
	}
	if project == nil {
		http.Error(w, "project not allowed", 403)
		return
	}
	updated, err := parseTime(e.Object.UpdatedAt)
	if err != nil {
		http.Error(w, "invalid timestamp", 400)
		return
	}
	state := ""
	switch {
	case e.Object.State == "merged":
		state = project.Done
	case e.Object.Action == "approved":
		state = project.Approved
	case e.Object.State == "opened" && (e.Object.Draft || strings.HasPrefix(e.Object.Title, "Draft:")):
		state = project.InProgress
	case e.Object.State == "opened":
		state = project.InReview
	default:
		http.Error(w, "unsupported transition", 422)
		return
	}
	matcher := regexp.MustCompile(`\b` + regexp.QuoteMeta(project.Prefix) + `-[1-9][0-9]*\b`)
	matches := matcher.FindAllString(e.Object.Title+" "+e.Object.Description+" "+e.Object.SourceBranch, -1)
	if len(matches) == 0 {
		http.Error(w, "no work item", 422)
		return
	}
	sum := sha256.Sum256(body)
	digest := hex.EncodeToString(sum[:])
	h.mu.Lock()
	defer h.mu.Unlock()
	var existing string
	err = h.db.QueryRowContext(r.Context(), `SELECT digest FROM deliveries WHERE id=?`, delivery).Scan(&existing)
	if err == nil {
		if existing != digest {
			http.Error(w, "delivery conflict", 409)
		} else {
			w.WriteHeader(204)
		}
		return
	}
	if err != sql.ErrNoRows {
		http.Error(w, "storage unavailable", 503)
		return
	}
	var last string
	err = h.db.QueryRowContext(r.Context(), `SELECT updated FROM merge_requests WHERE project=? AND mr=?`, e.Project.ID, e.Object.ID).Scan(&last)
	if err != nil && err != sql.ErrNoRows {
		http.Error(w, "storage unavailable", 503)
		return
	}
	if last != "" {
		previous, _ := time.Parse(time.RFC3339Nano, last)
		if !updated.After(previous) {
			http.Error(w, "stale delivery", 409)
			return
		}
	}
	seen := map[string]bool{}
	for _, key := range matches {
		if seen[key] {
			continue
		}
		seen[key] = true
		if err = h.update(r.Context(), *project, key, state); err != nil {
			http.Error(w, "Plane update failed", 502)
			return
		}
	}
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "storage unavailable", 503)
		return
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(r.Context(), `INSERT INTO deliveries(id,digest) VALUES(?,?)`, delivery, digest)
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO merge_requests(project,mr,updated) VALUES(?,?,?) ON CONFLICT(project,mr) DO UPDATE SET updated=excluded.updated`, e.Project.ID, e.Object.ID, updated.Format(time.RFC3339Nano))
	}
	if err != nil || tx.Commit() != nil {
		http.Error(w, "storage unavailable", 503)
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) update(ctx context.Context, p Project, key, state string) error {
	base, _ := url.Parse(h.cfg.BaseURL)
	base.Path = path.Join(base.Path, "api/v1/workspaces", p.Workspace, "work-items", key) + "/"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", h.apiKey)
	res, err := h.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("lookup status %d", res.StatusCode)
	}
	var issue struct {
		ID        string `json:"id"`
		Project   string `json:"project"`
		ProjectID string `json:"project_id"`
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&issue); err != nil {
		return err
	}
	if issue.Project == "" {
		issue.Project = issue.ProjectID
	}
	if issue.Project != p.PlaneProjectID || !segment.MatchString(issue.ID) {
		return fmt.Errorf("work item outside configured project")
	}
	base.Path = path.Join("/api/v1/workspaces", p.Workspace, "projects", p.PlaneProjectID, "work-items", issue.ID) + "/"
	data, _ := json.Marshal(map[string]string{"state": state})
	req, err = http.NewRequestWithContext(ctx, http.MethodPatch, base.String(), bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", h.apiKey)
	req.Header.Set("Content-Type", "application/json")
	res, err = h.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("patch status %d", res.StatusCode)
	}
	return nil
}
