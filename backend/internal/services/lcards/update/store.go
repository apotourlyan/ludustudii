package update

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
)

//go:embed update.sql
var updateSQL string

type updateParams struct {
	ID          string
	OwnerID     string
	Title       string
	Description string
}

type updateResult struct {
	ID          string
	Title       string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Store updates learning cards in the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Update replaces the title and description of card p.ID if p.OwnerID owns
// it, and returns the card as the update left it, or returns
// kit.ErrNotFound: someone else's card is not found, like an unknown ID
// (ADR 0055).
func (s *Store) Update(ctx context.Context, p updateParams) (updateResult, error) {
	var data updateResult
	err := s.db.
		QueryRowContext(ctx, updateSQL, p.Title, p.Description, p.ID, p.OwnerID).
		Scan(&data.ID, &data.Title, &data.Description, &data.CreatedAt, &data.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return updateResult{}, kit.ErrNotFound
	}
	if err != nil {
		return updateResult{}, fmt.Errorf("update: %w", err)
	}
	return data, nil
}
