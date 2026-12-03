package authenticate

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
)

//go:embed find_session.sql
var findSessionSQL string

//go:embed touch_session.sql
var touchSessionSQL string

// findSessionResult is the session FindSession finds, as the middleware
// needs it.
type findSessionResult struct {
	ID         string
	UserID     string
	LastSeenAt time.Time
	CreatedAt  time.Time
}

// Store finds sessions and records their use in the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// FindSession returns the session with tokenHash that expires after now, or
// kit.ErrNotFound when no unexpired session has the hash.
func (s *Store) FindSession(ctx context.Context, tokenHash []byte, now time.Time) (findSessionResult, error) {
	var out findSessionResult
	err := s.db.
		QueryRowContext(ctx, findSessionSQL, tokenHash, now).
		Scan(&out.ID, &out.UserID, &out.LastSeenAt, &out.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return findSessionResult{}, kit.ErrNotFound
	}
	if err != nil {
		return findSessionResult{}, fmt.Errorf("find session: %w", err)
	}
	return out, nil
}

// TouchSession records a use of the session with id at lastSeenAt and its
// new expiry, unless its recorded use is already at or after lastSeenAt.
// Touching nothing, such as a session deleted meanwhile, isn't an error.
func (s *Store) TouchSession(ctx context.Context, id string, lastSeenAt, expiresAt time.Time) error {
	if _, err := s.db.ExecContext(ctx, touchSessionSQL, id, lastSeenAt, expiresAt); err != nil {
		return fmt.Errorf("touch session: %w", err)
	}
	return nil
}
