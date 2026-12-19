// Package oauthdelegate performs personal OAuth code and refresh exchanges.
package oauthdelegate

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/delegation"
	_ "modernc.org/sqlite"
)

type Provider struct {
	Target           string   `json:"target"`
	Audience         string   `json:"audience"`
	AuthorizationURL string   `json:"authorizationURL"`
	TokenURL         string   `json:"tokenURL"`
	UserInfoURL      string   `json:"userInfoURL"`
	RevocationURL    string   `json:"revocationURL"`
	RedirectURL      string   `json:"redirectURL"`
	ClientID         string   `json:"clientID"`
	ClientSecretFile string   `json:"clientSecretFile"`
	Scopes           []string `json:"scopes"`
}
type Manager struct {
	vault     *delegation.Vault
	db        *sql.DB
	providers map[string]Provider
	client    *http.Client
	mu        sync.Mutex
}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func validURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}
func key(target, audience string) string { return target + "\x00" + audience }
func Open(v *delegation.Vault, database string, providers []Provider) (*Manager, error) {
	if v == nil || database == "" || len(providers) == 0 {
		return nil, errors.New("OAuth providers required")
	}
	p := map[string]Provider{}
	for _, provider := range providers {
		if !namePattern.MatchString(provider.Target) || provider.Audience == "" || !validURL(provider.AuthorizationURL) || !validURL(provider.TokenURL) || !validURL(provider.UserInfoURL) || !validURL(provider.RevocationURL) || !validURL(provider.RedirectURL) || provider.ClientID == "" || provider.ClientSecretFile == "" || len(provider.Scopes) == 0 {
			return nil, errors.New("invalid OAuth provider")
		}
		for _, scope := range provider.Scopes {
			if scope == "" || strings.ContainsAny(scope, " \t\r\n") {
				return nil, errors.New("invalid OAuth scope")
			}
		}
		hasOpenID := false
		for _, scope := range provider.Scopes {
			if scope == "openid" {
				hasOpenID = true
			}
		}
		if !hasOpenID {
			return nil, errors.New("OpenID scope required to verify delegated subject")
		}
		if _, ok := p[key(provider.Target, provider.Audience)]; ok {
			return nil, errors.New("duplicate OAuth provider")
		}
		p[key(provider.Target, provider.Audience)] = provider
	}
	db, e := sql.Open("sqlite", database)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`CREATE TABLE IF NOT EXISTS oauth_states (state_hash TEXT PRIMARY KEY,issuer TEXT NOT NULL,subject TEXT NOT NULL,audience TEXT NOT NULL,session_audience TEXT NOT NULL,target TEXT NOT NULL,session_hash TEXT NOT NULL,expires INTEGER NOT NULL,used INTEGER NOT NULL DEFAULT 0); CREATE TABLE IF NOT EXISTS oauth_refresh_locks (issuer TEXT NOT NULL,subject TEXT NOT NULL,target TEXT NOT NULL,owner TEXT NOT NULL,expires INTEGER NOT NULL,PRIMARY KEY(issuer,subject,target))`)
	if e != nil {
		db.Close()
		return nil, e
	}
	return &Manager{vault: v, db: db, providers: p, client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (m *Manager) Close() error { return m.db.Close() }
func randomString() (string, error) {
	b := make([]byte, 32)
	_, e := rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b), e
}
func hash(s string) string { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }
func (m *Manager) Start(ctx context.Context, issuer, subject, sessionAudience, audience, target, providerSubject, session string) (string, error) {
	p, ok := m.providers[key(target, audience)]
	if !ok || issuer == "" || subject == "" || providerSubject == "" || session == "" || sessionAudience == "" {
		return "", errors.New("delegation denied")
	}
	state, e := randomString()
	if e != nil {
		return "", e
	}
	verifier, e := randomString()
	if e != nil {
		return "", e
	}
	record, version, e := m.vault.Read(ctx, issuer, subject, target)
	if errors.Is(e, delegation.ErrNotFound) {
		version = 0
	} else if e != nil {
		return "", e
	} else if record.Issuer != issuer || record.Subject != subject || record.Audience != audience || record.ProviderSubject != providerSubject {
		return "", errors.New("credential identity conflict")
	}
	expiry := time.Now().UTC().Add(5 * time.Minute).Truncate(time.Second)
	pending := delegation.Pending{Issuer: issuer, Subject: subject, Audience: audience, StateHash: hash(state), Verifier: verifier, ExpiresAt: expiry.Format(time.RFC3339), RecordVersion: version, SessionHash: hash(session), ProviderSubject: providerSubject}
	if e = m.vault.WritePending(ctx, issuer, subject, target, pending); e != nil {
		return "", e
	}
	_, e = m.db.ExecContext(ctx, `INSERT INTO oauth_states(state_hash,issuer,subject,audience,session_audience,target,session_hash,expires) VALUES(?,?,?,?,?,?,?,?)`, hash(state), issuer, subject, audience, sessionAudience, target, hash(session), expiry.Unix())
	if e != nil {
		return "", e
	}
	challenge := sha256.Sum256([]byte(verifier))
	u, _ := url.Parse(p.AuthorizationURL)
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", p.ClientID)
	q.Set("redirect_uri", p.RedirectURL)
	q.Set("scope", strings.Join(p.Scopes, " "))
	q.Set("state", state)
	q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(challenge[:]))
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String(), nil
}
func secret(path string) (string, error) {
	st, e := os.Stat(path)
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return "", errors.New("OAuth client secret unavailable")
	}
	b, e := os.ReadFile(path)
	if e != nil || len(b) == 0 || len(b) > 8192 {
		return "", errors.New("OAuth client secret unavailable")
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return "", errors.New("OAuth client secret unavailable")
	}
	return v, nil
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

func (m *Manager) exchange(ctx context.Context, p Provider, form url.Values, expected string) (tokenResponse, error) {
	var out tokenResponse
	clientSecret, e := secret(p.ClientSecretFile)
	if e != nil {
		return out, e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	if e != nil {
		return out, e
	}
	req.SetBasicAuth(p.ClientID, clientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, e := m.client.Do(req)
	if e != nil {
		return out, errors.New("OAuth provider unavailable")
	}
	defer res.Body.Close()
	body, e := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if e != nil || len(body) > 1<<20 || res.StatusCode != 200 || json.Unmarshal(body, &out) != nil || out.AccessToken == "" || !strings.EqualFold(out.TokenType, "bearer") || out.ExpiresIn <= 0 || out.ExpiresIn > 86400 {
		return tokenResponse{}, errors.New("OAuth exchange failed")
	}
	req, e = http.NewRequestWithContext(ctx, http.MethodGet, p.UserInfoURL, nil)
	if e != nil {
		return tokenResponse{}, e
	}
	req.Header.Set("Authorization", "Bearer "+out.AccessToken)
	req.Header.Set("Accept", "application/json")
	identity, e := m.client.Do(req)
	if e != nil {
		return tokenResponse{}, errors.New("OAuth identity unavailable")
	}
	defer identity.Body.Close()
	body, e = io.ReadAll(io.LimitReader(identity.Body, (1<<20)+1))
	var claims struct {
		Subject string `json:"sub"`
	}
	if e != nil || len(body) > 1<<20 || identity.StatusCode != 200 || json.Unmarshal(body, &claims) != nil || claims.Subject != expected {
		return tokenResponse{}, errors.New("delegated identity mismatch")
	}
	return out, nil
}
func (m *Manager) Complete(ctx context.Context, issuer, subject, sessionAudience, audience, target, providerSubject, session, state, code string) error {
	p, ok := m.providers[key(target, audience)]
	if !ok || state == "" || code == "" || session == "" || providerSubject == "" {
		return errors.New("delegation denied")
	}
	res, e := m.db.ExecContext(ctx, `UPDATE oauth_states SET used=1 WHERE state_hash=? AND issuer=? AND subject=? AND audience=? AND session_audience=? AND target=? AND session_hash=? AND expires>? AND used=0`, hash(state), issuer, subject, audience, sessionAudience, target, hash(session), time.Now().Unix())
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e != nil || n != 1 {
		return errors.New("authorization state invalid")
	}
	pending, e := m.vault.ReadPending(ctx, issuer, subject, target)
	if e != nil {
		return e
	}
	expiry, e := time.Parse(time.RFC3339, pending.ExpiresAt)
	if e != nil || !time.Now().Before(expiry) || pending.Issuer != issuer || pending.Subject != subject || pending.Audience != audience || pending.StateHash != hash(state) || pending.SessionHash != hash(session) || pending.ProviderSubject != providerSubject || pending.Verifier == "" {
		return errors.New("authorization state invalid")
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {p.RedirectURL}, "code_verifier": {pending.Verifier}}
	out, e := m.exchange(ctx, p, form, providerSubject)
	if e != nil {
		return e
	}
	record := delegation.Record{Issuer: issuer, Subject: subject, Audience: audience, ProviderSubject: providerSubject, AccessToken: out.AccessToken, RefreshToken: out.RefreshToken, ExpiresAt: time.Now().UTC().Add(time.Duration(out.ExpiresIn) * time.Second).Format(time.RFC3339)}
	if e = m.vault.Write(ctx, issuer, subject, target, record, pending.RecordVersion); e != nil {
		return e
	}
	_ = m.vault.ClearPending(ctx, issuer, subject, target)
	return nil
}
func (m *Manager) Token(ctx context.Context, issuer, subject, audience, target, providerSubject string) (string, error) {
	p, ok := m.providers[key(target, audience)]
	if !ok || providerSubject == "" {
		return "", errors.New("delegation unavailable")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	owner, e := randomString()
	if e != nil {
		return "", e
	}
	now := time.Now().Unix()
	result, e := m.db.ExecContext(ctx, `INSERT INTO oauth_refresh_locks(issuer,subject,target,owner,expires) VALUES(?,?,?,?,?) ON CONFLICT(issuer,subject,target) DO UPDATE SET owner=excluded.owner,expires=excluded.expires WHERE expires<?`, issuer, subject, target, owner, now+120, now)
	if e != nil {
		return "", errors.New("delegation temporarily unavailable")
	}
	count, e := result.RowsAffected()
	if e != nil || count != 1 {
		return "", errors.New("delegation temporarily unavailable")
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = m.db.ExecContext(releaseCtx, `DELETE FROM oauth_refresh_locks WHERE issuer=? AND subject=? AND target=? AND owner=?`, issuer, subject, target, owner)
	}()
	record, version, e := m.vault.Read(ctx, issuer, subject, target)
	if e != nil {
		return "", e
	}
	expiry, e := time.Parse(time.RFC3339, record.ExpiresAt)
	if e != nil || record.Issuer != issuer || record.Subject != subject || record.Audience != audience || record.ProviderSubject != providerSubject || record.Revoked {
		return "", errors.New("delegation unavailable")
	}
	if time.Now().Add(30*time.Second).Before(expiry) && record.AccessToken != "" {
		return record.AccessToken, nil
	}
	if record.RefreshToken == "" {
		return "", errors.New("delegation expired")
	}
	out, e := m.exchange(ctx, p, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {record.RefreshToken}}, providerSubject)
	if e != nil {
		return "", e
	}
	record.AccessToken = out.AccessToken
	if out.RefreshToken != "" {
		record.RefreshToken = out.RefreshToken
	}
	record.ExpiresAt = time.Now().UTC().Add(time.Duration(out.ExpiresIn) * time.Second).Format(time.RFC3339)
	if e = m.vault.Write(ctx, issuer, subject, target, record, version); e != nil {
		return "", fmt.Errorf("delegation update failed")
	}
	return record.AccessToken, nil
}
func (m *Manager) Lookup(ctx context.Context, issuer, subject, session, state string) (string, string, string, error) {
	if issuer == "" || subject == "" || session == "" || state == "" {
		return "", "", "", errors.New("authorization state invalid")
	}
	var audience, sessionAudience, target string
	err := m.db.QueryRowContext(ctx, `SELECT audience,session_audience,target FROM oauth_states WHERE state_hash=? AND issuer=? AND subject=? AND session_hash=? AND expires>? AND used=0`, hash(state), issuer, subject, hash(session), time.Now().Unix()).Scan(&audience, &sessionAudience, &target)
	if err != nil {
		return "", "", "", errors.New("authorization state invalid")
	}
	return sessionAudience, audience, target, nil
}

// Revoke disables local use before requesting provider-side OAuth revocation.
// A failed provider call leaves the record revoked and can be retried safely.
func (m *Manager) Revoke(ctx context.Context, issuer, subject, audience, target, providerSubject string) error {
	p, ok := m.providers[key(target, audience)]
	if !ok {
		return errors.New("delegation unavailable")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	record, version, e := m.vault.Read(ctx, issuer, subject, target)
	if e != nil {
		return e
	}
	if record.Issuer != issuer || record.Subject != subject || record.Audience != audience || record.ProviderSubject != providerSubject {
		return errors.New("delegation unavailable")
	}
	if !record.Revoked {
		record.Revoked = true
		if e = m.vault.Write(ctx, issuer, subject, target, record, version); e != nil {
			return e
		}
		version++
	}
	token := record.RefreshToken
	if token == "" {
		token = record.AccessToken
	}
	if token != "" {
		clientSecret, e := secret(p.ClientSecretFile)
		if e != nil {
			return e
		}
		form := url.Values{"token": {token}}
		req, e := http.NewRequestWithContext(ctx, http.MethodPost, p.RevocationURL, strings.NewReader(form.Encode()))
		if e != nil {
			return e
		}
		req.SetBasicAuth(p.ClientID, clientSecret)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res, e := m.client.Do(req)
		if e != nil {
			return errors.New("provider revocation pending")
		}
		io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return errors.New("provider revocation pending")
		}
	}
	record.AccessToken = ""
	record.RefreshToken = ""
	return m.vault.Write(ctx, issuer, subject, target, record, version)
}
