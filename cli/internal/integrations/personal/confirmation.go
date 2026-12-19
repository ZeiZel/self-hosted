package personal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/mcpbroker"
)

type workflowAction struct {
	Resource string          `json:"resource"`
	Payload  json.RawMessage `json:"payload"`
}

func actionDigest(action workflowAction, endpoint string) (string, error) {
	if !segment.MatchString(action.Resource) || len(action.Payload) == 0 || !json.Valid(action.Payload) || action.Payload[0] != '{' {
		return "", errors.New("invalid workflow action")
	}
	data, e := json.Marshal(struct {
		Endpoint string         `json:"endpoint"`
		Action   workflowAction `json:"action"`
	}{endpoint, action})
	if e != nil {
		return "", e
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
func sessionHash(token string) string {
	s := sha256.Sum256([]byte(token))
	return hex.EncodeToString(s[:])
}
func (s *Server) confirm(w http.ResponseWriter, r *http.Request, id mcpbroker.Identity, session string) {
	if _, err := s.broker.Authorize(r.Context(), session, id, s.config.Audience, "n8n:approve"); err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	if _, err := s.broker.Authorize(r.Context(), session, id, s.config.Audience, "n8n:execute"); err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	var action workflowAction
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if dec.Decode(&action) != nil {
		http.Error(w, "invalid action", 400)
		return
	}
	c := s.workflowConnection(id, action.Resource)
	if c == nil {
		http.Error(w, "forbidden", 403)
		return
	}
	digest, err := actionDigest(action, c.BaseURL)
	if err != nil {
		http.Error(w, "invalid action", 400)
		return
	}
	if _, err = s.oauth.Token(r.Context(), id.Issuer, id.Subject, c.CredentialAudience, c.CredentialTarget, c.ProviderSubject); err != nil {
		http.Error(w, "connector unavailable", 503)
		return
	}
	random := make([]byte, 32)
	if _, err = rand.Read(random); err != nil {
		http.Error(w, "unavailable", 503)
		return
	}
	nonce := base64.RawURLEncoding.EncodeToString(random)
	expires := time.Now().UTC().Add(2 * time.Minute).Truncate(time.Second)
	_, err = s.approvals.ExecContext(r.Context(), `INSERT INTO approvals(token_hash,issuer,subject,session_hash,action_hash,expires,used) VALUES(?,?,?,?,?,?,0)`, sessionHash(nonce), id.Issuer, id.Subject, sessionHash(session), digest, expires.Unix())
	if err != nil {
		http.Error(w, "unavailable", 503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"confirmation": nonce, "expiresAt": expires})
}
func (s *Server) consume(ctx context.Context, id mcpbroker.Identity, session, confirmation string, action workflowAction, endpoint string) error {
	if confirmation == "" {
		return errors.New("confirmation required")
	}
	hash, err := actionDigest(action, endpoint)
	if err != nil {
		return err
	}
	res, err := s.approvals.ExecContext(ctx, `UPDATE approvals SET used=1 WHERE token_hash=? AND issuer=? AND subject=? AND session_hash=? AND action_hash=? AND expires>? AND used=0`, sessionHash(confirmation), id.Issuer, id.Subject, sessionHash(session), hash, time.Now().Unix())
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("confirmation unavailable")
	}
	return nil
}
func (s *Server) workflowConnection(id mcpbroker.Identity, workflow string) *Connection {
	for i := range s.config.Connections {
		c := &s.config.Connections[i]
		if c.Identity == id && c.Service == "n8n" && c.AllowWorkflowExecution && allowed(c.Allowed, workflow) && allowed(c.Executable, workflow) {
			return c
		}
	}
	return nil
}
