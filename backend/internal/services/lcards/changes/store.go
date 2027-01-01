package changes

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

//go:embed changes_since.sql
var changesSinceSQL string

// Store reads the changes to learning cards from the database.
type Store struct {
	db *sql.DB
}

// NewStore returns a Store that uses db.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

type listChangesParams struct {
	OwnerID string
	Since   int64
	Limit   int
}

type changedCard struct {
	ID          string
	Title       string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// ChangeNumber is the number of the card's last change (ADR 0080).
	ChangeNumber int64
}

type deletedCard struct {
	ID string
	// ChangeNumber is the number of the card's deletion.
	ChangeNumber int64
}

type listChangesResult struct {
	// Changed are the cards created or updated, and Deleted those deleted, each
	// in the order of their change numbers. A card is in only one of them.
	Changed []changedCard
	Deleted []deletedCard
	// Reload is whether the changes can't be told, so there are none here.
	Reload bool
	// LatestChange is the number of the owner's latest change, read with the
	// cards, or 0 when there was none.
	LatestChange int64
}

// ListChanges returns the changes to p.OwnerID's cards after the change
// p.Since: each card once, as it is now, or its ID and its deletion's number
// when it's deleted. It says to reload instead when a card deleted after
// p.Since was removed for good, so its deletion can't be told, or when more
// than p.Limit cards were created, updated or deleted. The number of the
// owner's latest change is read from the same snapshot, so the answer has every
// change up to it (ADR 0080).
func (s *Store) ListChanges(ctx context.Context, p listChangesParams) (listChangesResult, error) {
	// Both queries see the moment of the first one. At the default level, each
	// statement sees what was committed before it, so the two could be from
	// different moments, and a card that the cleanup job removes in between
	// would be missed.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return listChangesResult{}, fmt.Errorf("begin: %w", err)
	}
	// It only reads, so there's nothing to commit.
	defer func() { _ = tx.Rollback() }()

	// Both stay 0 when the owner has no counter, having never changed a card.
	var latest, latestRemoved int64
	err = tx.QueryRowContext(ctx, latestChangeSQL, p.OwnerID).Scan(&latest, &latestRemoved)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return listChangesResult{}, fmt.Errorf("find latest change: %w", err)
	}
	if p.Since < latestRemoved {
		return listChangesResult{Reload: true, LatestChange: latest}, nil
	}

	// Fetch one extra row to learn whether there are more cards than that.
	rows, err := tx.QueryContext(ctx, changesSinceSQL, p.OwnerID, p.Since, p.Limit+1)
	if err != nil {
		return listChangesResult{}, fmt.Errorf("query: %w", err)
	}
	defer rows.Close()

	data := listChangesResult{LatestChange: latest}
	for rows.Next() {
		var card changedCard
		var deleted bool
		if err := rows.Scan(
			&card.ID, &card.Title, &card.Description, &card.CreatedAt, &card.UpdatedAt, &card.ChangeNumber, &deleted,
		); err != nil {
			return listChangesResult{}, fmt.Errorf("scan: %w", err)
		}
		if deleted {
			data.Deleted = append(data.Deleted, deletedCard{ID: card.ID, ChangeNumber: card.ChangeNumber})
			continue
		}
		data.Changed = append(data.Changed, card)
	}
	if err := rows.Err(); err != nil {
		return listChangesResult{}, fmt.Errorf("iterate: %w", err)
	}

	if len(data.Changed)+len(data.Deleted) > p.Limit {
		return listChangesResult{Reload: true, LatestChange: latest}, nil
	}
	return data, nil
}
