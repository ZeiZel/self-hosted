package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

// SQLiteStore serializes operations and persists idempotency decisions.
type SQLiteStore struct{ db *sql.DB }

func OpenSQLiteStore(path string) (*SQLiteStore, error) {
	if path == "" {
		return nil, fmt.Errorf("database path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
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
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS operations (id TEXT PRIMARY KEY, issuer TEXT NOT NULL, subject TEXT NOT NULL, key TEXT NOT NULL, payload_digest TEXT NOT NULL, plan_digest TEXT NOT NULL, revision TEXT NOT NULL, scope TEXT NOT NULL, body BLOB NOT NULL, UNIQUE(issuer,subject,key))`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &SQLiteStore{db: db}, nil
}
func (s *SQLiteStore) Close() error { return s.db.Close() }
func (s *SQLiteStore) Enqueue(ctx context.Context, op Operation) (Operation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Operation{}, err
	}
	defer tx.Rollback()
	scope, err := json.Marshal(op.Scope)
	if err != nil {
		return Operation{}, err
	}
	var body []byte
	err = tx.QueryRowContext(ctx, `SELECT body FROM operations WHERE issuer=? AND subject=? AND key=?`, op.Actor.Issuer, op.Actor.Subject, op.IdempotencyKey).Scan(&body)
	if err == nil {
		var existing Operation
		if err := json.Unmarshal(body, &existing); err != nil {
			return Operation{}, err
		}
		if existing.PayloadDigest != op.PayloadDigest || existing.PlanDigest != op.PlanDigest || existing.Revision != op.Revision || existing.Scope != op.Scope {
			return Operation{}, ErrConflict
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Operation{}, err
	}
	op.ID = uuid.NewString()
	body, err = json.Marshal(op)
	if err != nil {
		return Operation{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO operations(id,issuer,subject,key,payload_digest,plan_digest,revision,scope,body) VALUES(?,?,?,?,?,?,?,?,?)`, op.ID, op.Actor.Issuer, op.Actor.Subject, op.IdempotencyKey, op.PayloadDigest, op.PlanDigest, op.Revision, string(scope), body)
	if err != nil {
		return Operation{}, err
	}
	if err = tx.Commit(); err != nil {
		return Operation{}, err
	}
	return op, nil
}
