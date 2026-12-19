// Package identityverify verifies personal access tokens through an OAuth provider.
package identityverify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Config struct {
	IntrospectionURL string `json:"introspectionURL"`
	Issuer           string `json:"issuer"`
	Audience         string `json:"audience"`
	RequiredScope    string `json:"requiredScope"`
	ClientID         string `json:"clientID"`
	ClientSecretEnv  string `json:"clientSecretEnv"`
}
type principalKey struct{}
type Principal struct {
	Issuer  string
	Subject string
	Scopes  []string
}

func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}
func HasScope(ctx context.Context, issuer, subject, scope string) bool {
	p, ok := FromContext(ctx)
	return ok && p.Issuer == issuer && p.Subject == subject && contains(p.Scopes, scope)
}

type Verifier struct {
	config Config
	client *http.Client
}

func New(c Config) (*Verifier, error) {
	u, e := url.Parse(c.IntrospectionURL)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || c.Issuer == "" || c.Audience == "" || c.RequiredScope == "" || c.ClientID == "" || c.ClientSecretEnv == "" || os.Getenv(c.ClientSecretEnv) == "" {
		return nil, fmt.Errorf("OAuth introspection configuration is incomplete")
	}
	return &Verifier{config: c, client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (v *Verifier) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := r.Header.Values("Authorization")
		if len(headers) != 1 || !strings.HasPrefix(headers[0], "Bearer ") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		token := strings.TrimPrefix(headers[0], "Bearer ")
		if token == "" || strings.ContainsAny(token, " \t\r\n") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		form := url.Values{"token": {token}, "token_type_hint": {"access_token"}}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, v.config.IntrospectionURL, strings.NewReader(form.Encode()))
		if err != nil {
			http.Error(w, "identity provider unavailable", 503)
			return
		}
		secret := os.Getenv(v.config.ClientSecretEnv)
		if secret == "" {
			http.Error(w, "identity provider unavailable", 503)
			return
		}
		req.SetBasicAuth(v.config.ClientID, secret)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		res, err := v.client.Do(req)
		if err != nil {
			http.Error(w, "identity provider unavailable", 503)
			return
		}
		defer res.Body.Close()
		body, err := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
		if err != nil || len(body) > 1<<20 || res.StatusCode != 200 {
			http.Error(w, "identity provider unavailable", 503)
			return
		}
		var claims struct {
			Active     bool            `json:"active"`
			Issuer     string          `json:"iss"`
			Subject    string          `json:"sub"`
			Audience   json.RawMessage `json:"aud"`
			Expiration int64           `json:"exp"`
			Scope      string          `json:"scope"`
		}
		if json.Unmarshal(body, &claims) != nil || !claims.Active || claims.Issuer != v.config.Issuer || claims.Subject == "" || claims.Expiration <= time.Now().Unix() {
			http.Error(w, "unauthorized", 401)
			return
		}
		var audience []string
		var single string
		if json.Unmarshal(claims.Audience, &single) == nil {
			audience = []string{single}
		} else if json.Unmarshal(claims.Audience, &audience) != nil {
			http.Error(w, "unauthorized", 401)
			return
		}
		if !contains(audience, v.config.Audience) || !contains(strings.Fields(claims.Scope), v.config.RequiredScope) {
			http.Error(w, "forbidden", 403)
			return
		}
		clone := r.Clone(context.WithValue(r.Context(), principalKey{}, Principal{Issuer: claims.Issuer, Subject: claims.Subject, Scopes: strings.Fields(claims.Scope)}))
		clone.Header = r.Header.Clone()
		clone.Header.Del("Authorization")
		clone.Header.Del("X-Authentik-Issuer")
		clone.Header.Del("X-Authentik-Sub")
		clone.Header.Set("X-Authentik-Issuer", claims.Issuer)
		clone.Header.Set("X-Authentik-Sub", claims.Subject)
		next.ServeHTTP(w, clone)
	})
}
func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
