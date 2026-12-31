package remove

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"

	"github.com/apotourlyan/ludustudii/internal/kit"
)

//go:embed next_change.sql
var nextChangeSQL string

//go:embed remove.sql
var removeSQL string

type deleteParams struct {
	ID      string
	OwnerID string
}

// Store marks learning cards deleted in the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Delete marks card p.ID deleted if p.OwnerID owns it, and returns the
// deletion's number, the owner's next, which the card keeps until a job
// removes it (ADR 0080), or returns kit.ErrNotFound: someone else's card is
// not found, like an unknown ID (ADR 0055) or a card deleted before. A card
// that isn't found takes no number: the transaction that took it is rolled
// back.
func (s *Store) Delete(ctx context.Context, p deleteParams) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("delete: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var number int64
	err = tx.QueryRowContext(ctx, nextChangeSQL, p.OwnerID).Scan(&number)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, kit.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("delete: next change: %w", err)
	}

	res, err := tx.ExecContext(ctx, removeSQL, p.ID, p.OwnerID, number)
	if err != nil {
		return 0, fmt.Errorf("delete: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("delete: rows affected: %w", err)
	}
	if n == 0 {
		return 0, kit.ErrNotFound
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("delete: commit: %w", err)
	}
	return number, nil
}
