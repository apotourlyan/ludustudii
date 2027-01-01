//go:build integration

package cleanup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/lcardstest"
)

// The users whose cards the tests keep apart.
const (
	owner = "019a0000-0000-7000-8000-000000000001"
	other = "019a0000-0000-7000-8000-000000000002"
	third = "019a0000-0000-7000-8000-000000000003"
)

// before is the time before which the tests' runs remove deleted cards.
var before = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

// cardID returns the ID of the test's card n, from 0 to 4095.
func cardID(n int) string {
	return fmt.Sprintf("01a1730e-199d-7f9f-b59d-3bcd6f840%03x", n)
}

// insertCard inserts card n, titled with its number, owned by ownerID.
func insertCard(t *testing.T, db *sql.DB, ownerID string, n int) {
	t.Helper()
	lcardstest.InsertCard(t, db, lcardstest.Card{
		ID: cardID(n), OwnerID: ownerID, Title: strconv.Itoa(n), Description: "Description",
	})
}

// deleteCard marks card n, owned by ownerID, deleted at the given time, as
// the owner's next change.
func deleteCard(t *testing.T, db *sql.DB, ownerID string, n int, at time.Time) {
	t.Helper()
	lcardstest.DeleteCard(t, db, ownerID, cardID(n))
	if _, err := db.ExecContext(t.Context(),
		`UPDATE learning_cards SET deleted_at = $2 WHERE id = $1`, cardID(n), at,
	); err != nil {
		t.Fatalf("set the time of the deletion: %v", err)
	}
}

// left returns the titles of the cards still in the database, deleted or not.
func left(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), `SELECT title FROM learning_cards ORDER BY id`)
	if err != nil {
		t.Fatalf("query cards: %v", err)
	}
	defer rows.Close()
	var titles []string
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			t.Fatalf("scan: %v", err)
		}
		titles = append(titles, title)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate: %v", err)
	}
	return titles
}

// latestRemovedChange returns the number of ownerID's latest change whose card
// was removed.
func latestRemovedChange(t *testing.T, db *sql.DB, ownerID string) int64 {
	t.Helper()
	var number int64
	if err := db.QueryRowContext(t.Context(),
		`SELECT latest_removed_change FROM learning_card_counters WHERE owner_id = $1`, ownerID,
	).Scan(&number); err != nil {
		t.Fatalf("query latest removed change: %v", err)
	}
	return number
}

// RemoveDeleted removes the cards deleted before the time, of every owner,
// keeps those deleted at it or later and those that aren't deleted, and
// records the number of each owner's latest change whose card it removed.
// Running it again changes nothing.
func TestStore_RemoveDeleted(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	for n := range 4 {
		insertCard(t, db, owner, n) // Changes 1 to 4.
	}
	insertCard(t, db, other, 4)                                // The other owner's change 1.
	insertCard(t, db, third, 5)                                // The third owner's change 1.
	deleteCard(t, db, owner, 1, before.Add(-time.Microsecond)) // Change 5.
	deleteCard(t, db, owner, 0, before.Add(-time.Hour))        // Change 6.
	deleteCard(t, db, owner, 2, before)                        // Change 7.
	deleteCard(t, db, other, 4, before.Add(-time.Hour))        // The other owner's change 2.

	for _, run := range []string{"first", "second"} {
		if err := s.RemoveDeleted(t.Context(), removeDeletedParams{Before: before, Limit: 100}); err != nil {
			t.Fatalf("%s run: %v", run, err)
		}
		if got, want := left(t, db), []string{"2", "3", "5"}; !slices.Equal(got, want) {
			t.Errorf("%s run: cards left: got %v, want %v", run, got, want)
		}
		for ownerID, want := range map[string]int64{owner: 6, other: 2, third: 0} {
			if got := latestRemovedChange(t, db, ownerID); got != want {
				t.Errorf("%s run: latest removed change of %s: got %d, want %d", run, ownerID, got, want)
			}
		}
	}
	if got := lcardstest.LatestChange(t, db, owner); got != 7 {
		t.Errorf("latest change: got %d, want the last deletion's 7", got)
	}
}

// A run removes at most the limit, those deleted longest ago first, and the
// next ones the rest. The latest removed change never goes back, though a later
// run removes the card of an earlier one.
func TestStore_RemoveDeleted_Batches(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	for n := range 3 {
		insertCard(t, db, owner, n) // Changes 1 to 3.
	}
	deleteCard(t, db, owner, 0, before.Add(-time.Hour))   // Change 4.
	deleteCard(t, db, owner, 1, before.Add(-3*time.Hour)) // Change 5.
	deleteCard(t, db, owner, 2, before.Add(-2*time.Hour)) // Change 6.

	for _, tt := range []struct {
		left                []string
		latestRemovedChange int64
	}{{[]string{"0"}, 6}, {nil, 6}} {
		if err := s.RemoveDeleted(t.Context(), removeDeletedParams{Before: before, Limit: 2}); err != nil {
			t.Fatalf("remove: %v", err)
		}
		if got := left(t, db); !slices.Equal(got, tt.left) {
			t.Errorf("cards left: got %v, want %v", got, tt.left)
		}
		if got := latestRemovedChange(t, db, owner); got != tt.latestRemovedChange {
			t.Errorf("latest removed change: got %d, want %d", got, tt.latestRemovedChange)
		}
	}
}

// Runs at once, as every instance runs the job, and the owners' writes
// meanwhile, don't deadlock, and together remove every card once.
func TestStore_RemoveDeleted_AtOnce(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	const cards = 60
	owners := []string{owner, other, third}
	for n := range cards {
		insertCard(t, db, owners[n%len(owners)], n)
	}
	for n := range cards {
		deleteCard(t, db, owners[n%len(owners)], n, before.Add(-time.Duration(n+1)*time.Minute))
	}

	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range errs {
		wg.Go(func() {
			errs[i] = s.RemoveDeleted(t.Context(), removeDeletedParams{Before: before, Limit: cards / 2})
		})
	}
	for i, o := range owners {
		wg.Go(func() { insertCard(t, db, o, cards+i) })
	}
	wg.Wait()

	if err := errors.Join(errs...); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if got, want := left(t, db), []string{"60", "61", "62"}; !slices.Equal(got, want) {
		t.Errorf("cards left: got %v, want only the new %v", got, want)
	}
	for _, o := range owners {
		if got := latestRemovedChange(t, db, o); got != 40 {
			t.Errorf("latest removed change of %s: got %d, want its last deletion's 40", o, got)
		}
	}
}

// A transaction that holds the owner's counter makes a run wait before it
// touches the owner's deleted card, as it makes every write wait, so they can't
// deadlock (ADR 0080).
func TestStore_RemoveDeleted_TakesTheCountersFirst(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	insertCard(t, db, owner, 0)
	deleteCard(t, db, owner, 0, before.Add(-time.Hour))

	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(t.Context(),
		`SELECT 1 FROM learning_card_counters WHERE owner_id = $1 FOR UPDATE`, owner,
	); err != nil {
		t.Fatalf("lock the counter: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- s.RemoveDeleted(t.Context(), removeDeletedParams{Before: before, Limit: 1}) }()
	lcardstest.WaitForBlocked(t, db)

	// Were the card already locked, this would fail at once.
	if _, err := tx.ExecContext(t.Context(),
		`SELECT 1 FROM learning_cards WHERE id = $1 FOR UPDATE NOWAIT`, cardID(0),
	); err != nil {
		t.Errorf("lock the card: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	if err := <-done; err != nil {
		t.Fatalf("remove: %v", err)
	}
	if got := left(t, db); len(got) != 0 {
		t.Errorf("cards left: got %v, want none", got)
	}
}

// A run moves the updated_at of the counter of an owner whose card it removes,
// and keeps its created_at.
func TestStore_RemoveDeleted_CounterTimestamps(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	insertCard(t, db, owner, 0)
	deleteCard(t, db, owner, 0, before.Add(-time.Hour))

	lcardstest.AssertUpdatesCounter(t, db, owner, func() {
		if err := s.RemoveDeleted(t.Context(), removeDeletedParams{Before: before, Limit: 1}); err != nil {
			t.Fatalf("remove: %v", err)
		}
	})
}

func TestStore_RemoveDeleted_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := NewStore(testkit.NewDB(t)).RemoveDeleted(ctx, removeDeletedParams{Before: before, Limit: 1})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}
