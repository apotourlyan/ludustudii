package register

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"

	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed create_user.sql
var createUserSQL string

// The unique constraint on users.email, and the SQLSTATE of its violation.
const (
	emailConstraint = "users_email_key"
	uniqueViolation = "23505"
)

// createParams is the user Create stores.
type createParams struct {
	Email        string
	PasswordHash string
}

// createResult is the user Create stored.
type createResult struct {
	ID    string
	Email string
}

// Store inserts users into the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Create inserts a user, and returns it with its database-generated ID, or
// an error wrapping domain.ErrEmailTaken when the email has an account.
func (s *Store) Create(ctx context.Context, p createParams) (createResult, error) {
	var data createResult
	err := s.db.
		QueryRowContext(ctx, createUserSQL, p.Email, p.PasswordHash).
		Scan(&data.ID, &data.Email)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok &&
		pgErr.Code == uniqueViolation && pgErr.ConstraintName == emailConstraint {
		return createResult{}, fmt.Errorf("create user: %w", domain.ErrEmailTaken)
	}
	if err != nil {
		return createResult{}, fmt.Errorf("create user: %w", err)
	}
	return data, nil
}
