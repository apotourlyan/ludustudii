package create

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"
)

//go:embed create.sql
var createSQL string

type createParams struct {
	OwnerID     string
	Title       string
	Description string
}

type createResult struct {
	ID          string
	Title       string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// ChangeNumber is the number of the card's last change (ADR 0080).
	ChangeNumber int64
}

// Store inserts learning cards into the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Create inserts a card owned by p.OwnerID and returns it as stored, with
// its database-generated ID and timestamps, and the owner's next change number
// (ADR 0080).
func (s *Store) Create(ctx context.Context, p createParams) (createResult, error) {
	var data createResult
	err := s.db.
		QueryRowContext(ctx, createSQL, p.OwnerID, p.Title, p.Description).
		Scan(&data.ID, &data.Title, &data.Description, &data.CreatedAt, &data.UpdatedAt, &data.ChangeNumber)
	if err != nil {
		return createResult{}, fmt.Errorf("create: %w", err)
	}
	return data, nil
}
