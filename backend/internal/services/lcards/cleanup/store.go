package cleanup

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"
)

//go:embed lock_counters.sql
var lockCountersSQL string

//go:embed remove_deleted.sql
var removeDeletedSQL string

// Store removes deleted learning cards from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

type removeDeletedParams struct {
	// Before is the time before which a card was deleted.
	Before time.Time
	// Limit is how many cards to remove at most.
	Limit int
}

// RemoveDeleted removes the cards deleted before p.Before, those deleted
// longest ago first, at most p.Limit of them, and records per owner the
// number of the latest change whose card it removed, in the same transaction,
// so no client is told of changes that lack a removed card's deletion (ADR
// 0080). Removing none isn't an error.
func (s *Store) RemoveDeleted(ctx context.Context, p removeDeletedParams) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("remove deleted cards: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	ownerIDs, err := lockCounters(ctx, tx, p)
	if err != nil {
		return fmt.Errorf("remove deleted cards: lock counters: %w", err)
	}
	if len(ownerIDs) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, removeDeletedSQL, p.Before, ownerIDs, p.Limit); err != nil {
		return fmt.Errorf("remove deleted cards: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("remove deleted cards: commit: %w", err)
	}
	return nil
}

// lockCounters locks the counters of the owners whose cards p is about, and
// returns the owners' IDs.
func lockCounters(ctx context.Context, tx *sql.Tx, p removeDeletedParams) ([]string, error) {
	rows, err := tx.QueryContext(ctx, lockCountersSQL, p.Before, p.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ownerIDs []string
	for rows.Next() {
		var ownerID string
		if err := rows.Scan(&ownerID); err != nil {
			return nil, fmt.Errorf("scan: %w", err)
		}
		ownerIDs = append(ownerIDs, ownerID)
	}
	return ownerIDs, rows.Err()
}
