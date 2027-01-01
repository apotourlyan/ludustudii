package latestchange

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
)

//go:embed latest_change.sql
var latestChangeSQL string

// Store reads the owners' counters from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// LatestChange returns the number of ownerID's latest change, or 0 when
// there was none.
func (s *Store) LatestChange(ctx context.Context, ownerID string) (int64, error) {
	var number int64
	err := s.db.QueryRowContext(ctx, latestChangeSQL, ownerID).Scan(&number)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find latest change: %w", err)
	}
	return number, nil
}
