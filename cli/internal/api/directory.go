package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/access"
	"github.com/ZeiZel/self-hosted/cli/internal/directory"
)

type DirectoryConnection struct {
	Connector                        directory.ADConfig
	Source, BaseDN, Filter, Snapshot string
	IntervalSeconds                  int
}
type directorySession struct {
	api   *control
	grant SessionGrant
}

func (s directorySession) Authorize(ctx context.Context, actor directory.Actor, action, target string) error {
	if s.grant.Subject != actor.Subject || s.grant.Issuer != actor.Issuer || !slices.Contains(s.grant.Permissions, action) {
		return ErrDenied
	}
	return ctx.Err()
}
func (s directorySession) Record(ctx context.Context, d directory.Decision) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	_, err = s.api.db.ExecContext(ctx, "INSERT INTO audit VALUES(?,?,?)", raw, s.grant.Environment, s.grant.Namespace)
	return err
}

var syncDirectory sync.Mutex

func (s directorySession) connect(c DirectoryConnection) (*directory.AD, error) {
	if !regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$").MatchString(c.Source) || c.Source == "local" || c.BaseDN == "" || !filepath.IsAbs(c.Snapshot) {
		return nil, ErrUnavailable
	}
	return directory.NewAD(c.Connector, s, s)
}
func (s directorySession) collect(ctx context.Context, c DirectoryConnection, save bool) (int, error) {
	syncDirectory.Lock()
	defer syncDirectory.Unlock()
	conn, e := s.connect(c)
	if e != nil {
		return 0, e
	}
	actor := directory.Actor{Issuer: s.grant.Issuer, Subject: s.grant.Subject}
	records, e := conn.Collect(ctx, actor, c.BaseDN, c.Filter)
	if e != nil {
		return 0, e
	}
	snapshot := directorySnapshot{Source: c.Source, CapturedAt: time.Now().UTC()}
	names := map[string]string{}
	seen := map[string]bool{}
	for _, v := range records {
		id := c.Source + "/" + v.ID
		key := strings.ToLower(v.DN)
		if seen[id] || names[key] != "" {
			return 0, ErrConflict
		}
		seen[id] = true
		names[key] = id
		snapshot.Identities = append(snapshot.Identities, DirectoryUser{ID: id, Source: c.Source, Kind: v.Kind, Mail: v.Mail, DisplayName: v.DisplayName, Department: v.Department})
	}
	for _, v := range records {
		for _, dn := range v.Groups {
			if id := names[strings.ToLower(dn)]; id != "" {
				snapshot.Memberships = append(snapshot.Memberships, access.Membership{Member: c.Source + "/" + v.ID, Group: id, Source: c.Source})
			}
		}
	}
	if !save {
		return len(records), nil
	}
	raw, err := json.Marshal(snapshot)
	if err != nil || len(raw) > 32<<20 {
		return 0, ErrUnavailable
	}
	file, err := os.CreateTemp(filepath.Dir(c.Snapshot), ".directory-*")
	if err != nil {
		return 0, err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(raw)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err != nil || closeErr != nil || ctx.Err() != nil {
		return 0, ErrUnavailable
	}
	if err = os.Rename(file.Name(), c.Snapshot); err != nil {
		return 0, err
	}
	return len(records), nil
}
func (a *control) scheduleDirectory(ctx context.Context) error {
	paths := map[string]bool{}
	for _, p := range a.Directories {
		if p.AD == nil {
			continue
		}
		c := *p.AD
		s := directorySession{a, SessionGrant{Issuer: "selfhost", Subject: "directory-scheduler", Environment: p.Environment, Namespace: p.Namespace, Permissions: []string{"directory:sync"}}}
		if _, err := s.connect(c); err != nil || paths[filepath.Clean(c.Snapshot)] || c.IntervalSeconds < 60 || c.IntervalSeconds > 86400 || slices.Contains(p.Snapshots, c.Snapshot) {
			return errors.New("invalid or duplicate directory configuration")
		}
		paths[filepath.Clean(c.Snapshot)] = true
		go func() {
			ticker := time.NewTicker(time.Duration(c.IntervalSeconds) * time.Second)
			defer ticker.Stop()
			for {
				_, err := s.collect(ctx, c, true)
				result := "success"
				if err != nil {
					result = "unavailable"
				}
				_ = s.Record(ctx, directory.Decision{Actor: directory.Actor{Issuer: "selfhost", Subject: "directory-scheduler"}, Action: "directory:sync", Target: c.Source, Decision: result, At: time.Now().UTC()})
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	}
	return nil
}
func (a *control) directoryOperation(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	var c *DirectoryConnection
	for _, p := range a.Directories {
		if p.Environment == g.Environment && p.Namespace == g.Namespace {
			c = p.AD
		}
	}
	if c == nil {
		problem(w, 409, "No directory connector configured")
		return
	}
	s := directorySession{a, g}
	conn, err := s.connect(*c)
	if err != nil {
		problem(w, 503, "Connector unavailable")
		return
	}
	actor := directory.Actor{Issuer: g.Issuer, Subject: g.Subject}
	var body struct {
		BaseDN, Query, UserDN, GroupDN, Account, Name, Department string
		Present                                                   *bool
	}
	if !decode(w, r, &body) {
		return
	}
	op := strings.TrimPrefix(r.URL.Path, "/api/v1/access/ad/")
	var result any = map[string]bool{"confirmed": true}
	switch op {
	case "sync", "test":
		var n int
		n, err = s.collect(r.Context(), *c, op == "sync")
		result = map[string]any{"records": n, "saved": op == "sync"}
	case "search":
		result, err = conn.SearchPeople(r.Context(), actor, body.BaseDN, body.Query)
	case "membership":
		if body.Present == nil {
			problem(w, 422, "Specify the requested membership")
			return
		}
		err = conn.SetMembership(r.Context(), actor, body.GroupDN, body.UserDN, *body.Present)
	case "create", "edit":
		dn := body.UserDN
		if op == "create" {
			dn = body.BaseDN
		}
		err = conn.Profile(r.Context(), actor, dn, body.Account, body.Name, body.Department, op == "create")
	default:
		problem(w, 404, "Unknown directory action")
		return
	}
	if err != nil {
		if strings.Contains(err.Error(), "unavailable") || strings.Contains(err.Error(), "incomplete") {
			problem(w, 503, "Directory unavailable")
		} else {
			problem(w, 403, "Directory policy or provider rejected the operation")
		}
		return
	}
	respond(w, 200, result)
}
