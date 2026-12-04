package cleanup

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"
)

//go:embed delete_expired_sessions.sql
var deleteExpiredSessionsSQL string

// Store deletes expired sessions from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// DeleteExpiredSessions deletes every session that expires at or before
// now, as authentication treats a session expiring at now as expired.
// Deleting none isn't an error.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, deleteExpiredSessionsSQL, now); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}
