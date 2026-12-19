package api

import (
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/access"
)

type DirectoryPolicy struct {
	AD                     *DirectoryConnection
	Confirmed              []ConfirmedRight
	Environment, Namespace string
	Snapshots              []string
	Local                  []DirectoryUser
	Memberships            []access.Membership
	Grants                 []access.Grant
	Capabilities           []access.Capability
}
type DirectoryUser struct {
	MFA                                             *bool
	ID, Source, Kind, Mail, DisplayName, Department string
}
type directorySnapshot struct {
	Source      string
	CapturedAt  time.Time
	Identities  []DirectoryUser
	Memberships []access.Membership
}

func (a *control) accessView(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	policy, e := a.policy(r.Context(), g)
	if e != nil {
		problem(w, 503, "Directory unavailable")
		return
	}
	snapshots := policy.Sources
	members := slices.Concat(policy.Memberships, policy.LocalMemberships)
	byID := policy.Identities
	query := strings.ToLower(r.URL.Query().Get("q"))
	identities := []DirectoryUser{}
	for _, u := range byID {
		if strings.Contains(strings.ToLower(strings.Join([]string{u.DisplayName, u.Mail, u.ID, u.Department}, " ")), query) {
			identities = append(identities, u)
		}
	}
	sort.Slice(identities, func(i, j int) bool { return identities[i].ID < identities[j].ID })
	users, groups, services := []DirectoryUser{}, []DirectoryUser{}, []DirectoryUser{}
	for _, u := range identities {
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
		status := map[string]any{"mode": "local", "readOnly": true, "lastSync": snapshots}
		if c := policy.AD; c != nil {
			status["mode"] = "active-directory"
			if len(policy.Local) > 0 {
				status["mode"] = "hybrid"
			}
			status["readOnly"] = !c.Connector.WritesEnabled
			status["ous"] = c.Connector.AllowedOUs
			status["groups"] = c.Connector.AllowedGroups
			status["intervalSeconds"] = c.IntervalSeconds
		}
		respond(w, 200, status)
	case "roles":
		respond(w, 200, policy.Capabilities)
	case "matrix":
		respond(w, 200, slices.Concat(policy.Grants, policy.LocalGrants))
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
		result := policy.rights(user.ID, q.Get("resource"), q.Get("action"), time.Now().UTC())
		respond(w, 200, result)
	default:
		problem(w, 404, fmt.Sprintf("Unavailable access view %q", r.PathValue("view")))
	}
}
