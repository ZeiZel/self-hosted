// Package api defines the shared operation boundary for platform clients.
package api

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrDenied      = errors.New("operation denied")
	ErrUnavailable = errors.New("authorization provider unavailable")
	ErrConflict    = errors.New("idempotency key already used with a different request")
	ErrStalePlan   = errors.New("plan expired or revision changed")
)

type Actor struct{ Issuer, Subject string }
type Scope struct{ Environment, Namespace, Instance, Action string }
type Plan struct {
	Actor                           Actor
	Changes                         map[string]any
	Diff                            map[string]FieldChange
	Digest, Revision                string
	ExpiresAt                       time.Time
	Scope                           Scope
	AffectedInstances, RetainedData []string
}
type Operation struct {
	ResultRevision                                                                                 string
	ID, IdempotencyKey, PayloadDigest, PlanDigest, Revision, Status, LastCompletedStep, StopReason string
	Actor                                                                                          Actor
	Scope                                                                                          Scope
}
type Authorizer interface {
	Authorize(context.Context, Actor, Scope) error
}

// OperationStore must atomically enforce uniqueness of actor and idempotency key.
// A retry with an identical payload returns the original operation; a changed
// payload must return ErrConflict, including across process restarts.
type OperationStore interface {
	Enqueue(context.Context, Operation) (Operation, error)
}
type AuditEvent struct {
	Actor            Actor
	Scope            Scope
	Decision, Reason string
	At               time.Time
}
type AuditSink interface {
	Record(context.Context, AuditEvent) error
}
type Service struct {
	Authorizer Authorizer
	Operations OperationStore
	Audit      AuditSink
	Now        func() time.Time
}

// Enqueue authorizes an operation bound to a specific unexpired plan. Execution
// belongs to a separately privileged worker consuming the durable queue.
func (s Service) Enqueue(ctx context.Context, actor Actor, plan Plan, op Operation) (Operation, error) {
	if s.Authorizer == nil || s.Operations == nil || s.Audit == nil || s.Now == nil {
		return Operation{}, fmt.Errorf("operation service is not configured")
	}
	if actor.Issuer == "" || actor.Subject == "" || plan.Scope.Environment == "" || plan.Scope.Namespace == "" || plan.Scope.Instance == "" || plan.Scope.Action == "" || op.IdempotencyKey == "" || op.PayloadDigest == "" || plan.Digest == "" || plan.Revision == "" {
		return Operation{}, fmt.Errorf("incomplete operation request")
	}
	now := s.Now().UTC()
	if plan.ExpiresAt.IsZero() || !now.Before(plan.ExpiresAt) || op.PlanDigest != plan.Digest || op.Revision != plan.Revision || op.Scope != plan.Scope {
		return Operation{}, ErrStalePlan
	}
	authErr := s.Authorizer.Authorize(ctx, actor, plan.Scope)
	decision, reason := "allow", "authorized"
	if authErr != nil {
		decision = "deny"
		reason = "authorization unavailable"
		if errors.Is(authErr, ErrDenied) {
			reason = "policy denied"
		}
	}
	if err := s.Audit.Record(ctx, AuditEvent{Actor: actor, Scope: plan.Scope, Decision: decision, Reason: reason, At: now}); err != nil {
		return Operation{}, fmt.Errorf("record authorization: %w", err)
	}
	if authErr != nil {
		if errors.Is(authErr, ErrDenied) {
			return Operation{}, ErrDenied
		}
		return Operation{}, ErrUnavailable
	}
	op.Actor = actor
	op.Status = "queued"
	op.ID = ""
	op.LastCompletedStep = ""
	op.StopReason = ""
	return s.Operations.Enqueue(ctx, op)
}
