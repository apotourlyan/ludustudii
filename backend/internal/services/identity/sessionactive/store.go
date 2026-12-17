package sessionactive

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"
)

//go:embed is_session_active.sql
var isSessionActiveSQL string

// isActiveParams is what IsActive looks up: the session ID of the user
// UserID, unexpired at Now.
type isActiveParams struct {
	UserID string
	ID     string
	Now    time.Time
}

// Store finds sessions in the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// IsActive reports whether p.UserID has a session p.ID that expires after
// p.Now. Another user's session is not active, like a missing one.
func (s *Store) IsActive(ctx context.Context, p isActiveParams) (bool, error) {
	var active bool
	if err := s.db.QueryRowContext(ctx, isSessionActiveSQL, p.ID, p.UserID, p.Now).Scan(&active); err != nil {
		return false, fmt.Errorf("is session active: %w", err)
	}
	return active, nil
}
