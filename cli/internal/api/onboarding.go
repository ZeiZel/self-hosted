package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/telegram"
	"github.com/google/uuid"
)

type Notification struct{ Environment, Namespace, Instance, ChatID, TokenFile string }

// Notify only the configured owner. Do not copy free-form reasons or identities to chat.
func (a *control) notifyDecision(scope Scope, decision, id string) {
	for _, c := range a.Owners {
		if scope.Environment != c.Environment || scope.Namespace != c.Namespace || c.Instance != "" && scope.Instance != c.Instance {
			continue
		}
		go func() {
			status := "notification unavailable"
			if info, e := os.Lstat(c.TokenFile); e == nil && info.Mode().IsRegular() && info.Mode().Perm()&0077 == 0 && info.Size() < 1024 {
				raw, e := os.ReadFile(c.TokenFile)
				if e == nil && telegram.ValidToken(string(raw)) {
					bot := telegram.NewClient(strings.TrimSpace(string(raw)))
					if bot.SendText(c.ChatID, fmt.Sprintf("Selfhost access %s · %s", decision, id)) == nil {
						status = "owner notified"
					}
				}
			}
			_ = a.Record(context.Background(), AuditEvent{Actor{"selfhost", "notifications"}, scope, status, id, time.Now().UTC()})
		}()
	}
}

// Provision only identities already declared by the operator. Local access remains
// suspended until an administrator explicitly confirms every external receipt.
func (a *control) onboard(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	ctx := r.Context()
	var in struct {
		Issuer, Subject, Reason string
		Activate                bool
	}
	if !decode(w, r, &in) {
		return
	}
	target := Actor{in.Issuer, in.Subject}
	admin := Actor{g.Issuer, g.Subject}
	exists := false
	for _, u := range a.Grants {
		if u.Environment == g.Environment && u.Namespace == g.Namespace && target == (Actor{u.Issuer, u.Subject}) {
			exists = true
		}
	}
	if !exists || admin == target || len(strings.TrimSpace(in.Reason)) < 3 || len(in.Reason) > 300 {
		problem(w, 403, "Select a different declared principal and supply an audit reason")
		return
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		problem(w, 503, "Identity store unavailable")
		return
	}
	defer tx.Rollback()
	var pending int
	if tx.QueryRow("SELECT COUNT(*) FROM revocations WHERE issuer=? AND subject=? AND provider NOT LIKE 'onboard:%' AND status!='revoked'", in.Issuer, in.Subject).Scan(&pending) != nil || pending != 0 {
		problem(w, 409, "Resolve outstanding revocations first")
		return
	}
	id := actorID(target)
	action := "provision"
	if in.Activate {
		action = "activate"
	}
	var suspended int
	if tx.QueryRow("SELECT count(*) FROM suspensions WHERE actor=?", id).Scan(&suspended) != nil || suspended == 0 {
		problem(w, 409, "Account is not suspended")
		return
	}
	for _, c := range a.Revokers {
		if !c.Provision {
			continue
		}
		if in.Activate {
			var n int
			if tx.QueryRow("SELECT count(*) FROM revocations WHERE issuer=? AND subject=? AND provider=? AND status='confirmed'", in.Issuer, in.Subject, "onboard:"+c.Name).Scan(&n) != nil || n != 1 {
				problem(w, 409, "Provider confirmation missing")
				return
			}
		} else {
			if _, err = tx.Exec("INSERT OR IGNORE INTO revocations VALUES (?,?,?,?,?,?,'provisioning',0,0)", uuid.NewString(), "onboard:"+c.Name, in.Issuer, in.Subject, g.Environment, g.Namespace); err != nil {
				problem(w, 503, "Provisioning queue unavailable")
				return
			}
		}
	}
	if in.Activate {
		if _, err = tx.Exec("DELETE FROM suspensions WHERE actor=?", id); err == nil {
			_, err = tx.Exec("DELETE FROM revocations WHERE issuer=? AND subject=?", in.Issuer, in.Subject)
		}
	}
	event, _ := json.Marshal(AuditEvent{admin, Scope{g.Environment, g.Namespace, id, action}, "allow", in.Reason, time.Now().UTC()})
	if err == nil {
		_, err = tx.Exec("INSERT INTO audit VALUES(?,?,?)", event, g.Environment, g.Namespace)
	}
	if err != nil || tx.Commit() != nil {
		problem(w, 503, "Provisioning transaction unavailable")
		return
	}
	respond(w, 202, map[string]any{"action": action, "active": in.Activate})
}
