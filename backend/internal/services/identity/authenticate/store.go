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

// findSessionParams is what FindSession looks up: the session whose token
// has TokenHash, unexpired at Now.
type findSessionParams struct {
	TokenHash []byte
	Now       time.Time
}

// findSessionResult is the session FindSession finds, as the handler
// needs it.
type findSessionResult struct {
	ID         string
	UserID     string
	LastSeenAt time.Time
	CreatedAt  time.Time
}

// touchSessionParams is the use TouchSession records: the session with ID,
// used at LastSeenAt, and its new expiry.
type touchSessionParams struct {
	ID         string
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// Store finds sessions and records their use in the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// FindSession returns the session with p.TokenHash that expires after p.Now,
// or kit.ErrNotFound when no unexpired session has the hash.
func (s *Store) FindSession(ctx context.Context, p findSessionParams) (findSessionResult, error) {
	var out findSessionResult
	err := s.db.
		QueryRowContext(ctx, findSessionSQL, p.TokenHash, p.Now).
		Scan(&out.ID, &out.UserID, &out.LastSeenAt, &out.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return findSessionResult{}, kit.ErrNotFound
	}
	if err != nil {
		return findSessionResult{}, fmt.Errorf("find session: %w", err)
	}
	return out, nil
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
