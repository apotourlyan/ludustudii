package currentsession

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

// findSessionParams is what FindSession looks up: the session whose token
// has TokenHash, unexpired at Now.
type findSessionParams struct {
	TokenHash []byte
	Now       time.Time
}

// findSessionResult is the session FindSession finds, with its user, as the
// response needs it.
type findSessionResult struct {
	ID        string
	ExpiresAt time.Time
	CreatedAt time.Time
	UserID    string
	UserEmail string
}

// Store reads sessions from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// FindSession returns the session with p.TokenHash that expires after p.Now,
// with its user, or kit.ErrNotFound when no unexpired session has the hash.
func (s *Store) FindSession(ctx context.Context, p findSessionParams) (findSessionResult, error) {
	var out findSessionResult
	err := s.db.
		QueryRowContext(ctx, findSessionSQL, p.TokenHash, p.Now).
		Scan(&out.ID, &out.ExpiresAt, &out.CreatedAt, &out.UserID, &out.UserEmail)
	if errors.Is(err, sql.ErrNoRows) {
		return findSessionResult{}, kit.ErrNotFound
	}
	if err != nil {
		return findSessionResult{}, fmt.Errorf("find session: %w", err)
	}
	return out, nil
}
