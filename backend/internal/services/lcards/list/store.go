package list

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"
)

//go:embed latest_change.sql
var latestChangeSQL string

//go:embed list_first.sql
var listFirstSQL string

//go:embed list_after.sql
var listAfterSQL string

// Store reads pages of learning cards from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

type listParams struct {
	OwnerID string
	Limit   int
	Cursor  string
}

type listCard struct {
	ID          string
	Title       string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// ChangeNumber is the number of the card's last change (ADR 0080).
	ChangeNumber int64
}

type listResult struct {
	Cards      []listCard
	NextCursor string
	// LatestChange is the number of the owner's latest change, read with the
	// cards, or 0 when there was none.
	LatestChange int64
}

// List returns up to p.Limit of p.OwnerID's cards ordered by descending ID,
// which for UUIDv7 is newest first, starting after p.Cursor if it is set.
// NextCursor is the last returned ID when more cards follow, and empty
// otherwise. p.Limit must be at least 1. The number of the owner's latest
// change is read from the same snapshot, so the page has every change up to it
// (ADR 0080).
func (s *Store) List(ctx context.Context, p listParams) (listResult, error) {
	if p.Limit < 1 {
		return listResult{}, fmt.Errorf("invalid limit %d < 1", p.Limit)
	}

	// Both queries see the moment of the first one. At the default level, each
	// statement sees what was committed before it, so the number and the cards
	// could be from different moments.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return listResult{}, fmt.Errorf("begin: %w", err)
	}
	// It only reads, so there's nothing to commit.
	defer func() { _ = tx.Rollback() }()

	latest, err := latestChange(ctx, tx, p.OwnerID)
	if err != nil {
		return listResult{}, fmt.Errorf("find latest change: %w", err)
	}

	// Fetch one extra row to learn whether another page exists.
	query := listFirstSQL
	args := []any{p.OwnerID, p.Limit + 1}
	if p.Cursor != "" {
		query = listAfterSQL
		args = []any{p.OwnerID, p.Cursor, p.Limit + 1}
	}

	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return listResult{}, fmt.Errorf("query: %w", err)
	}
	defer rows.Close()

	var data []listCard
	for rows.Next() {
		var card listCard
		if err := rows.Scan(
			&card.ID, &card.Title, &card.Description, &card.CreatedAt, &card.UpdatedAt, &card.ChangeNumber,
		); err != nil {
			return listResult{}, fmt.Errorf("scan: %w", err)
		}
		data = append(data, card)
	}
	if err := rows.Err(); err != nil {
		return listResult{}, fmt.Errorf("iterate: %w", err)
	}

	var next string
	if len(data) > p.Limit {
		data = data[:p.Limit]
		next = data[len(data)-1].ID
	}

	return listResult{Cards: data, NextCursor: next, LatestChange: latest}, nil
}

// latestChange returns the number of ownerID's latest change, or 0 when there
// was none, so the owner has no counter.
func latestChange(ctx context.Context, tx *sql.Tx, ownerID string) (int64, error) {
	var number int64
	err := tx.QueryRowContext(ctx, latestChangeSQL, ownerID).Scan(&number)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return number, err
}
