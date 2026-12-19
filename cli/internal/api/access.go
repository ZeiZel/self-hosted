package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/access"
)

type DirectoryPolicy struct {
	Environment, Namespace string
	Snapshots              []string
	Local                  []DirectoryUser
	Memberships            []access.Membership
	Grants                 []access.Grant
	Capabilities           []access.Capability
}
type DirectoryUser struct {
	ID, Source, Kind, Mail, DisplayName, Department string
}
type directorySnapshot struct {
	Source      string
	CapturedAt  time.Time
	Identities  []DirectoryUser
	Memberships []access.Membership
}

func (a *control) accessView(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	var policy *DirectoryPolicy
	for i, p := range a.Directories {
		if p.Environment == g.Environment && p.Namespace == g.Namespace {
			if policy != nil {
				problem(w, 503, "Ambiguous directory scope")
				return
			}
			policy = &a.Directories[i]
		}
	}
	if policy == nil {
		problem(w, 503, "No directory for this scope")
		return
	}
	snapshots := map[string]time.Time{}
	members := append([]access.Membership{}, policy.Memberships...)
	identities := append([]DirectoryUser{}, policy.Local...)
	for _, file := range policy.Snapshots {
		var s directorySnapshot
		f, err := os.Open(file)
		if err != nil {
			problem(w, 503, "Snapshot unavailable")
			return
		}
		err = json.NewDecoder(io.LimitReader(f, 32<<20)).Decode(&s)
		_ = f.Close()
		if err != nil || s.Source == "" || s.CapturedAt.IsZero() || !snapshots[s.Source].IsZero() {
			problem(w, 503, "Invalid snapshot")
			return
		}
		snapshots[s.Source] = s.CapturedAt
		members = append(members, s.Memberships...)
		identities = append(identities, s.Identities...)
	}
	users, groups, services := []DirectoryUser{}, []DirectoryUser{}, []DirectoryUser{}
	byID := map[string]DirectoryUser{}
	for _, u := range identities {
		if u.ID == "" || byID[u.ID].ID != "" {
			problem(w, 503, "Directory identity conflict")
			return
		}
		byID[u.ID] = u
		switch u.Kind {
		case "group":
			groups = append(groups, u)
		case "service":
			services = append(services, u)
		case "user":
			users = append(users, u)
		default:
			problem(w, 503, "Unknown directory principal")
			return
		}
	}
	switch r.PathValue("view") {
	case "users":
		respond(w, 200, users)
	case "groups":
		respond(w, 200, map[string]any{"groups": groups, "memberships": members})
	case "directory":
		respond(w, 200, map[string]any{"readOnly": true, "lastSync": snapshots})
	case "roles":
		respond(w, 200, policy.Capabilities)
	case "matrix":
		respond(w, 200, policy.Grants)
	case "service-accounts":
		respond(w, 200, services)
	case "databases", "mcp":
		var grants []access.Grant
		for _, grant := range policy.Grants {
			if grant.Source == r.PathValue("view") {
				grants = append(grants, grant)
			}
		}
		respond(w, 200, grants)
	case "effective":
		q := r.URL.Query()
		user, ok := byID[q.Get("subject")]
		if !ok || user.Kind == "group" || q.Get("resource") == "" || q.Get("action") == "" {
			problem(w, 422, "Subject, resource and action required")
			return
		}
		kind := access.Human
		if user.Kind == "service" {
			kind = access.Service
		}
		result := access.Evaluate(access.Principal{ID: user.ID, Kind: kind}, q.Get("resource"), q.Get("action"), members, policy.Grants, policy.Capabilities, access.Unknown, time.Now().UTC())
		respond(w, 200, result)
	default:
		problem(w, 404, fmt.Sprintf("Unavailable access view %q", r.PathValue("view")))
	}
}
