package inventory

import (
	"fmt"
	"net"
	"regexp"
	"sort"
)

var safeHost = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)
var safeUser = regexp.MustCompile(`^[a-z_][a-z0-9_-]*[$]?$`)

func NormalizeRoles(roles []string) ([]string, error) {
	set := map[string]bool{}
	for _, r := range roles {
		switch r {
		case "master":
			r = "control"
		case "worker":
			r = "applications"
		}
		switch r {
		case "control", "applications", "databases", "storage", "ci", "observability", "gateway":
			set[r] = true
		default:
			return nil, fmt.Errorf("invalid node role %q", r)
		}
	}
	if len(set) == 0 {
		return nil, fmt.Errorf("at least one node role is required")
	}
	out := make([]string, 0, len(set))
	for r := range set {
		out = append(out, r)
	}
	sort.Strings(out)
	return out, nil
}
func ValidateMachine(label, address, user string, port int, roles []string) error {
	if !safeHost.MatchString(label) || (!safeHost.MatchString(address) && net.ParseIP(address) == nil) || !safeUser.MatchString(user) || port < 1 || port > 65535 {
		return fmt.Errorf("invalid machine label, address, SSH user or port")
	}
	_, e := NormalizeRoles(roles)
	return e
}
