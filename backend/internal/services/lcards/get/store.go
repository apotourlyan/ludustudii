package get

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
)

//go:embed get.sql
var getSQL string

// Store reads learning cards from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

type getParams struct {
	ID      string
	OwnerID string
}

type getResult struct {
	ID          string
	Title       string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// ChangeNumber is the number of the card's last change (ADR 0080).
	ChangeNumber int64
	// LatestChange is the number of the owner's latest change, read with the
	// card.
	LatestChange int64
}

// Get returns card p.ID if p.OwnerID owns it, or kit.ErrNotFound: someone
// else's card is not found, like one that doesn't exist (ADR 0055). The
// number of the owner's latest change is read in the same statement, so the
// card has every change up to it (ADR 0080).
func (s *Store) Get(ctx context.Context, p getParams) (getResult, error) {
	var data getResult
	err := s.db.
		QueryRowContext(ctx, getSQL, p.ID, p.OwnerID).
		Scan(&data.ID, &data.Title, &data.Description, &data.CreatedAt, &data.UpdatedAt, &data.ChangeNumber, &data.LatestChange)
	if errors.Is(err, sql.ErrNoRows) {
		return data, kit.ErrNotFound
	}
	if err != nil {
		return getResult{}, fmt.Errorf("get: %w", err)
	}
	return data, nil
}
