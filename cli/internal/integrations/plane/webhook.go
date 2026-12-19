// Package plane handles authenticated GitLab merge request deliveries.
package plane

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type Project struct {
	Closed         string `json:"closed_without_merge_state"`
	BotUserID      int64  `json:"bot_user_id"`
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
	WebhookAuth string    `json:"webhook_auth"`
	BaseURL     string    `json:"base_url"`
	Database    string    `json:"database"`
	Projects    []Project `json:"projects"`
}
type Handler struct {
	cfg           Config
	db            *sql.DB
	token, apiKey string
	signingKey    []byte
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
	if cfg.Database == "" || apiKey == "" || len(cfg.Projects) == 0 || (cfg.WebhookAuth != "signed" && cfg.WebhookAuth != "legacy") {
		return nil, fmt.Errorf("database, webhook token, API key and project mappings are required")
	}
	var signingKey []byte
	if cfg.WebhookAuth == "signed" {
		if !strings.HasPrefix(token, "whsec_") {
			return nil, fmt.Errorf("signed webhooks require a signing token")
		}
		signingKey, err = base64.StdEncoding.DecodeString(strings.TrimPrefix(token, "whsec_"))
		if err != nil || len(signingKey) < 24 {
			return nil, fmt.Errorf("invalid webhook signing token")
		}
	} else if len(token) < 24 {
		return nil, fmt.Errorf("legacy webhook token required")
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
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS issue_events(project INTEGER,issue TEXT,updated TEXT NOT NULL,PRIMARY KEY(project,issue)); CREATE TABLE IF NOT EXISTS pipeline_comments(project INTEGER,pipeline INTEGER,issue TEXT,phase TEXT,PRIMARY KEY(project,pipeline,issue)); CREATE TABLE IF NOT EXISTS deliveries (id TEXT PRIMARY KEY, digest TEXT NOT NULL); CREATE TABLE IF NOT EXISTS merge_requests (project INTEGER NOT NULL, mr INTEGER NOT NULL, updated TEXT NOT NULL, PRIMARY KEY(project,mr))`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Handler{cfg: cfg, db: db, token: token, apiKey: apiKey, signingKey: signingKey, client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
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
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	delivery := ""
	if h.cfg.WebhookAuth == "signed" {
		delivery, err = h.verifySignature(r, body)
		if err != nil {
			http.Error(w, "unauthorized", 401)
			return
		}
	} else {
		tokens := r.Header.Values("X-Gitlab-Token")
		if len(tokens) != 1 || subtle.ConstantTimeCompare([]byte(tokens[0]), []byte(h.token)) != 1 {
			http.Error(w, "unauthorized", 401)
			return
		}
		delivery = r.Header.Get("Idempotency-Key")
		if delivery == "" {
			delivery = r.Header.Get("X-Gitlab-Event-UUID")
		}
	}
	hook := r.Header.Get("X-Gitlab-Event")
	if hook != "Merge Request Hook" && hook != "Pipeline Hook" && hook != "Push Hook" {
		http.Error(w, "unsupported event", 400)
		return
	}
	if delivery == "" || len(delivery) > 200 {
		http.Error(w, "missing delivery ID", 400)
		return
	}
	var e event
	var payload struct {
		UserID int64 `json:"user_id"`
		User   struct {
			ID int64 `json:"id"`
		} `json:"user"`
		Ref     string `json:"ref"`
		Before  string `json:"before"`
		After   string `json:"after"`
		Commits []struct {
			Timestamp string `json:"timestamp"`
		} `json:"commits"`
		Attributes struct {
			Ref      string `json:"ref"`
			Status   string `json:"status"`
			Finished string `json:"finished_at"`
		} `json:"object_attributes"`
	}
	if json.Unmarshal(body, &e) != nil || json.Unmarshal(body, &payload) != nil || e.Project.ID <= 0 {
		http.Error(w, "invalid event", 400)
		return
	}
	valid := false
	switch hook {
	case "Merge Request Hook":
		valid = e.ObjectKind == "merge_request" && e.Object.ID > 0
	case "Pipeline Hook":
		valid = e.ObjectKind == "pipeline" && e.Object.ID > 0
		if valid && payload.Attributes.Status != "failed" {
			w.WriteHeader(204)
			return
		}
		e.Object.SourceBranch = payload.Attributes.Ref
		if e.Object.UpdatedAt == "" {
			e.Object.UpdatedAt = payload.Attributes.Finished
		}
	case "Push Hook":
		valid = e.ObjectKind == "push" && strings.HasPrefix(payload.Ref, "refs/heads/")
		if valid && (!regexp.MustCompile("^0{40,64}$").MatchString(payload.Before) || len(payload.Commits) == 0) {
			w.WriteHeader(204)
			return
		}
		if valid {
			e.Object.SourceBranch = strings.TrimPrefix(payload.Ref, "refs/heads/")
			e.Object.UpdatedAt = payload.Commits[len(payload.Commits)-1].Timestamp
		}
	}
	if !valid {
		http.Error(w, "invalid event kind", 400)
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
	if project.BotUserID > 0 && (payload.UserID == project.BotUserID || payload.User.ID == project.BotUserID) {
		w.WriteHeader(204)
		return
	}
	updated, err := parseTime(e.Object.UpdatedAt)
	if err != nil {
		http.Error(w, "invalid timestamp", 400)
		return
	}
	state := ""
	switch {
	case hook == "Pipeline Hook":
		state = ""
	case hook == "Push Hook":
		state = project.InProgress
	case e.Object.State == "closed":
		if project.Closed == "" {
			w.WriteHeader(204)
			return
		}
		state = project.Closed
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
	if hook == "Merge Request Hook" {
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
	}
	seen := map[string]bool{}
	for _, key := range matches {
		if seen[key] {
			continue
		}
		seen[key] = true
		pipeline := int64(0)
		if hook == "Pipeline Hook" {
			pipeline = e.Object.ID
		} else {
			var last string
			err = h.db.QueryRowContext(r.Context(), "SELECT updated FROM issue_events WHERE project=? AND issue=?", e.Project.ID, key).Scan(&last)
			if err != nil && err != sql.ErrNoRows {
				http.Error(w, "storage unavailable", 503)
				return
			}
			if last != "" {
				at, _ := time.Parse(time.RFC3339Nano, last)
				if !updated.After(at) {
					continue
				}
			}
		}
		if err = h.update(r.Context(), *project, key, state, pipeline); err != nil {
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
	if err == nil && hook != "Pipeline Hook" {
		for issue := range seen {
			var last string
			readErr := tx.QueryRowContext(r.Context(), "SELECT updated FROM issue_events WHERE project=? AND issue=?", e.Project.ID, issue).Scan(&last)
			if readErr != nil && readErr != sql.ErrNoRows {
				err = readErr
				break
			}
			at, _ := time.Parse(time.RFC3339Nano, last)
			if updated.After(at) {
				_, err = tx.ExecContext(r.Context(), "INSERT OR REPLACE INTO issue_events VALUES(?,?,?)", e.Project.ID, issue, updated.Format(time.RFC3339Nano))
				if err != nil {
					break
				}
			}
		}
	}
	if err == nil && hook == "Merge Request Hook" {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO merge_requests(project,mr,updated) VALUES(?,?,?) ON CONFLICT(project,mr) DO UPDATE SET updated=excluded.updated`, e.Project.ID, e.Object.ID, updated.Format(time.RFC3339Nano))
	}
	if err != nil || tx.Commit() != nil {
		http.Error(w, "storage unavailable", 503)
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) update(ctx context.Context, p Project, key, state string, pipeline int64) error {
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
	if pipeline > 0 {
		marker := fmt.Sprintf("gitlab-%d-pipeline-%d", p.GitLabID, pipeline)
		result, e := h.db.ExecContext(ctx, "INSERT OR IGNORE INTO pipeline_comments VALUES(?,?,?,?)", p.GitLabID, pipeline, key, "pending")
		if e != nil {
			return e
		}
		if n, _ := result.RowsAffected(); n == 0 {
			var phase string
			if h.db.QueryRowContext(ctx, "SELECT phase FROM pipeline_comments WHERE project=? AND pipeline=? AND issue=?", p.GitLabID, pipeline, key).Scan(&phase) == nil && phase == "posted" {
				return nil
			}
			return fmt.Errorf("unconfirmed comment requires reconciliation")
		}
		base.Path += "comments/"
		raw, _ := json.Marshal(map[string]string{"comment_html": fmt.Sprintf("<p>GitLab pipeline #%d failed.</p>", pipeline), "external_id": marker, "external_source": "gitlab"})
		request, e := http.NewRequestWithContext(ctx, http.MethodPost, base.String(), bytes.NewReader(raw))
		if e != nil {
			return e
		}
		request.Header.Set("X-API-Key", h.apiKey)
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", marker+"-"+key)
		response, e := h.client.Do(request)
		if e != nil {
			return e
		}
		defer response.Body.Close()
		if response.StatusCode/100 != 2 {
			return fmt.Errorf("comment rejected")
		}
		_, e = h.db.ExecContext(ctx, "UPDATE pipeline_comments SET phase='posted' WHERE project=? AND pipeline=? AND issue=?", p.GitLabID, pipeline, key)
		return e
	}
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

// verifySignature verifies GitLab's Standard Webhooks signature and freshness.
func (h *Handler) verifySignature(r *http.Request, body []byte) (string, error) {
	ids, timestamps, signatures := r.Header.Values("Webhook-Id"), r.Header.Values("Webhook-Timestamp"), r.Header.Values("Webhook-Signature")
	if len(ids) != 1 || len(timestamps) != 1 || len(signatures) != 1 || ids[0] == "" || len(ids[0]) > 200 {
		return "", fmt.Errorf("invalid signature headers")
	}
	seconds, err := strconv.ParseInt(timestamps[0], 10, 64)
	if err != nil {
		return "", err
	}
	delta := time.Since(time.Unix(seconds, 0))
	if delta < -5*time.Minute || delta > 5*time.Minute {
		return "", fmt.Errorf("stale signature")
	}
	mac := hmac.New(sha256.New, h.signingKey)
	_, _ = mac.Write([]byte(ids[0] + "." + timestamps[0] + "."))
	_, _ = mac.Write(body)
	expected := mac.Sum(nil)
	for _, part := range strings.Fields(signatures[0]) {
		version, signature, ok := strings.Cut(part, ",")
		if !ok || version != "v1" {
			continue
		}
		decoded, err := base64.StdEncoding.DecodeString(signature)
		if err == nil && hmac.Equal(decoded, expected) {
			return ids[0], nil
		}
	}
	return "", fmt.Errorf("invalid signature")
}
