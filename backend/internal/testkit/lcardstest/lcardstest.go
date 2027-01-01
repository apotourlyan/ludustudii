// Package lcardstest puts learning cards in the database for tests, without
// the service. It is apart from testkit because its SQL is lcards' own.
package lcardstest

import (
	"database/sql"
	"errors"
	"testing"
	"time"
)

// Card is a learning card that InsertCard inserts.
type Card struct {
	ID          string
	OwnerID     string
	Title       string
	Description string
	// CreatedAt and UpdatedAt are the database's now() when they're zero.
	CreatedAt time.Time
	UpdatedAt time.Time
}

// InsertCard inserts c as the owner's next change (ADR 0080), and returns
// the change's number: 1 for the first, 2 for the second.
func InsertCard(t *testing.T, db *sql.DB, c Card) int64 {
	t.Helper()
	var number int64
	err := db.QueryRowContext(t.Context(), `
		WITH counter AS (
			INSERT INTO learning_card_counters (owner_id, latest_change, created_at, updated_at)
			VALUES ($2, 1, now(), now())
			ON CONFLICT (owner_id) DO UPDATE
			SET latest_change = learning_card_counters.latest_change + 1, updated_at = now()
			RETURNING latest_change
		)
		INSERT INTO learning_cards (id, owner_id, title, description, created_at, updated_at, change_number)
		SELECT $1, $2, $3, $4, coalesce($5, now()), coalesce($6, now()), latest_change
		FROM counter
		RETURNING change_number`,
		c.ID, c.OwnerID, c.Title, c.Description, orNow(c.CreatedAt), orNow(c.UpdatedAt),
	).Scan(&number)
	if err != nil {
		t.Fatalf("insert card: %v", err)
	}
	return number
}

// DeleteCard marks card id, which ownerID owns, deleted, as the owner's next
// change, and returns the change's number.
func DeleteCard(t *testing.T, db *sql.DB, ownerID, id string) int64 {
	t.Helper()
	var number int64
	err := db.QueryRowContext(t.Context(), `
		WITH counter AS (
			UPDATE learning_card_counters
			SET latest_change = latest_change + 1, updated_at = now()
			WHERE owner_id = $1
			RETURNING latest_change
		)
		UPDATE learning_cards
		SET deleted_at = now(), updated_at = now(), change_number = latest_change
		FROM counter
		WHERE id = $2 AND owner_id = $1
		RETURNING change_number`, ownerID, id,
	).Scan(&number)
	if err != nil {
		t.Fatalf("delete card %s: %v", id, err)
	}
	return number
}

// orNow returns t as a query's argument, NULL when it's zero.
func orNow(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t, Valid: !t.IsZero()}
}

// LatestChange returns the number of ownerID's latest change, or 0 when there
// was none.
func LatestChange(t *testing.T, db *sql.DB, ownerID string) int64 {
	t.Helper()
	var number int64
	err := db.QueryRowContext(t.Context(),
		`SELECT latest_change FROM learning_card_counters WHERE owner_id = $1`, ownerID,
	).Scan(&number)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("query latest change: %v", err)
	}
	return number
}

// WaitForBlocked returns once a query on db waits for a lock that another
// transaction holds. It fails the test if none does within 10 seconds.
func WaitForBlocked(t *testing.T, db *sql.DB) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var blocked bool
		err := db.QueryRowContext(t.Context(), `
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE datname = current_database() AND wait_event_type = 'Lock'
			)`,
		).Scan(&blocked)
		if err != nil {
			t.Fatalf("query blocked queries: %v", err)
		}
		if blocked {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no query waits for a lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
