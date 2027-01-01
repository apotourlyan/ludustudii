// Package lcardstest puts learning cards in the database for tests, without
// the service. It is apart from testkit because its SQL is lcards' own.
package lcardstest

import (
	"context"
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

// querier is a database or a transaction on it.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// InsertCard inserts c as the owner's next change (ADR 0080), and returns
// the change's number: 1 for the first, 2 for the second.
func InsertCard(t *testing.T, db querier, c Card) int64 {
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

// InsertCardDuring runs read, and inserts c just before read's first query on
// the cards: it locks their table, and inserts c once that query waits for it.
// It returns when read has. read runs in a goroutine of its own, so it must not
// end the test, as t.Fatal does.
func InsertCardDuring(t *testing.T, db *sql.DB, c Card, read func()) {
	t.Helper()
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(t.Context(), `LOCK TABLE learning_cards IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatalf("lock the cards: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		read()
	}()
	WaitForBlocked(t, db)
	InsertCard(t, tx, c)
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	<-done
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

// AssertUpdatesCounter runs change, and fails the test unless it moved the
// updated_at of ownerID's counter and left its created_at. It sets both an hour
// back first, so that they differ from change's now(). The owner needs a
// counter, which their first card makes.
func AssertUpdatesCounter(t *testing.T, db *sql.DB, ownerID string, change func()) {
	t.Helper()
	var before, createdAt, updatedAt time.Time
	if err := db.QueryRowContext(t.Context(), `
		UPDATE learning_card_counters
		SET created_at = now() - interval '1 hour', updated_at = now() - interval '1 hour'
		WHERE owner_id = $1
		RETURNING created_at`, ownerID,
	).Scan(&before); err != nil {
		t.Fatalf("set the counter's times: %v", err)
	}

	change()

	if err := db.QueryRowContext(t.Context(),
		`SELECT created_at, updated_at FROM learning_card_counters WHERE owner_id = $1`, ownerID,
	).Scan(&createdAt, &updatedAt); err != nil {
		t.Fatalf("query the counter's times: %v", err)
	}
	if !createdAt.Equal(before) {
		t.Errorf("counter's created_at: got %v, want %v unchanged", createdAt, before)
	}
	if !updatedAt.After(before) {
		t.Errorf("counter's updated_at: got %v, want after %v", updatedAt, before)
	}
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
