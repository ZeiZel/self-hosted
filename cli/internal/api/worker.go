package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// RunApproved is invoked by a separate local operator with the reviewed digest.
// A terminated worker leaves the lease in place for manual reconciliation.
func (c ServerConfig) RunApproved(ctx context.Context, id, digest string) error {
	if !c.Enabled || c.KubeContext == "" || !filepath.IsAbs(c.Kubeconfig) {
		return errors.New("worker requires enabled API, context and absolute kubeconfig path")
	}
	if strings.ContainsAny(c.KubeContext+c.Kubeconfig, "{}") {
		return errors.New("invalid worker context")
	}
	a, err := c.openControl()
	if err != nil {
		return err
	}
	defer a.Close()
	var raw, plan []byte
	var op Operation
	var p Plan
	err = a.db.QueryRowContext(ctx, "SELECT operations.body,plans.body FROM operations JOIN plans ON operations.plan_digest=plans.digest WHERE operations.id=? AND plans.digest=?", id, digest).Scan(&raw, &plan)
	if err != nil || json.Unmarshal(raw, &op) != nil || json.Unmarshal(plan, &p) != nil || op.Status != "queued" || p.Scope != op.Scope || op.PlanDigest != p.Digest || p.Digest != digest || p.Revision != op.Revision {
		return ErrConflict
	}
	p.Digest = ""
	signed, e := json.Marshal(p)
	if e != nil || p.Actor != op.Actor || fmt.Sprintf("%x", sha256.Sum256(signed)) != digest {
		return ErrConflict
	}
	p.Digest = digest
	rev, err := c.revision(ctx)
	if err != nil || rev != op.Revision || !time.Now().Before(p.ExpiresAt) {
		return ErrStalePlan
	}
	if err = a.Authorize(ctx, op.Actor, op.Scope); err != nil {
		return err
	}
	var name string
	list, err := a.scoped(SessionGrant{Environment: op.Scope.Environment, Namespace: op.Scope.Namespace})
	if err != nil {
		return err
	}
	for _, i := range list {
		if instanceID(i) == op.Scope.Instance && i.Enabled {
			name = i.Release
		}
	}
	if name == "" {
		return ErrDenied
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT INTO locks VALUES (?,?)", op.Scope.Instance, id); err != nil {
		return ErrConflict
	}
	if op.Scope.Action == "configure" || op.Scope.Action == "update" || op.Scope.Action == "rollback" {
		if _, err = tx.ExecContext(ctx, "INSERT INTO locks VALUES (?,?)", "git:"+c.Repository, "git:"+id); err != nil {
			return ErrConflict
		}
	}
	op.Status = "running"
	op.LastCompletedStep = "approved"
	body, _ := json.Marshal(op)
	result, err := tx.ExecContext(ctx, "UPDATE operations SET body=? WHERE id=? AND body=?", body, id, raw)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return ErrConflict
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	err = a.Record(ctx, AuditEvent{op.Actor, op.Scope, "approved", id, time.Now().UTC()})
	if err != nil {
		return err
	}
	var runErr error
	if op.Scope.Action == "configure" || op.Scope.Action == "update" || op.Scope.Action == "rollback" {
		op.ResultRevision, runErr = a.persist(ctx, p, id)
		if runErr == nil {
			op.Status = "committed"
			op.LastCompletedStep = "Desired state committed. Deployment pending."
		} else {
			op.Status = "failed"
			op.StopReason = "Git update stopped. Inspect the controller checkout before retrying."
		}
	} else if op.Scope.Action == "backup" {
		backup := "selfhost-" + digest[:24]
		args, _ := json.Marshal(map[string]string{"selfhost_namespace": op.Scope.Namespace, "selfhost_release": name, "selfhost_context": c.KubeContext, "selfhost_kubeconfig": c.Kubeconfig, "selfhost_backup": backup})
		cmd := exec.CommandContext(ctx, "ansible-playbook", "-i", "inventory/hosts.ini", "all.yml", "--tags", "selfhost_api_backup", "--extra-vars", string(args))
		cmd.Dir = filepath.Join(c.Repository, "ansible")
		runErr = cmd.Run()
		if runErr != nil {
			op.Status = "failed"
			op.StopReason = "Inspect backup " + backup + " before retrying."
		} else {
			op.Status = "succeeded"
			op.LastCompletedStep = "Backup " + backup + " completed."
		}
	} else {
		args, _ := json.Marshal(map[string]string{"selfhost_namespace": op.Scope.Namespace, "selfhost_release": name, "selfhost_context": c.KubeContext, "selfhost_kubeconfig": c.Kubeconfig})

		cmd := exec.CommandContext(ctx, "ansible-playbook", "-i", "inventory/hosts.ini", "all.yml", "--tags", "selfhost_restart", "--extra-vars", string(args))
		cmd.Dir = filepath.Join(c.Repository, "ansible")
		runErr = cmd.Run()
		if runErr != nil {
			op.Status = "failed"
			op.StopReason = "Restart did not finish. Inspect rollout status before retrying."
		} else {
			op.Status = "succeeded"
			op.LastCompletedStep = "rollout complete"
		}
	}
	body, _ = json.Marshal(op)
	finish, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer finish.Rollback()
	if _, err = finish.Exec("UPDATE operations SET body=? WHERE id=?", body, id); err != nil {
		return err
	}
	if _, err = finish.Exec("DELETE FROM locks WHERE operation IN (?,?)", id, "git:"+id); err != nil {
		return err
	}
	event, _ := json.Marshal(AuditEvent{op.Actor, op.Scope, op.Status, id, time.Now().UTC()})
	if _, err = finish.Exec("INSERT INTO audit VALUES(?,?,?)", event, op.Scope.Environment, op.Scope.Namespace); err != nil {
		return err
	}
	if err = finish.Commit(); err != nil {
		return err
	}
	if runErr != nil {
		return fmt.Errorf("operation %s failed: %s", id, op.StopReason)
	}
	return nil
}
