package api

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/access"
)

type ConfirmedRight struct {
	Subject, Resource, Action string
	Observed                  access.Observation
	ConfirmedAt               time.Time
}
type policyState struct {
	DirectoryPolicy
	Identities       map[string]DirectoryUser
	Sources          map[string]time.Time
	Version          int64
	LocalGrants      []access.Grant
	LocalMemberships []access.Membership
}
type localRules struct {
	Memberships []access.Membership
	Grants      []access.Grant
}

func (a *control) policy(ctx context.Context, g SessionGrant) (policyState, error) {
	s := policyState{Identities: map[string]DirectoryUser{}, Sources: map[string]time.Time{}}
	for _, candidate := range a.Directories {
		if candidate.Environment != g.Environment || candidate.Namespace != g.Namespace {
			continue
		}
		if s.Environment != "" {
			return s, ErrConflict
		}
		s.DirectoryPolicy = candidate
	}
	if s.Namespace == "" {
		return s, ErrUnavailable
	}
	for _, u := range s.Local {
		if u.ID == "" || s.Identities[u.ID].ID != "" {
			return s, ErrConflict
		}
		if u.Source == "" {
			u.Source = "local"
		}
		s.Identities[u.ID] = u
	}
	s.Memberships = slices.Clone(s.Memberships)
	if s.AD != nil {
		s.Snapshots = append(slices.Clone(s.Snapshots), s.AD.Snapshot)
	}
	for _, file := range s.Snapshots {
		var snap directorySnapshot
		f, e := os.Open(file)
		if e != nil {
			return s, ErrUnavailable
		}
		e = json.NewDecoder(io.LimitReader(f, 32<<20)).Decode(&snap)
		f.Close()
		if s.AD != nil && file == s.AD.Snapshot && snap.Source != s.AD.Source {
			return s, ErrUnavailable
		}
		age := time.Since(snap.CapturedAt)
		if e != nil || snap.Source == "" || snap.Source == "local" || age < -time.Minute || age > 24*time.Hour || !s.Sources[snap.Source].IsZero() {
			return s, ErrUnavailable
		}
		s.Sources[snap.Source] = snap.CapturedAt
		for _, u := range snap.Identities {
			if !strings.HasPrefix(u.ID, snap.Source+"/") || u.Source != snap.Source || s.Identities[u.ID].ID != "" {
				return s, ErrConflict
			}
			s.Identities[u.ID] = u
		}
		for _, member := range snap.Memberships {
			if member.Source != snap.Source || s.Identities[member.Group].Source != snap.Source || s.Identities[member.Member].Source != snap.Source || s.Identities[member.Group].Kind != "group" {
				return s, ErrDenied
			}
			s.Memberships = append(s.Memberships, member)
		}
	}
	var data []byte
	err := a.db.QueryRowContext(ctx, "SELECT version,body FROM local_rules WHERE environment=? AND namespace=?", g.Environment, g.Namespace).Scan(&s.Version, &data)
	if err == nil {
		var local localRules
		if json.Unmarshal(data, &local) != nil {
			return s, ErrUnavailable
		}
		s.LocalGrants = local.Grants
		s.LocalMemberships = local.Memberships
	} else if !errors.Is(err, sql.ErrNoRows) {
		return s, ErrUnavailable
	}
	return s, nil
}
func (s policyState) rights(id, resource, action string, now time.Time) access.Result {
	kind := access.Human
	if s.Identities[id].Kind == "service" {
		kind = access.Service
	}
	observed := access.Unknown
	for _, v := range s.Confirmed {
		if v.Subject == id && v.Resource == resource && v.Action == action && now.Sub(v.ConfirmedAt) >= 0 && now.Sub(v.ConfirmedAt) < 15*time.Minute && (v.Observed == access.ObservedAllowed || v.Observed == access.ObservedDenied) {
			observed = v.Observed
		}
	}
	return access.Evaluate(access.Principal{ID: id, Kind: kind}, resource, action, slices.Concat(s.Memberships, s.LocalMemberships), slices.Concat(s.Grants, s.LocalGrants), s.Capabilities, observed, now)
}

type editRule struct {
	Subject, Group, Resource, Action, Role string
	Deny, Remove                           bool
	ExpiresAt                              time.Time
}

func (s *policyState) edit(e editRule, now time.Time) error {
	user := s.Identities[e.Subject]
	if user.ID == "" || !e.ExpiresAt.IsZero() && !e.ExpiresAt.After(now) {
		return ErrDenied
	}
	if e.Group != "" {
		group := s.Identities[e.Group]
		if group.Kind != "group" || group.Source != "local" || user.Kind == "group" || e.Resource != "" || e.Action != "" || e.Role != "" || e.Deny {
			return ErrDenied
		}
		matches := func(m access.Membership) bool { return m.Member == user.ID && m.Group == e.Group }
		s.LocalMemberships = slices.DeleteFunc(s.LocalMemberships, matches)
		if !e.Remove {
			s.LocalMemberships = append(s.LocalMemberships, access.Membership{Member: user.ID, Group: group.ID, Source: "local", ExpiresAt: e.ExpiresAt})
		}
		return nil
	}
	if !slices.Contains(s.Capabilities, access.Capability{Role: e.Role, Resource: e.Resource, Action: e.Action}) {
		return ErrDenied
	}
	s.LocalGrants = slices.DeleteFunc(s.LocalGrants, func(x access.Grant) bool {
		return x.Subject == user.ID && x.Action == e.Action && x.Role == e.Role && x.Resource == e.Resource
	})
	if !e.Remove {
		s.LocalGrants = append(s.LocalGrants, access.Grant{Subject: user.ID, Role: e.Role, Action: e.Action, Resource: e.Resource, Source: "local", Deny: e.Deny, ExpiresAt: e.ExpiresAt})
	}
	return nil
}
func (a *control) editMatrix(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	var in struct {
		Edits  []editRule
		Digest string
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Edits) == 0 || len(in.Edits) > 100 {
		problem(w, 422, "Submit 1 to 100 changes")
		return
	}
	s, e := a.policy(r.Context(), g)
	if e != nil {
		problem(w, 503, "Directory unavailable")
		return
	}
	actor := Actor{g.Issuer, g.Subject}
	scope := Scope{g.Environment, g.Namespace, "directory", "edit"}
	now := time.Now().UTC()
	candidate := s
	candidate.LocalGrants = slices.Clone(s.LocalGrants)
	candidate.LocalMemberships = slices.Clone(s.LocalMemberships)
	for _, edit := range in.Edits {
		if candidate.edit(edit, now) != nil {
			_ = a.Record(r.Context(), AuditEvent{actor, scope, "deny", "invalid directory assignment", now})
			problem(w, 422, "Unknown principal, immutable group, expired assignment or unsupported capability")
			return
		}
	}
	type delta struct {
		Subject, Resource, Action string
		Before, After, Denied     bool
	}
	var impact []delta
	for id, u := range s.Identities {
		if u.Kind == "group" {
			continue
		}
		for _, cap := range s.Capabilities {
			before := s.rights(id, cap.Resource, cap.Action, now)
			after := candidate.rights(id, cap.Resource, cap.Action, now)
			if after.Allowed != before.Allowed || after.Denied != before.Denied || !reflect.DeepEqual(after.Paths, before.Paths) {
				if id == g.DirectoryID && after.Allowed && !before.Allowed {
					problem(w, 403, "Self-escalation denied")
					return
				}
				impact = append(impact, delta{id, cap.Resource, cap.Action, before.Allowed, after.Allowed, after.Denied})
			}
		}
	}
	sort.Slice(impact, func(i, j int) bool { return fmt.Sprint(impact[i]) < fmt.Sprint(impact[j]) })
	payload, _ := json.Marshal([]any{actor, s, in.Edits, impact})
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	if in.Digest == "" {
		if a.Record(r.Context(), AuditEvent{actor, scope, "preview", digest, now}) != nil {
			problem(w, 503, "Audit unavailable")
			return
		}
		respond(w, 200, map[string]any{"digest": digest, "impact": impact, "revision": s.Version})
		return
	}
	if in.Digest != digest {
		problem(w, 409, "Directory or effective access changed. Preview again.")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		problem(w, 503, "Policy store unavailable")
		return
	}
	defer tx.Rollback()
	body, _ := json.Marshal(localRules{candidate.LocalMemberships, candidate.LocalGrants})
	res, err := tx.ExecContext(r.Context(), `INSERT INTO local_rules VALUES(?,?,?,?) ON CONFLICT(environment,namespace) DO UPDATE SET version=excluded.version,body=excluded.body WHERE version=?`, g.Environment, g.Namespace, s.Version+1, body, s.Version)
	if err != nil {
		problem(w, 409, "Policy save failed")
		return
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		problem(w, 409, "Policy changed")
		return
	}
	event, _ := json.Marshal(AuditEvent{actor, scope, "applied", digest, now})
	if _, err = tx.Exec("INSERT INTO audit VALUES(?,?,?)", event, g.Environment, g.Namespace); err != nil || tx.Commit() != nil {
		problem(w, 503, "Policy audit unavailable")
		return
	}
	respond(w, 200, map[string]any{"revision": s.Version + 1, "impact": impact})
}
