package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/ZeiZel/self-hosted/cli/internal/access"
)

// The first connector grants scoped restart permission. The expiry is checked
// on every decision including execution, even when the API was offline at expiry.
func actorID(user Actor) string {
	b, _ := json.Marshal(user)
	return string(b)
}
func (a *control) activeGrant(ctx context.Context, user Actor, scope Scope) bool {
	var count int
	err := a.db.QueryRowContext(ctx, `SELECT count(*) FROM access_requests
 WHERE resource=? AND role=? AND requester=? AND status='approved' AND expires_at>?`,
		scope.Instance, "instances:"+scope.Action, actorID(user), time.Now().Unix()).Scan(&count)
	return err == nil && count > 0
}
func (a *control) requests(w http.ResponseWriter, r *http.Request, g SessionGrant) {
	actor := Actor{g.Issuer, g.Subject}
	ctx := r.Context()
	list, err := a.scoped(g)
	if err != nil {
		problem(w, 503, "Scope unavailable")
		return
	}
	visible := map[string]bool{}
	for _, i := range list {
		if i.Enabled {
			visible[instanceID(i)] = true
		}
	}
	now := time.Now().UTC()
	if r.Method == "GET" {
		rows, err := a.db.QueryContext(ctx, `SELECT id,requester,resource,role,reason,approver,status,expires_at FROM access_requests ORDER BY rowid DESC`)
		if err != nil {
			problem(w, 503, "Requests unavailable")
			return
		}
		defer rows.Close()
		items := []access.TemporaryRequest{}
		for rows.Next() {
			var item access.TemporaryRequest
			var expires int64
			if rows.Scan(&item.ID, &item.Requester, &item.Resource, &item.Role, &item.Reason, &item.Approver, &item.Status, &expires) != nil {
				problem(w, 503, "Request unavailable")
				return
			}
			if !visible[item.Resource] {
				continue
			}
			item.ExpiresAt = time.Unix(expires, 0).UTC()
			if !now.Before(item.ExpiresAt) && item.Status != "revoked" {
				item.Status = "expired"
			}
			items = append(items, item)
			if len(items) >= 100 {
				break
			}
		}
		if rows.Err() != nil {
			problem(w, 503, "Requests unavailable")
			return
		}
		respond(w, 200, items)
		return
	}
	store, err := access.OpenTemporaryStore(a.Database)
	if err != nil {
		problem(w, 503, "Temporary access store unavailable")
		return
	}
	defer store.Close()
	action := r.PathValue("decision")
	id := r.PathValue("id")
	var item access.TemporaryRequest
	if id == "" {
		var in struct {
			Resource, Role, Reason string
			TTL                    int
		}
		if !decode(w, r, &in) {
			return
		}
		if !visible[in.Resource] || in.Role != "instances:restart" || len(in.Reason) < 3 || len(in.Reason) > 500 || in.TTL < 60 || in.TTL > 7200 {
			problem(w, 422, "Invalid resource, role, reason or duration")
			return
		}
		item = access.TemporaryRequest{Requester: actorID(actor), Resource: in.Resource, Role: in.Role, Reason: in.Reason, ExpiresAt: now.Add(time.Duration(in.TTL) * time.Second)}
		action = "request"
	} else {
		err = a.db.QueryRowContext(ctx, "SELECT resource,role FROM access_requests WHERE id=?", id).Scan(&item.Resource, &item.Role)
		if err != nil || !visible[item.Resource] || item.Role != "instances:restart" {
			problem(w, 404, "Request unavailable")
			return
		}
	}
	scope := Scope{g.Environment, g.Namespace, item.Resource, item.Role}
	if err = a.Record(ctx, AuditEvent{actor, scope, "attempt", action + " " + id, now}); err != nil {
		problem(w, 503, "Audit unavailable")
		return
	}
	switch action {
	case "request":
		if id != "" {
			problem(w, 400, "Invalid action")
			return
		}
		item, err = store.Create(ctx, item, now)
		id = item.ID
	case "approve":
		err = store.Approve(ctx, id, actorID(actor), now)
	case "revoke":
		res, e := a.db.ExecContext(ctx, "UPDATE access_requests SET status='revoked' WHERE id=? AND status IN ('pending','approved')", id)
		if e != nil {
			problem(w, 503, "Revocation unavailable")
			return
		}
		if n, e := res.RowsAffected(); e != nil || n != 1 {
			problem(w, 409, "Request is inactive")
			return
		}
	default:
		problem(w, 400, "Invalid action")
		return
	}
	if err != nil {
		problem(w, 409, "Decision rejected")
		return
	}
	if a.Record(ctx, AuditEvent{actor, scope, action, id, now}) != nil {
		problem(w, 503, "Decision recorded, audit unavailable")
		return
	}
	a.notifyDecision(scope, action, id)
	respond(w, 200, map[string]string{"id": id, "action": action})
}
func (a *control) mountTemporary(register func(string, string, route)) error {
	s, err := access.OpenTemporaryStore(a.Database)
	if err != nil {
		return err
	}
	defer s.Close()
	register("GET /api/v1/access/requests", "access:read", a.requests)
	register("POST /api/v1/access/requests", "access:request", a.requests)
	register("POST /api/v1/access/requests/{id}/{decision}", "access:approve", a.requests)
	return nil
}
