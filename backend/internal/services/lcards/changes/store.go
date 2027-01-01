package changes

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"
)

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

type sinceParams struct {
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

type sinceResult struct {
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

// Since returns what changed in p.OwnerID's cards after the change p.Since:
// each card once, as it is now, or its ID when it's deleted. It says to reload
// instead when a card deleted after p.Since was removed for good since, so its
// deletion can't be told, or when more than p.Limit cards changed, deleted ones
// included (ADR 0080).
func (s *Store) Since(ctx context.Context, p sinceParams) (sinceResult, error) {
	// Fetch one extra row to learn whether more cards changed.
	rows, err := s.db.QueryContext(ctx, changesSinceSQL, p.OwnerID, p.Since, p.Limit+1)
	if err != nil {
		return sinceResult{}, fmt.Errorf("query: %w", err)
	}
	defer rows.Close()

	var data sinceResult
	var removed int64
	for rows.Next() {
		var id, title, description sql.Null[string]
		var createdAt, updatedAt sql.Null[time.Time]
		var number sql.Null[int64]
		var deleted bool
		if err := rows.Scan(
			&data.LatestChange, &removed, &id, &title, &description, &createdAt, &updatedAt, &number, &deleted,
		); err != nil {
			return sinceResult{}, fmt.Errorf("scan: %w", err)
		}
		if !id.Valid {
			continue
		}
		if deleted {
			data.DeletedIDs = append(data.DeletedIDs, id.V)
			continue
		}
		data.Cards = append(data.Cards, changedCard{
			ID:           id.V,
			Title:        title.V,
			Description:  description.V,
			CreatedAt:    createdAt.V,
			UpdatedAt:    updatedAt.V,
			ChangeNumber: number.V,
		})
	}
	if err := rows.Err(); err != nil {
		return sinceResult{}, fmt.Errorf("iterate: %w", err)
	}

	if p.Since < removed || len(data.Cards)+len(data.DeletedIDs) > p.Limit {
		return sinceResult{Reload: true, LatestChange: data.LatestChange}, nil
	}
	return data, nil
}
