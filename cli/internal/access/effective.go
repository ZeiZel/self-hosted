// Package access computes explainable permissions from directory assignments.
package access

import "time"

type PrincipalKind string

const (
	Human   PrincipalKind = "human"
	Service PrincipalKind = "service"
)

type Principal struct {
	ID   string
	Kind PrincipalKind
}
type Membership struct {
	Member, Group, Source string
	ExpiresAt             time.Time
}
type Grant struct {
	Subject, Role, Resource, Action, Source string
	Deny                                    bool
	ExpiresAt                               time.Time
}
type Capability struct{ Role, Resource, Action string }
type Path struct {
	Subjects    []string
	Memberships []Membership
	Grant       Grant
	Expired     bool
}
type Observation string

const (
	Unknown         Observation = "unknown"
	ObservedAllowed Observation = "allowed"
	ObservedDenied  Observation = "denied"
)

type Result struct {
	Principal        Principal
	Resource, Action string
	EvaluatedAt      time.Time
	Paths            []Path
	Allowed          bool
	Denied           bool
	Observed         Observation
	Difference       bool
}

// Evaluate retains every independent inheritance path. Explicit denials take
// precedence and unknown provider state is never treated as confirmation.
func Evaluate(principal Principal, resource, action string, memberships []Membership, grants []Grant, capabilities []Capability, observed Observation, now time.Time) Result {
	result := Result{Principal: principal, Resource: resource, Action: action, EvaluatedAt: now, Observed: observed}
	type node struct {
		id          string
		path        []string
		memberships []Membership
		expired     bool
	}
	queue := []node{{id: principal.ID, path: []string{principal.ID}}}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, grant := range grants {
			if grant.Subject != current.id || grant.Resource != resource || grant.Action != action {
				continue
			}
			supported := grant.Deny
			for _, capability := range capabilities {
				if capability.Role == grant.Role && capability.Resource == resource && capability.Action == action {
					supported = true
					break
				}
			}
			if !supported {
				continue
			}
			expired := current.expired || (!grant.ExpiresAt.IsZero() && !now.Before(grant.ExpiresAt))
			path := append([]string(nil), current.path...)
			result.Paths = append(result.Paths, Path{Subjects: path, Memberships: append([]Membership(nil), current.memberships...), Grant: grant, Expired: expired})
			if !expired {
				if grant.Deny {
					result.Denied = true
				} else {
					result.Allowed = true
				}
			}
		}
		for _, membership := range memberships {
			if membership.Member != current.id || membership.Group == "" {
				continue
			}
			cycle := false
			for _, id := range current.path {
				if id == membership.Group {
					cycle = true
					break
				}
			}
			if cycle {
				continue
			}
			path := append(append([]string(nil), current.path...), membership.Group)
			expired := current.expired || (!membership.ExpiresAt.IsZero() && !now.Before(membership.ExpiresAt))
			queue = append(queue, node{id: membership.Group, path: path, memberships: append(append([]Membership(nil), current.memberships...), membership), expired: expired})
		}
	}
	if result.Denied {
		result.Allowed = false
	}
	result.Difference = (observed == ObservedAllowed && !result.Allowed) || (observed == ObservedDenied && result.Allowed)
	return result
}
