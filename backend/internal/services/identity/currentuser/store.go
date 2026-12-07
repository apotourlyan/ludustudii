package currentuser

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"

	"github.com/apotourlyan/ludustudii/internal/kit"
)

//go:embed get_user.sql
var getUserSQL string

// getUserResult is the user GetUser finds.
type getUserResult struct {
	ID    string
	Email string
}

// Store reads users from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// GetUser returns the user with id, or kit.ErrNotFound.
func (s *Store) GetUser(ctx context.Context, id string) (getUserResult, error) {
	var u getUserResult
	err := s.db.QueryRowContext(ctx, getUserSQL, id).Scan(&u.ID, &u.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return getUserResult{}, kit.ErrNotFound
	}
	if err != nil {
		return getUserResult{}, fmt.Errorf("get user: %w", err)
	}
	return u, nil
}
