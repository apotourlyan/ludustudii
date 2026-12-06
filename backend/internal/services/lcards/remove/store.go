package remove

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"

	"github.com/apotourlyan/ludustudii/internal/kit"
)

//go:embed remove.sql
var removeSQL string

type deleteParams struct {
	ID      string
	OwnerID string
}

// Store deletes learning cards from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Delete removes card p.ID if p.OwnerID owns it, or returns kit.ErrNotFound:
// someone else's card is not found, like an unknown ID (ADR 0055).
func (s *Store) Delete(ctx context.Context, p deleteParams) error {
	res, err := s.db.ExecContext(ctx, removeSQL, p.ID, p.OwnerID)
	if err != nil {
		return fmt.Errorf("delete: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete: rows affected: %w", err)
	}
	if n == 0 {
		return kit.ErrNotFound
	}
	return nil
}
