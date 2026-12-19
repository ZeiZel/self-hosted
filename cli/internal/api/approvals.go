package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os/user"
	"time"
)

// QueueApproval is a local operator action, bound to the exact reviewed digest.
// Access to the database and this command must be restricted to trusted operators.
func (c ServerConfig) QueueApproval(ctx context.Context, id, digest string) error {
	if !c.Enabled || id == "" || digest == "" {
		return ErrDenied
	}
	u, err := user.Current()
	if err != nil || u.Username == "" {
		return errors.New("local reviewer identity is unavailable")
	}
	a, err := c.openControl()
	if err != nil {
		return err
	}
	defer a.Close()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw []byte
	if err = tx.QueryRowContext(ctx, "SELECT body FROM operations WHERE id=? AND plan_digest=?", id, digest).Scan(&raw); err != nil {
		return ErrConflict
	}
	var op Operation
	if json.Unmarshal(raw, &op) != nil || op.Status != "queued" || op.PlanDigest != digest {
		return ErrConflict
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO operation_approvals(operation,digest,reviewer,approved_at,status) VALUES(?,?,?,?,?)", id, digest, u.Username, time.Now().UTC().Unix(), "pending"); err != nil {
		return fmt.Errorf("approval already recorded or unavailable: %w", err)
	}
	event, err := json.Marshal(AuditEvent{op.Actor, op.Scope, "approval_queued", "local reviewer: " + u.Username, time.Now().UTC()})
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit VALUES(?,?,?)", event, op.Scope.Environment, op.Scope.Namespace); err != nil {
		return err
	}
	return tx.Commit()
}

// RunWorker claims each approval at most once. A crash leaves a claimed record
// and instance locks for operator reconciliation; irreversible work is not replayed.
func (c ServerConfig) RunWorker(ctx context.Context) error {
	if !c.Enabled {
		return ErrDenied
	}
	a, err := c.openControl()
	if err != nil {
		return err
	}
	defer a.Close()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		var id, digest string
		err = a.db.QueryRowContext(ctx, "SELECT operation,digest FROM operation_approvals WHERE status='pending' ORDER BY approved_at,operation LIMIT 1").Scan(&id, &digest)
		if errors.Is(err, sql.ErrNoRows) {
			select {
			case <-ctx.Done():
				return nil
			case <-tick.C:
				continue
			}
		}
		if err != nil {
			return err
		}
		result, err := a.db.ExecContext(ctx, "UPDATE operation_approvals SET status='claimed' WHERE operation=? AND status='pending'", id)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			continue
		}
		status := "completed"
		if err = c.RunApproved(ctx, id, digest); err != nil {
			status = "failed"
		}
		if _, err = a.db.ExecContext(context.Background(), "UPDATE operation_approvals SET status=? WHERE operation=? AND status='claimed'", status, id); err != nil {
			return err
		}
	}
}
