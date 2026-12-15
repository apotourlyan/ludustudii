package register

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed create_user.sql
var createUserSQL string

//go:embed delete_session.sql
var deleteSessionSQL string

//go:embed create_session.sql
var createSessionSQL string

// The unique constraint on users.email, and the SQLSTATE of its violation.
const (
	emailConstraint = "users_email_key"
	uniqueViolation = "23505"
)

// createParams is what Create stores: the user, and the session it starts
// with, which replaces the session with CarriedTokenHash, if any. The token
// isn't part of it: only its hash is stored.
type createParams struct {
	Email            string
	PasswordHash     string
	TokenHash        []byte
	LastSeenAt       time.Time
	ExpiresAt        time.Time
	CarriedTokenHash []byte // nil when the request carried no session
}

// row is the user Create stored and, when Replaced, the carried session it
// deleted.
type row struct {
	ID       string
	Email    string
	Deleted  deletedSession
	Replaced bool
}

// deletedSession is a session the store deleted: its ID, and its user's.
type deletedSession struct {
	ID     string
	UserID string
}

// Store inserts users and their first sessions into the database, deleting
// the sessions they replace.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Create inserts a user, deletes the session with p.CarriedTokenHash unless
// it is nil, and inserts the user's first session, all in one transaction.
// Deleting a session that doesn't exist isn't an error. It returns the user
// with its database-generated ID and the session it deleted, if any, or an
// error wrapping domain.ErrEmailTaken when the email has an account.
// Nothing is stored or deleted unless every step succeeds.
func (s *Store) Create(ctx context.Context, p createParams) (row, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return row{}, fmt.Errorf("begin transaction: %w", err)
	}
	// Rolls back on every return before the commit; after it, it does nothing.
	defer func() { _ = tx.Rollback() }()

	var data row
	err = tx.
		QueryRowContext(ctx, createUserSQL, p.Email, p.PasswordHash).
		Scan(&data.ID, &data.Email)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok &&
		pgErr.Code == uniqueViolation && pgErr.ConstraintName == emailConstraint {
		return row{}, fmt.Errorf("create user: %w", domain.ErrEmailTaken)
	}
	if err != nil {
		return row{}, fmt.Errorf("create user: %w", err)
	}

	if p.CarriedTokenHash != nil {
		err := tx.
			QueryRowContext(ctx, deleteSessionSQL, p.CarriedTokenHash).
			Scan(&data.Deleted.ID, &data.Deleted.UserID)
		switch {
		case err == nil:
			data.Replaced = true
		case !errors.Is(err, sql.ErrNoRows):
			return row{}, fmt.Errorf("delete session: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, createSessionSQL, data.ID, p.TokenHash, p.LastSeenAt, p.ExpiresAt); err != nil {
		return row{}, fmt.Errorf("create session: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return row{}, fmt.Errorf("commit transaction: %w", err)
	}
	return data, nil
}
