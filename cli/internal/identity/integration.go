// Package identity describes application sign-in capabilities and policy.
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

type Integration struct {
	Application, Edition, Route, IdentityMiddleware string
	Method                                          Method
	NativeSSO, Provisioning, GroupMapping           bool
	SecondarySignIn                                 bool
	RevocationMethods                               []string
}
type Exception struct {
	Application, Route, Reason, ApprovedBy string
	ExpiresAt                              time.Time
}

// CheckMaximumSecurity rejects secondary sign-in unless a scoped exception is approved.
func CheckMaximumSecurity(i Integration, exceptions []Exception) error {
	if i.Application == "" || i.Route == "" || i.Method == "" {
		return fmt.Errorf("application, route and sign-in method are required")
	}
	switch i.Method {
	case OIDC, SAML, LDAP, TrustedHeaders, ForwardAuth, Local:
	default:
		return fmt.Errorf("unsupported sign-in method %q", i.Method)
	}
	if !i.GroupMapping {
		return fmt.Errorf("application %s route %s requires group mapping", i.Application, i.Route)
	}
	if len(i.RevocationMethods) == 0 {
		return fmt.Errorf("application %s route %s requires a revocation path", i.Application, i.Route)
	}
	for _, method := range i.RevocationMethods {
		if strings.TrimSpace(method) == "" {
			return fmt.Errorf("application %s route %s has an empty revocation path", i.Application, i.Route)
		}
	}
	if (i.Method == OIDC || i.Method == SAML || i.Method == LDAP) && !i.NativeSSO {
		return fmt.Errorf("application %s route %s requires native SSO for %s", i.Application, i.Route, i.Method)
	}
	if !i.SecondarySignIn && i.Method != Local {
		return nil
	}
	for _, e := range exceptions {
		if e.Application == i.Application && e.Route == i.Route && e.Reason != "" && e.ApprovedBy != "" && time.Now().Before(e.ExpiresAt) {
			return nil
		}
	}
	return fmt.Errorf("application %s route %s requires an approved secondary sign-in exception", i.Application, i.Route)
}
