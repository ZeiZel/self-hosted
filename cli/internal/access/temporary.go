package access

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

type TemporaryRequest struct {
	ID, Requester, Resource, Role, Reason, Approver, Status string
	ExpiresAt                                               time.Time
}
type TemporaryStore struct{ db *sql.DB }

func OpenTemporaryStore(path string) (*TemporaryStore, error) {
	if path == "" {
		return nil, fmt.Errorf("database path required")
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
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS access_requests (id TEXT PRIMARY KEY, requester TEXT NOT NULL, resource TEXT NOT NULL, role TEXT NOT NULL, reason TEXT NOT NULL, approver TEXT NOT NULL DEFAULT '', status TEXT NOT NULL, expires_at INTEGER NOT NULL); CREATE TABLE IF NOT EXISTS access_revocations (request_id TEXT NOT NULL, provider TEXT NOT NULL, status TEXT NOT NULL, last_error TEXT NOT NULL DEFAULT '', PRIMARY KEY(request_id,provider), FOREIGN KEY(request_id) REFERENCES access_requests(id))`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &TemporaryStore{db: db}, nil
}
func (s *TemporaryStore) Close() error { return s.db.Close() }

// Create must be called only after checking that the requester is active.
func (s *TemporaryStore) Create(ctx context.Context, request TemporaryRequest, now time.Time) (TemporaryRequest, error) {
	if request.Requester == "" || request.Resource == "" || request.Role == "" || request.Reason == "" || !request.ExpiresAt.After(now) {
		return TemporaryRequest{}, fmt.Errorf("invalid temporary access request")
	}
	request.ID = uuid.NewString()
	request.Approver = ""
	request.Status = "pending"
	request.ExpiresAt = request.ExpiresAt.UTC()
	_, err := s.db.ExecContext(ctx, `INSERT INTO access_requests(id,requester,resource,role,reason,status,expires_at) VALUES(?,?,?,?,?,?,?)`, request.ID, request.Requester, request.Resource, request.Role, request.Reason, request.Status, request.ExpiresAt.Unix())
	return request, err
}

// Approve records an independent approval; granting access requires a separate connector.
func (s *TemporaryStore) Approve(ctx context.Context, id, approver string, now time.Time) error {
	if id == "" || approver == "" {
		return fmt.Errorf("request ID and approver required")
	}
	result, err := s.db.ExecContext(ctx, `UPDATE access_requests SET approver=?,status='approved' WHERE id=? AND requester<>? AND status='pending' AND expires_at>?`, approver, id, approver, now.Unix())
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("request cannot be approved")
	}
	return nil
}

// Due returns expired grants until all configured providers have confirmed revocation.
func (s *TemporaryStore) Due(ctx context.Context, now time.Time) ([]TemporaryRequest, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,requester,resource,role,reason,approver,status,expires_at FROM access_requests WHERE status IN ('approved','revoking') AND expires_at<=?`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []TemporaryRequest
	for rows.Next() {
		var r TemporaryRequest
		var expiry int64
		if err := rows.Scan(&r.ID, &r.Requester, &r.Resource, &r.Role, &r.Reason, &r.Approver, &r.Status, &expiry); err != nil {
			return nil, err
		}
		r.ExpiresAt = time.Unix(expiry, 0).UTC()
		result = append(result, r)
	}
	return result, rows.Err()
}
