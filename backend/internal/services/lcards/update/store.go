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

//go:embed next_change.sql
var nextChangeSQL string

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
	// ChangeNumber is the number of the card's last change (ADR 0080).
	ChangeNumber int64
}

// Store updates learning cards in the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Update replaces the title and description of card p.ID if p.OwnerID owns it,
// and returns the card as the update left it, with the owner's next change
// number (ADR 0080), or returns kit.ErrNotFound: someone else's card is not
// found, like an unknown ID (ADR 0055) or a deleted card. A card that isn't
// found takes no number: the transaction that took it is rolled back.
func (s *Store) Update(ctx context.Context, p updateParams) (updateResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return updateResult{}, fmt.Errorf("update: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var number int64
	err = tx.QueryRowContext(ctx, nextChangeSQL, p.OwnerID).Scan(&number)
	if errors.Is(err, sql.ErrNoRows) {
		return updateResult{}, kit.ErrNotFound
	}
	if err != nil {
		return updateResult{}, fmt.Errorf("update: next change: %w", err)
	}

	var data updateResult
	err = tx.
		QueryRowContext(ctx, updateSQL, p.Title, p.Description, p.ID, p.OwnerID, number).
		Scan(&data.ID, &data.Title, &data.Description, &data.CreatedAt, &data.UpdatedAt, &data.ChangeNumber)
	if errors.Is(err, sql.ErrNoRows) {
		return updateResult{}, kit.ErrNotFound
	}
	if err != nil {
		return updateResult{}, fmt.Errorf("update: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return updateResult{}, fmt.Errorf("update: commit: %w", err)
	}
	return data, nil
}
