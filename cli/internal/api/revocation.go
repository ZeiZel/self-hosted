package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Revoker struct {
	Provision bool
	Name      string `json:"name"`
	Endpoint  string `json:"endpoint"`
	TokenFile string `json:"tokenFile"`
}
type Revocation struct {
	ID, Provider, Issuer, Subject, Environment, Namespace, Status string
	Attempts                                                      int
	Next                                                          int64
}

func (a *control) blocked(ctx context.Context, user Actor) bool {
	var n int
	e := a.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM suspensions WHERE actor=?", actorID(user)).Scan(&n)
	return e != nil || n != 0
}
func (a *control) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issuer, sub := r.Header.Values("X-Authentik-Issuer"), r.Header.Values("X-Authentik-Sub")
		if len(issuer) != 1 || len(sub) != 1 || issuer[0] == "" || sub[0] == "" {
			problem(w, 401, "Authentication required")
			return
		}
		actor := Actor{issuer[0], sub[0]}
		if a.blocked(r.Context(), actor) {
			problem(w, 403, "Access suspended")
			return
		}
		for _, g := range a.Grants {
			if g.Issuer != issuer[0] || g.Subject != sub[0] {
				continue
			}
			if _, err := a.db.ExecContext(r.Context(), `INSERT INTO session_activity VALUES(?,?,?,?) ON CONFLICT(actor) DO UPDATE SET environment=excluded.environment,namespace=excluded.namespace,last_seen=excluded.last_seen`, actorID(actor), g.Environment, g.Namespace, time.Now().Unix()); err != nil {
				problem(w, 503, "Session audit unavailable")
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		problem(w, 403, "Access denied")
	})
}
func (a *control) sessions(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	rows, e := a.db.QueryContext(r.Context(), `SELECT s.actor,s.last_seen,b.actor IS NOT NULL FROM session_activity s LEFT JOIN suspensions b ON s.actor=b.actor WHERE s.environment=? AND s.namespace=? ORDER BY s.last_seen DESC`, g.Environment, g.Namespace)
	if e != nil {
		problem(w, 503, "Session history unavailable")
		return
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var who string
		var ts int64
		var suspended bool
		var user Actor
		if rows.Scan(&who, &ts, &suspended) != nil || json.Unmarshal([]byte(who), &user) != nil {
			problem(w, 503, "Invalid session state")
			return
		}
		list = append(list, map[string]any{"issuer": user.Issuer, "subject": user.Subject, "lastSeen": time.Unix(ts, 0).UTC(), "suspended": suspended})
	}
	respond(w, 200, list)
}
func (a *control) offboard(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	ctx := r.Context()
	if r.Method == "GET" {
		rows, e := a.db.QueryContext(ctx, `SELECT id,provider,issuer,subject,status,attempts,next FROM revocations WHERE environment=? AND namespace=? ORDER BY rowid DESC`, g.Environment, g.Namespace)
		if e != nil {
			problem(w, 503, "Status unavailable")
			return
		}
		defer rows.Close()
		list := []Revocation{}
		for rows.Next() {
			item := Revocation{Environment: g.Environment, Namespace: g.Namespace}
			if rows.Scan(&item.ID, &item.Provider, &item.Issuer, &item.Subject, &item.Status, &item.Attempts, &item.Next) != nil {
				problem(w, 503, "Status unavailable")
				return
			}
			list = append(list, item)
		}
		respond(w, 200, list)
		return
	}
	var target Actor
	if !decode(w, r, &target) {
		return
	}
	operator := Actor{g.Issuer, g.Subject}
	found := false
	for _, user := range a.Grants {
		if user.Environment == g.Environment && user.Namespace == g.Namespace && target == (Actor{user.Issuer, user.Subject}) {
			found = true
		}
	}
	if !found || target == operator {
		problem(w, 403, "Subject outside scope or self-suspension")
		return
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		problem(w, 503, "Access store unavailable")
		return
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	id := actorID(target)
	if _, err = tx.Exec("INSERT OR IGNORE INTO suspensions VALUES(?,?)", id, now.Unix()); err != nil {
		problem(w, 503, "Cannot suspend account")
		return
	}
	if _, err = tx.Exec("UPDATE access_requests SET status='revoked' WHERE requester=? AND status IN ('pending','approved')", id); err != nil {
		problem(w, 503, "Cannot revoke temporary access")
		return
	}
	if _, err = tx.Exec("DELETE FROM revocations WHERE issuer=? AND subject=? AND provider LIKE 'onboard:%'", target.Issuer, target.Subject); err != nil {
		problem(w, 503, "Cannot cancel onboarding")
		return
	}
	for _, provider := range a.Revokers {
		if _, err = tx.Exec(`INSERT INTO revocations VALUES (?,?,?,?,?,?,'pending',0,0) ON CONFLICT(provider,issuer,subject) DO UPDATE SET id=excluded.id,status='pending',attempts=0,next=0`, uuid.NewString(), provider.Name, target.Issuer, target.Subject, g.Environment, g.Namespace); err != nil {
			problem(w, 503, "Cannot queue provider revocation")
			return
		}
	}
	event, _ := json.Marshal(AuditEvent{operator, Scope{g.Environment, g.Namespace, id, "offboard"}, "suspended", "temporary access revoked", now})
	if _, err = tx.Exec("INSERT INTO audit VALUES(?,?,?)", event, g.Environment, g.Namespace); err != nil || tx.Commit() != nil {
		problem(w, 503, "Suspension unavailable")
		return
	}
	respond(w, 202, map[string]any{"suspended": true, "providers": len(a.Revokers), "externalRevocationConfirmed": false})
}

// Each connector must acknowledge the original operation and exact identity.
// Never mark an unavailable provider as successfully revoked.
func (c Revoker) revoke(ctx context.Context, job Revocation) bool {
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	info, e := os.Lstat(c.TokenFile)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return false
	}
	token, e := os.ReadFile(c.TokenFile)
	if e != nil || len(bytes.TrimSpace(token)) == 0 {
		return false
	}
	action := "revoke"
	if strings.HasPrefix(job.Provider, "onboard:") {
		if !c.Provision {
			return false
		}
		action = "provision"
	}
	body, _ := json.Marshal(map[string]string{"operation": job.ID, "issuer": job.Issuer, "subject": job.Subject, "namespace": job.Namespace, "environment": job.Environment, "action": action})
	req, e := http.NewRequestWithContext(ctx, "POST", c.Endpoint, bytes.NewReader(body))
	if e != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", job.ID)
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	var ack struct {
		Operation, Issuer, Subject string
		Revoked, Provisioned       bool
	}
	return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&ack) == nil && ack.Operation == job.ID && ack.Issuer == job.Issuer && ack.Subject == job.Subject && (action == "revoke" && ack.Revoked || action == "provision" && ack.Provisioned)
}
func (a *control) retry(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		for _, c := range a.Revokers {
			var j Revocation
			now := time.Now().Unix()
			e := a.db.QueryRowContext(ctx, `UPDATE revocations SET attempts=attempts+1,next=? WHERE id=(SELECT id FROM revocations WHERE (provider=? OR provider=?) AND next<=? AND status NOT IN ('revoked','confirmed') ORDER BY next LIMIT 1) RETURNING id,provider,issuer,subject,environment,namespace,attempts`, now+60, c.Name, "onboard:"+c.Name, now).Scan(&j.ID, &j.Provider, &j.Issuer, &j.Subject, &j.Environment, &j.Namespace, &j.Attempts)
			if e != nil {
				continue
			}
			status := "incomplete"
			action := "revoke"
			if strings.HasPrefix(j.Provider, "onboard:") {
				action = "provision"
			}
			if c.revoke(ctx, j) {
				status = "revoked"
				if action == "provision" {
					status = "confirmed"
				}
			}
			next := now + min(3600, 10<<min(j.Attempts, 9))
			tx, e := a.db.BeginTx(ctx, nil)
			if e != nil {
				continue
			}
			_, e = tx.Exec("UPDATE revocations SET status=?,next=? WHERE id=?", status, next, j.ID)
			event, _ := json.Marshal(AuditEvent{Actor{"selfhost", "offboarding"}, Scope{j.Environment, j.Namespace, j.Subject, action}, status, fmt.Sprintf("%s %s", j.Provider, j.ID), time.Now().UTC()})
			if e == nil {
				_, e = tx.Exec("INSERT INTO audit VALUES(?,?,?)", event, j.Environment, j.Namespace)
			}
			if e != nil {
				tx.Rollback()
			} else {
				tx.Commit()
			}
		}
	}
}
