package identity

import (
	"fmt"
	"strings"
	"time"
)

type Method string

const (
	OIDC           Method = "oidc"
	SAML           Method = "saml"
	LDAP           Method = "ldap"
	TrustedHeaders Method = "trusted_headers"
	ForwardAuth    Method = "forward_auth"
	Local          Method = "local"
)

type Subject struct{ Issuer, Subject string }

func (s Subject) Validate() error {
	if s.Issuer == "" || s.Subject == "" {
		return fmt.Errorf("issuer and subject are required")
	}
	return nil
}

// Client records whether a class of client is covered by the route. An excluded
// client is unavailable; an Authentik browser session is not native client SSO.
type Client struct {
	Kind, Status, LoginMethod, GroupMapping, Revocation, Reason string
}
type Integration struct {
	Application, Edition, Route, IdentityMiddleware string
	Method                                          Method
	NativeSSO, Provisioning, GroupMapping           bool
	SecondarySignIn                                 bool
	RevocationMethods                               []string
	Clients                                         []Client
}
type Exception struct {
	Application, Route, Reason, ApprovedBy string
	ExpiresAt                              time.Time
}

func CheckMaximumSecurity(i Integration, exceptions []Exception) error {
	if strings.TrimSpace(i.Application) == "" || strings.TrimSpace(i.Route) == "" || i.Method == "" {
		return fmt.Errorf("application, route and sign-in method are required")
	}
	// Native endpoints cannot yet be attested by the rendered-manifest gate.
	// Requiring the gateway prevents a policy declaration becoming a bypass.
	if i.Method != ForwardAuth || strings.TrimSpace(i.IdentityMiddleware) == "" {
		return fmt.Errorf("route %s requires the managed browser gateway; native client routes are unsupported", i.Route)
	}
	if !i.GroupMapping || len(i.RevocationMethods) == 0 {
		return fmt.Errorf("route %s requires group mapping and a revocation path", i.Route)
	}
	for _, method := range i.RevocationMethods {
		if strings.TrimSpace(method) == "" {
			return fmt.Errorf("route %s has an empty revocation path", i.Route)
		}
	}
	required := map[string]bool{"browser": false, "native": false, "mail": false, "dav": false, "sync": false, "api": false, "webhook": false, "publishing": false}
	for _, c := range i.Clients {
		seen, ok := required[c.Kind]
		if !ok || seen {
			return fmt.Errorf("unknown or duplicate client class %q", c.Kind)
		}
		required[c.Kind] = true
		switch c.Status {
		case "excluded":
			if strings.TrimSpace(c.Reason) == "" {
				return fmt.Errorf("excluded client %s requires a reason", c.Kind)
			}
			if c.Kind == "browser" {
				return fmt.Errorf("browser route cannot be excluded")
			}
		case "supported":
			if c.Kind != "browser" || c.LoginMethod != "authentik_forward_auth" {
				return fmt.Errorf("client %s is unsupported by the browser gateway", c.Kind)
			}
			if strings.TrimSpace(c.GroupMapping) == "" || strings.TrimSpace(c.Revocation) == "" {
				return fmt.Errorf("client %s requires group mapping and revocation", c.Kind)
			}
		default:
			return fmt.Errorf("client %s must be supported or excluded", c.Kind)
		}
	}
	for kind, seen := range required {
		if !seen {
			return fmt.Errorf("route %s has no %s client decision", i.Route, kind)
		}
	}
	if !i.SecondarySignIn {
		return nil
	}
	for _, e := range exceptions {
		if e.Application == i.Application && e.Route == i.Route && strings.TrimSpace(e.Reason) != "" && strings.TrimSpace(e.ApprovedBy) != "" && time.Now().Before(e.ExpiresAt) {
			return nil
		}
	}
	return fmt.Errorf("application %s route %s requires an approved secondary sign-in exception", i.Application, i.Route)
}
