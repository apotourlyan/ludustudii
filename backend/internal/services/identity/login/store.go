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

type user struct {
	ID           string
	Email        string
	PasswordHash string
}

// newSession is what CreateSession stores. The token isn't part of it: only
// its hash is stored.
type newSession struct {
	UserID     string
	TokenHash  []byte
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// session is a stored session, as the response needs it.
type session struct {
	ID        string
	ExpiresAt time.Time
}

// Store reads users and creates sessions in the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// FindByEmail returns the user with the canonical email, or kit.ErrNotFound.
func (s *Store) FindByEmail(ctx context.Context, email string) (user, error) {
	var u user
	err := s.db.QueryRowContext(ctx, findUserSQL, email).Scan(&u.ID, &u.Email, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return user{}, kit.ErrNotFound
	}
	if err != nil {
		return user{}, fmt.Errorf("find user: %w", err)
	}
	return u, nil
}

// CreateSession inserts a session; the database generates its ID and
// creation time. The expiry it returns is the stored one, to the microsecond.
func (s *Store) CreateSession(ctx context.Context, n newSession) (session, error) {
	var out session
	err := s.db.
		QueryRowContext(ctx, createSessionSQL, n.UserID, n.TokenHash, n.LastSeenAt, n.ExpiresAt).
		Scan(&out.ID, &out.ExpiresAt)
	if err != nil {
		return session{}, fmt.Errorf("create session: %w", err)
	}
	return out, nil
}
