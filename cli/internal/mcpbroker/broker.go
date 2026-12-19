// Package mcpbroker manages short-lived, identity-bound connector sessions.
package mcpbroker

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
	"os"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/identityverify"
	_ "modernc.org/sqlite"
)

type Identity struct {
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
}
type Grant struct {
	Identity   Identity `json:"identity"`
	Audience   string   `json:"audience"`
	Scopes     []string `json:"scopes"`
	MaxSeconds int      `json:"maxSeconds"`
}
type Broker struct {
	db     *sql.DB
	grants []Grant
}
type Session struct {
	Identity  Identity
	Audience  string
	Scopes    []string
	ExpiresAt time.Time
}

func Open(path string, grants []Grant) (*Broker, error) {
	if path == "" || len(grants) == 0 {
		return nil, errors.New("session database and grants are required")
	}
	seen := map[string]bool{}
	for _, g := range grants {
		key := g.Identity.Issuer + "\x00" + g.Identity.Subject + "\x00" + g.Audience
		if g.Identity.Issuer == "" || g.Identity.Subject == "" || g.Audience == "" || len(g.Scopes) == 0 || g.MaxSeconds <= 0 || g.MaxSeconds > 900 || seen[key] {
			return nil, errors.New("invalid session grant")
		}
		seen[key] = true
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS sessions (token_hash TEXT PRIMARY KEY,issuer TEXT NOT NULL,subject TEXT NOT NULL,audience TEXT NOT NULL,scopes TEXT NOT NULL,expires INTEGER NOT NULL,revoked INTEGER NOT NULL DEFAULT 0)`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Broker{db: db, grants: grants}, nil
}
func (b *Broker) Close() error { return b.db.Close() }
func includes(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
func digest(token string) string { s := sha256.Sum256([]byte(token)); return hex.EncodeToString(s[:]) }

// Issue requires an already authenticated issuer and subject, and grants only
// the requested subset of the configured audience's current permissions.
func (b *Broker) Issue(ctx context.Context, id Identity, audience string, scopes []string, ttl time.Duration) (string, Session, error) {
	if id.Issuer == "" || id.Subject == "" || len(scopes) == 0 || ttl <= 0 {
		return "", Session{}, errors.New("invalid session request")
	}
	var grant *Grant
	for i := range b.grants {
		g := &b.grants[i]
		if g.Identity == id && g.Audience == audience {
			grant = g
			break
		}
	}
	if grant == nil || ttl > time.Duration(grant.MaxSeconds)*time.Second {
		return "", Session{}, errors.New("session denied")
	}
	unique := map[string]bool{}
	for _, s := range scopes {
		if s == "" || unique[s] || !includes(grant.Scopes, s) || !identityverify.HasScope(ctx, id.Issuer, id.Subject, s) {
			return "", Session{}, errors.New("session scope denied")
		}
		unique[s] = true
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", Session{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	expiry := time.Now().UTC().Add(ttl).Truncate(time.Second)
	encoded, err := json.Marshal(scopes)
	if err != nil {
		return "", Session{}, err
	}
	_, err = b.db.ExecContext(ctx, `INSERT INTO sessions(token_hash,issuer,subject,audience,scopes,expires) VALUES(?,?,?,?,?,?)`, digest(token), id.Issuer, id.Subject, audience, string(encoded), expiry.Unix())
	if err != nil {
		return "", Session{}, err
	}
	return token, Session{Identity: id, Audience: audience, Scopes: append([]string(nil), scopes...), ExpiresAt: expiry}, nil
}

// Authorize rechecks the live grant on every call, so removed grants invalidate
// sessions without waiting for their stored expiration.
func (b *Broker) Authorize(ctx context.Context, token string, id Identity, audience, scope string) (Session, error) {
	if token == "" || id.Issuer == "" || id.Subject == "" || audience == "" || scope == "" || !identityverify.HasScope(ctx, id.Issuer, id.Subject, scope) {
		return Session{}, errors.New("unauthorized")
	}
	var issuer, subject, storedAudience, encoded string
	var expiry int64
	var revoked int
	err := b.db.QueryRowContext(ctx, `SELECT issuer,subject,audience,scopes,expires,revoked FROM sessions WHERE token_hash=?`, digest(token)).Scan(&issuer, &subject, &storedAudience, &encoded, &expiry, &revoked)
	if err != nil {
		return Session{}, errors.New("unauthorized")
	}
	if issuer != id.Issuer || subject != id.Subject || storedAudience != audience || revoked != 0 || time.Now().Unix() >= expiry {
		return Session{}, errors.New("unauthorized")
	}
	var scopes []string
	if err = json.Unmarshal([]byte(encoded), &scopes); err != nil || !includes(scopes, scope) {
		return Session{}, errors.New("unauthorized")
	}
	for _, g := range b.grants {
		if g.Identity == id && g.Audience == audience && includes(g.Scopes, scope) {
			return Session{Identity: id, Audience: audience, Scopes: scopes, ExpiresAt: time.Unix(expiry, 0).UTC()}, nil
		}
	}
	return Session{}, errors.New("unauthorized")
}
func (b *Broker) Revoke(ctx context.Context, token string, id Identity) error {
	principal, verified := identityverify.FromContext(ctx)
	if token == "" || !verified || principal.Issuer != id.Issuer || principal.Subject != id.Subject || id.Issuer == "" || id.Subject == "" {
		return errors.New("unauthorized")
	}
	res, err := b.db.ExecContext(ctx, `UPDATE sessions SET revoked=1 WHERE token_hash=? AND issuer=? AND subject=?`, digest(token), id.Issuer, id.Subject)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("session not found")
	}
	return nil
}
