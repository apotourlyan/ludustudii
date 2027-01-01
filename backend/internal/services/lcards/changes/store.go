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

type listChangesResult struct {
	// Cards are the cards created or updated, and DeletedIDs the IDs of those
	// deleted, in the order of their last changes.
	Cards      []changedCard
	DeletedIDs []string
	// Reload is whether the changes can't be told, so there are none here.
	Reload bool
	// LatestChange is the number of the owner's latest change, read with the
	// cards, or 0 when there was none.
	LatestChange int64
}

// ListChanges returns what changed in p.OwnerID's cards after the change
// p.Since: each card once, as it is now, or its ID when it's deleted. It says
// to reload instead when a card deleted after p.Since was removed for good, so
// its deletion can't be told, or when more than p.Limit cards changed, deleted
// ones included. The number of the owner's latest change is read from the same
// snapshot, so the answer has every change up to it (ADR 0080).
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

	latest, latestRemoved, err := latestChange(ctx, tx, p.OwnerID)
	if err != nil {
		return listChangesResult{}, fmt.Errorf("find latest change: %w", err)
	}

	// Fetch one extra row to learn whether more cards changed.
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
			data.DeletedIDs = append(data.DeletedIDs, card.ID)
			continue
		}
		data.Cards = append(data.Cards, card)
	}
	if err := rows.Err(); err != nil {
		return listChangesResult{}, fmt.Errorf("iterate: %w", err)
	}

	if p.Since < latestRemoved || len(data.Cards)+len(data.DeletedIDs) > p.Limit {
		return listChangesResult{Reload: true, LatestChange: latest}, nil
	}
	return data, nil
}

// latestChange returns the number of ownerID's latest change, and the number
// of their latest change whose card was removed for good. Each is 0 when there
// was none, as when the owner has no counter.
func latestChange(ctx context.Context, tx *sql.Tx, ownerID string) (latest, latestRemoved int64, err error) {
	err = tx.QueryRowContext(ctx, latestChangeSQL, ownerID).Scan(&latest, &latestRemoved)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	return latest, latestRemoved, err
}
