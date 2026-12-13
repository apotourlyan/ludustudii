package extendsession

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"
)

//go:embed touch_session.sql
var touchSessionSQL string

// touchSessionParams is the use TouchSession records: the session with ID,
// used at LastSeenAt, and its new expiry.
type touchSessionParams struct {
	ID         string
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// Store records session uses in the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// TouchSession records a use of the session with p.ID at p.LastSeenAt and
// its new expiry, unless its recorded use is already at or after
// p.LastSeenAt.
// Touching nothing, such as a session deleted meanwhile, isn't an error.
func (s *Store) TouchSession(ctx context.Context, p touchSessionParams) error {
	if _, err := s.db.ExecContext(ctx, touchSessionSQL, p.ID, p.LastSeenAt, p.ExpiresAt); err != nil {
		return fmt.Errorf("touch session: %w", err)
	}
	return nil
}
