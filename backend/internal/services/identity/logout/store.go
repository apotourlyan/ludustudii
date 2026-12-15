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

// deletedSession is a session the store deleted: its ID, and its user's.
type deletedSession struct {
	ID     string
	UserID string
}

// DeleteSession deletes the session with tokenHash, and returns it and
// true, or false when there was none, which isn't an error.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) (deletedSession, bool, error) {
	var d deletedSession
	err := s.db.QueryRowContext(ctx, deleteSessionSQL, tokenHash).Scan(&d.ID, &d.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return deletedSession{}, false, nil
	}
	if err != nil {
		return deletedSession{}, false, fmt.Errorf("delete session: %w", err)
	}
	return d, true, nil
}
