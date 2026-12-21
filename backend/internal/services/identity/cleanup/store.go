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

// deleteExpiredSessionsResult is a session DeleteExpiredSessions deleted:
// its user's ID and its own.
type deleteExpiredSessionsResult struct {
	UserID    string
	SessionID string
}

// Store deletes expired sessions from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// DeleteExpiredSessions deletes every session that expires at or before
// now, as authentication treats a session expiring at now as expired, and
// returns those it deleted. A session another run deleted first isn't
// among them, and deleting none isn't an error.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) ([]deleteExpiredSessionsResult, error) {
	rows, err := s.db.QueryContext(ctx, deleteExpiredSessionsSQL, now)
	if err != nil {
		return nil, fmt.Errorf("delete expired sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var deleted []deleteExpiredSessionsResult
	for rows.Next() {
		var d deleteExpiredSessionsResult
		if err := rows.Scan(&d.UserID, &d.SessionID); err != nil {
			return nil, fmt.Errorf("delete expired sessions: scan: %w", err)
		}
		deleted = append(deleted, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("delete expired sessions: %w", err)
	}
	return deleted, nil
}
