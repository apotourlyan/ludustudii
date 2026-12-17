package logout

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
)

//go:embed delete_session.sql
var deleteSessionSQL string

// Store deletes sessions from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// deleteSessionResult is the result of delete_session.sql: the session it
// deleted, and its user.
type deleteSessionResult struct {
	SessionID string
	UserID    string
}

// DeleteSession deletes the session with tokenHash and returns it, or nil
// when there was none, which isn't an error.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) (*deleteSessionResult, error) {
	var out deleteSessionResult
	err := s.db.QueryRowContext(ctx, deleteSessionSQL, tokenHash).Scan(&out.SessionID, &out.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil //nolint:nilnil // Nil means no session had the token.
	}
	if err != nil {
		return nil, fmt.Errorf("delete session: %w", err)
	}
	return &out, nil
}
