package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/catalog"
	"github.com/ZeiZel/self-hosted/cli/internal/instances"
	"github.com/ZeiZel/self-hosted/cli/internal/settings"
	"github.com/google/uuid"
)

type control struct {
	ServerConfig
	*SQLiteStore
}

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, code int, message string) {
	respond(w, code, map[string]any{"code": code, "message": message, "source": "selfhost", "correlationId": uuid.NewString()})
}
func (c ServerConfig) authorized(w http.ResponseWriter, r *http.Request, permission string) (SessionGrant, bool) {
	var zero SessionGrant
	if r.Method != "GET" && r.Header.Get("X-Selfhost-Request") != "1" {
		problem(w, 403, "Missing request header")
		return zero, false
	}
	issuer, sub := r.Header.Values("X-Authentik-Issuer"), r.Header.Values("X-Authentik-Sub")
	if len(issuer) != 1 || len(sub) != 1 {
		problem(w, 401, "Authentication required")
		return zero, false
	}
	for _, g := range c.Grants {
		if g.Issuer == issuer[0] && g.Subject == sub[0] && slices.Contains(g.Permissions, permission) {
			return g, true
		}
	}
	problem(w, 403, "Permission denied")
	return zero, false
}

func (c ServerConfig) openControl() (*control, error) {
	if !filepath.IsAbs(c.Database) || !filepath.IsAbs(c.Repository) || c.Cluster == "" {
		return nil, errors.New("configure absolute database and repository paths and a cluster")
	}
	store, err := OpenSQLiteStore(c.Database)
	if err != nil {
		return nil, err
	}
	_, err = store.db.Exec(`CREATE TABLE IF NOT EXISTS suspensions(actor TEXT PRIMARY KEY,created INTEGER);
 CREATE TABLE IF NOT EXISTS session_activity(actor TEXT PRIMARY KEY,environment TEXT,namespace TEXT,last_seen INTEGER);
 CREATE TABLE IF NOT EXISTS revocations(id TEXT PRIMARY KEY,provider TEXT,issuer TEXT,subject TEXT,environment TEXT,namespace TEXT,status TEXT,attempts INTEGER,next INTEGER,UNIQUE(provider,issuer,subject));
 CREATE TABLE IF NOT EXISTS local_rules(environment TEXT,namespace TEXT,version INTEGER,body BLOB,PRIMARY KEY(environment,namespace));
 CREATE TABLE IF NOT EXISTS plans (digest TEXT PRIMARY KEY, actor TEXT, body BLOB);
 CREATE TABLE IF NOT EXISTS audit (event BLOB NOT NULL, environment TEXT, namespace TEXT);
 CREATE TABLE IF NOT EXISTS locks (instance TEXT PRIMARY KEY, operation TEXT UNIQUE);
 CREATE TABLE IF NOT EXISTS operation_approvals (operation TEXT PRIMARY KEY, digest TEXT NOT NULL, reviewer TEXT NOT NULL, approved_at INTEGER NOT NULL, status TEXT NOT NULL);`)
	if err != nil {
		store.Close()
		return nil, err
	}
	return &control{c, store}, nil
}

type route func(http.ResponseWriter, *http.Request, SessionGrant)

func (a *control) mount(m *http.ServeMux) error {
	c := a.ServerConfig
	handle := func(path, permission string, fn route) {
		m.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			g, ok := c.authorized(w, r, permission)
			if ok {
				fn(w, r, g)
			}
		})
	}
	for _, path := range []string{"catalog", "packages", "instances", "instances/{id}/settings"} {
		handle("GET /api/v1/"+path, "catalog:read", a.inventory)
	}
	handle("GET /api/v1/operations", "operations:read", a.history)
	handle("GET /api/v1/operations/{id}", "operations:read", a.history)
	handle("GET /api/v1/observed", "observed:read", a.observed)
	m.HandleFunc("GET /api/v1/panels/{feature}", func(w http.ResponseWriter, r *http.Request) {
		if g, ok := a.authorized(w, r, r.PathValue("feature")+":read"); ok {
			a.panel(w, r, g)
		}
	})
	handle("GET /api/v1/cost", "cost:read", a.costReport)
	if err := a.mountTemporary(handle); err != nil {
		return err
	}
	handle("POST /api/v1/access/matrix", "access:manage", a.editMatrix)
	for op, permission := range map[string]string{"search": "directory:read", "sync": "directory:sync", "test": "directory:sync", "membership": "directory:membership:write", "create": "directory:create", "edit": "directory:profile:write"} {
		handle("POST /api/v1/access/ad/"+op, permission, a.directoryOperation)
	}
	handle("GET /api/v1/access/{view}", "access:read", a.accessView)
	handle("GET /api/v1/audit", "audit:read", a.history)
	handle("POST /api/v1/plans", "operations:plan", a.plan)
	handle("POST /api/v1/operations", "operations:submit", a.submit)
	handle("GET /api/v1/access/sessions", "access:read", a.sessions)
	handle("POST /api/v1/access/onboard", "access:onboard", a.onboard)
	handle("POST /api/v1/access/offboard", "access:suspend", a.offboard)
	handle("GET /api/v1/access/offboard", "access:read", a.offboard)
	return nil
}
func (c ServerConfig) revision(ctx context.Context) (string, error) {
	b, err := exec.CommandContext(ctx, "git", "-C", c.Repository, "rev-parse", "HEAD").Output()
	return strings.TrimSpace(string(b)), err
}

func instanceID(i instances.Instance) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join([]string{i.Cluster, i.Environment, i.Namespace, i.Release}, "/")))
}
func (c ServerConfig) scoped(g SessionGrant) ([]instances.Instance, error) {
	state, _, err := instances.Load(c.Repository, g.Environment)
	if err != nil {
		return nil, err
	}
	var list []instances.Instance
	for _, i := range state.Instances {
		if i.Cluster == c.Cluster && i.Namespace == g.Namespace {
			list = append(list, i)
		}
	}
	return list, nil
}
func (a *control) inventory(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	rev, e := a.revision(r.Context())
	list, err := a.scoped(g)
	if e != nil || err != nil {
		problem(w, 503, "Desired state unavailable")
		return
	}
	id := r.PathValue("id")
	allowed := map[string]bool{}
	type row struct {
		instances.Instance
		ID string `json:"id"`
	}
	rows := []row{}
	for _, i := range list {
		if id != "" && instanceID(i) != id {
			continue
		}
		allowed[i.PackageRef] = true
		if id != "" {
			if !slices.Contains(g.Permissions, "settings:read") {
				problem(w, 403, "Settings access denied")
				return
			}
			p, err := settings.Load(a.Repository, i.PackageRef)
			if err != nil {
				problem(w, 422, "No supported settings schema")
				return
			}
			resolved, err := a.resolved(i, p)
			if err != nil {
				problem(w, 422, "Profile settings unavailable")
				return
			}
			respond(w, 200, map[string]any{"revision": rev, "fields": a.fields(resolved, p), "values": settings.Redact(p.Schema, resolved.Settings)})
			return
		}
		i.Settings = nil
		i.Lockfile = ""
		rows = append(rows, row{i, instanceID(i)})
	}
	if id != "" {
		problem(w, 404, "Unknown instance")
		return
	}
	out := map[string]any{"instances": rows, "revision": rev}
	if !strings.HasSuffix(r.URL.Path, "/instances") {
		cat, err := catalog.Load(a.Repository)
		if err != nil {
			problem(w, 503, "Catalog unavailable")
			return
		}
		packages := []catalog.Package{}
		for _, pkg := range cat.Packages {
			if allowed[pkg.ID] {
				pkg.Origins = nil
				packages = append(packages, pkg)
			}
		}
		out["packages"] = packages
	}
	respond(w, 200, out)
}
func (a *control) Record(ctx context.Context, event AuditEvent) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = a.db.ExecContext(ctx, "INSERT INTO audit VALUES (?,?,?)", data, event.Scope.Environment, event.Scope.Namespace)
	return err
}
func (a *control) history(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	query := "SELECT body FROM operations WHERE issuer=? AND subject=? AND json_extract(scope,'$.Environment')=? AND json_extract(scope,'$.Namespace')=?"
	args := []any{g.Issuer, g.Subject, g.Environment, g.Namespace}
	id := r.PathValue("id")
	if id != "" {
		query += " AND id=?"
		args = append(args, id)
	}
	if r.URL.Path == "/api/v1/audit" {
		query = "SELECT event FROM audit WHERE environment=? AND namespace=?"
		args = []any{g.Environment, g.Namespace}
	}
	rows, err := a.db.QueryContext(r.Context(), query+" ORDER BY rowid DESC LIMIT 100", args...)
	if err != nil {
		problem(w, 503, "History unavailable")
		return
	}
	defer rows.Close()
	list := []json.RawMessage{}
	for rows.Next() {
		var data []byte
		if rows.Scan(&data) != nil {
			problem(w, 503, "Record unavailable")
			return
		}
		list = append(list, data)
	}
	if rows.Err() != nil {
		problem(w, 503, "History unavailable")
		return
	}
	if id != "" {
		if len(list) == 0 {
			problem(w, 404, "Unknown operation")
			return
		}
		respond(w, 200, list[0])
		return
	}
	respond(w, 200, list)
}
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		problem(w, 400, "Invalid request body")
		return false
	}
	return true
}
func (a *control) Authorize(ctx context.Context, actor Actor, s Scope) error {
	if a.blocked(ctx, actor) {
		return ErrDenied
	}
	for _, g := range a.Grants {
		if actor != (Actor{g.Issuer, g.Subject}) || s.Environment != g.Environment || s.Namespace != g.Namespace || (!slices.Contains(g.Permissions, "instances:"+s.Action) && !a.activeGrant(ctx, actor, s)) {
			continue
		}
		if g.DirectoryID != "" {
			policy, e := a.policy(ctx, g)
			if e != nil {
				return ErrUnavailable
			}
			if policy.Identities[g.DirectoryID].ID == "" {
				return ErrDenied
			}
			rights := policy.rights(g.DirectoryID, s.Instance, s.Action, time.Now().UTC())
			if rights.Denied || !rights.Allowed && !a.activeGrant(ctx, actor, s) {
				return ErrDenied
			}
		}
		list, err := a.scoped(g)
		if err != nil {
			return ErrUnavailable
		}
		for _, i := range list {
			if i.Enabled && instanceID(i) == s.Instance && slices.Contains([]string{"restart", "configure", "update", "rollback", "backup"}, s.Action) {
				return nil
			}
		}
	}
	return ErrDenied
}
func (a *control) plan(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	var in struct {
		Target, Action, BaseRevision string
		Changes                      map[string]any
	}
	if !decode(w, r, &in) {
		return
	}
	rev, err := a.revision(r.Context())
	if err != nil || rev != in.BaseRevision {
		problem(w, 409, "Revision changed")
		return
	}
	actor := Actor{g.Issuer, g.Subject}
	scope := Scope{g.Environment, g.Namespace, in.Target, in.Action}
	if authErr := a.Authorize(r.Context(), actor, scope); authErr != nil {
		_ = a.Record(r.Context(), AuditEvent{actor, scope, "deny", "plan", time.Now().UTC()})
		if errors.Is(authErr, ErrUnavailable) {
			problem(w, 503, "Authorization unavailable")
			return
		}
		problem(w, 403, "Instance or action denied")
		return
	}
	p := Plan{Revision: rev, ExpiresAt: time.Now().UTC().Add(10 * time.Minute), Scope: scope, AffectedInstances: []string{in.Target}, RetainedData: []string{"Persistent volumes", "Desired state"}}
	p.Actor = actor
	if scope.Action == "configure" || scope.Action == "update" || scope.Action == "rollback" {
		p.Changes = in.Changes
		_, diff, e := a.prepare(r.Context(), p)
		if e != nil {
			problem(w, 422, "Change rejected by schema, locks or capacity policy")
			return
		}
		p.Diff = diff
		p.RetainedData = []string{"Persistent volumes", "Previous Git revision"}
	} else if len(in.Changes) > 0 {
		problem(w, 422, "Unexpected changes")
		return
	}
	b, _ := json.Marshal(p)
	sum := sha256.Sum256(b)
	p.Digest = hex.EncodeToString(sum[:])
	b, _ = json.Marshal(p)
	user, _ := json.Marshal(actor)
	if _, err = a.db.ExecContext(r.Context(), "INSERT INTO plans VALUES(?,?,?)", p.Digest, string(user), b); err != nil {
		problem(w, 503, "Could not persist plan")
		return
	}
	respond(w, 201, p)
}
func (a *control) submit(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	var in struct{ Digest string }
	if !decode(w, r, &in) {
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		problem(w, 400, "Idempotency-Key required")
		return
	}
	actor := Actor{g.Issuer, g.Subject}
	user, _ := json.Marshal(actor)
	var b []byte
	var p Plan
	err := a.db.QueryRowContext(r.Context(), "SELECT body FROM plans WHERE digest=? AND actor=?", in.Digest, string(user)).Scan(&b)
	if err != nil || json.Unmarshal(b, &p) != nil {
		problem(w, 404, "Unknown plan")
		return
	}
	rev, err := a.revision(r.Context())
	if err != nil {
		problem(w, 503, "Revision unavailable")
		return
	}
	var previous []byte
	if err := a.db.QueryRowContext(r.Context(), "SELECT body FROM operations WHERE issuer=? AND subject=? AND key=?", actor.Issuer, actor.Subject, key).Scan(&previous); err == nil {
		var op Operation
		if json.Unmarshal(previous, &op) != nil || op.PlanDigest != in.Digest {
			problem(w, 409, "Idempotency key conflict")
			return
		}
		if op.Scope.Environment != g.Environment || op.Scope.Namespace != g.Namespace {
			problem(w, 403, "Operation unavailable")
			return
		}
		respond(w, 200, op)
		return
	}
	svc := Service{Authorizer: a, Operations: a, Audit: a, Now: time.Now}
	op, err := svc.Enqueue(r.Context(), actor, p, Operation{IdempotencyKey: key, PayloadDigest: in.Digest, PlanDigest: in.Digest, Revision: rev, Scope: p.Scope})
	switch {
	case errors.Is(err, ErrDenied):
		problem(w, 403, "Operation denied")
	case errors.Is(err, ErrConflict), errors.Is(err, ErrStalePlan):
		problem(w, 409, fmt.Sprint(err))
	case err != nil:
		problem(w, 503, "Could not queue operation")
	default:
		respond(w, 202, op)
	}
}
