// Package directory handles safe replacement of directory snapshots.
package directory

import (
	"context"
	"fmt"
	"time"
)

type Identity struct{ Source, ID, Email string }
type Membership struct{ Source, MemberID, GroupID string }
type Snapshot struct {
	Source      string
	CapturedAt  time.Time
	Identities  []Identity
	Memberships []Membership
}
type Reader interface {
	Read(context.Context, string) (Snapshot, error)
}

// Store replaces a source atomically, removing memberships absent from the
// new snapshot without altering records owned by other sources.
type Store interface {
	ReplaceSource(context.Context, Snapshot) error
}

func Validate(s Snapshot, source string) error {
	if source == "" || s.Source != source || s.CapturedAt.IsZero() {
		return fmt.Errorf("invalid snapshot source or timestamp")
	}
	identities := make(map[string]bool, len(s.Identities))
	for _, item := range s.Identities {
		if item.Source != source || item.ID == "" || identities[item.ID] {
			return fmt.Errorf("invalid or duplicate identity in source %q", source)
		}
		identities[item.ID] = true
	}
	memberships := make(map[[2]string]bool, len(s.Memberships))
	for _, item := range s.Memberships {
		key := [2]string{item.MemberID, item.GroupID}
		if item.Source != source || item.MemberID == "" || item.GroupID == "" || memberships[key] {
			return fmt.Errorf("invalid or duplicate membership in source %q", source)
		}
		memberships[key] = true
	}
	return nil
}

// Sync never writes a partial or failed read and never merges on email.
func Sync(ctx context.Context, source string, reader Reader, store Store) error {
	if reader == nil || store == nil {
		return fmt.Errorf("directory reader and store are required")
	}
	snapshot, err := reader.Read(ctx, source)
	if err != nil {
		return fmt.Errorf("read directory: %w", err)
	}
	if err := Validate(snapshot, source); err != nil {
		return err
	}
	if err := store.ReplaceSource(ctx, snapshot); err != nil {
		return fmt.Errorf("replace directory snapshot: %w", err)
	}
	return nil
}
