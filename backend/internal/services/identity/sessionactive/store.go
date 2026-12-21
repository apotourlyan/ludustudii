package sessionactive

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"
)

//go:embed session_expiry.sql
var sessionExpirySQL string

// expiresAtParams is what ExpiresAt looks up: the session ID of the user
// UserID.
type expiresAtParams struct {
	UserID string
	ID     string
}

// Store finds sessions in the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// ExpiresAt returns when p.UserID's session p.ID expires, expired or not,
// and the zero time when the user has no such session: another user's
// session is not found, like a missing one.
func (s *Store) ExpiresAt(ctx context.Context, p expiresAtParams) (time.Time, error) {
	var expiresAt time.Time
	err := s.db.QueryRowContext(ctx, sessionExpirySQL, p.ID, p.UserID).Scan(&expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("find session expiry: %w", err)
	}
	return expiresAt, nil
}
