package list

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"
)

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
}

// List returns up to p.Limit of p.OwnerID's cards ordered by descending ID,
// which for UUIDv7 is newest first, starting after p.Cursor if it is set.
// NextCursor is the last returned ID when more cards follow, and empty
// otherwise. p.Limit must be at least 1.
func (s *Store) List(ctx context.Context, p listParams) (listResult, error) {
	if p.Limit < 1 {
		return listResult{}, fmt.Errorf("invalid limit %d < 1", p.Limit)
	}

	// Fetch one extra row to learn whether another page exists.
	query := listFirstSQL
	args := []any{p.OwnerID, p.Limit + 1}
	if p.Cursor != "" {
		query = listAfterSQL
		args = []any{p.OwnerID, p.Cursor, p.Limit + 1}
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return listResult{}, fmt.Errorf("query: %w", err)
	}
	defer rows.Close()

	var data []listCard
	for rows.Next() {
		var card listCard
		if err := rows.Scan(&card.ID, &card.Title, &card.Description, &card.CreatedAt, &card.UpdatedAt, &card.ChangeNumber); err != nil {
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

	return listResult{Cards: data, NextCursor: next}, nil
}
