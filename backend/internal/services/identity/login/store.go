package login

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
)

//go:embed find_user.sql
var findUserSQL string

//go:embed create_session.sql
var createSessionSQL string

//go:embed update_password_hash.sql
var updatePasswordHashSQL string

//go:embed delete_session.sql
var deleteSessionSQL string

// findUserResult is the user FindUser finds.
type findUserResult struct {
	ID           string
	Email        string
	PasswordHash string
}

// createSessionParams is what CreateSession stores. The token isn't part of
// it: only its hash is stored.
type createSessionParams struct {
	UserID     string
	TokenHash  []byte
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// createSessionResult is the stored session, as the response needs it.
type createSessionResult struct {
	ID        string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// Store reads users, updates their password hashes, and deletes and creates
// sessions in the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// FindUser returns the user with the canonical email, or kit.ErrNotFound.
func (s *Store) FindUser(ctx context.Context, email string) (findUserResult, error) {
	var u findUserResult
	err := s.db.QueryRowContext(ctx, findUserSQL, email).Scan(&u.ID, &u.Email, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return findUserResult{}, kit.ErrNotFound
	}
	if err != nil {
		return findUserResult{}, fmt.Errorf("find user: %w", err)
	}
	return u, nil
}

// CreateSession inserts a session; the database generates its ID and
// creation time, which it returns. The expiry it returns is the stored one,
// to the microsecond.
func (s *Store) CreateSession(ctx context.Context, p createSessionParams) (createSessionResult, error) {
	var out createSessionResult
	err := s.db.
		QueryRowContext(ctx, createSessionSQL, p.UserID, p.TokenHash, p.LastSeenAt, p.ExpiresAt).
		Scan(&out.ID, &out.ExpiresAt, &out.CreatedAt)
	if err != nil {
		return createSessionResult{}, fmt.Errorf("create session: %w", err)
	}
	return out, nil
}

// UpdatePasswordHash replaces the password hash of the user with userID, or
// returns kit.ErrNotFound for an unknown user.
func (s *Store) UpdatePasswordHash(ctx context.Context, userID, hash string) error {
	res, err := s.db.ExecContext(ctx, updatePasswordHashSQL, hash, userID)
	if err != nil {
		return fmt.Errorf("update password hash: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update password hash: rows affected: %w", err)
	}
	if n == 0 {
		return kit.ErrNotFound
	}
	return nil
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
