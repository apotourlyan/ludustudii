package login

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"

	"github.com/apotourlyan/ludustudii/internal/kit"
)

//go:embed find_user.sql
var findUserSQL string

type user struct {
	ID           string
	Email        string
	PasswordHash string
}

// Store reads users from the database.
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
