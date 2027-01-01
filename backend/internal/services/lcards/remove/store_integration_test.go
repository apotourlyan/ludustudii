//go:build integration

package remove

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/lcardstest"
)

// owner and other are the two users whose cards the tests keep apart.
const (
	owner = "019a0000-0000-7000-8000-000000000001"
	other = "019a0000-0000-7000-8000-000000000002"
)

// insertCard inserts a card owned by owner.
func insertCard(t *testing.T, db *sql.DB, id, title, description string) {
	t.Helper()
	lcardstest.InsertCard(t, db, lcardstest.Card{ID: id, OwnerID: owner, Title: title, Description: description})
}

// cardExists reports whether card id is there and isn't marked deleted.
func cardExists(t *testing.T, db *sql.DB, id string) bool {
	t.Helper()
	var exists bool
	err := db.QueryRowContext(t.Context(),
		`SELECT EXISTS (SELECT 1 FROM learning_cards WHERE id = $1 AND deleted_at IS NULL)`, id,
	).Scan(&exists)
	if err != nil {
		t.Fatalf("check card exists: %v", err)
	}
	return exists
}

// A deletion marks the owner's card, and no other, with its time and its
// number, and keeps the row for the clients that ask what was deleted. A card
// deleted before is not found, and keeps its first deletion's (ADR 0080).
func TestStore_Delete(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const (
		id1 = "01a1730e-199d-7f9f-b59d-3bcd6f84066a"
		id2 = "01a1730e-199d-7f9f-b59d-3bcd6f84066b"
	)
	insertCard(t, db, id1, "Title 1", "Description 1")
	insertCard(t, db, id2, "Title 2", "Description 2")

	type marked struct {
		DeletedAt    time.Time
		UpdatedAt    time.Time
		ChangeNumber int64
	}
	mark := func() marked {
		t.Helper()
		var got marked
		if err := db.QueryRowContext(t.Context(),
			`SELECT deleted_at, updated_at, change_number FROM learning_cards WHERE id = $1`, id1,
		).Scan(&got.DeletedAt, &got.UpdatedAt, &got.ChangeNumber); err != nil {
			t.Fatalf("query the deleted card: %v", err)
		}
		return got
	}

	number, err := s.Delete(t.Context(), deleteParams{ID: id1, OwnerID: owner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	first := mark()
	if first.DeletedAt.IsZero() || !first.UpdatedAt.Equal(first.DeletedAt) {
		t.Errorf("deleted card: got %+v, want updated_at set to deleted_at", first)
	}
	if first.ChangeNumber != number {
		t.Errorf("deleted card's number: got %d, want the returned %d", first.ChangeNumber, number)
	}
	if !cardExists(t, db, id2) {
		t.Errorf("other card %s was deleted", id2)
	}

	if _, err := s.Delete(t.Context(), deleteParams{ID: id1, OwnerID: owner}); !errors.Is(err, kit.ErrNotFound) {
		t.Errorf("second delete: got %v, want %v", err, kit.ErrNotFound)
	}
	if again := mark(); again != first {
		t.Errorf("after the second delete: got %+v, want unchanged %+v", again, first)
	}
}

func TestStore_Delete_NotFound(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	_, err := s.Delete(t.Context(), deleteParams{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", OwnerID: owner})
	if !errors.Is(err, kit.ErrNotFound) {
		t.Errorf("err: got %v, want %v", err, kit.ErrNotFound)
	}
}

// Someone else's card is not found, exactly like one that doesn't exist, and
// stays (ADR 0055).
func TestStore_Delete_OtherOwner(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	insertCard(t, db, id, "Title", "Description")

	_, err := s.Delete(t.Context(), deleteParams{ID: id, OwnerID: other})
	if !errors.Is(err, kit.ErrNotFound) {
		t.Errorf("err: got %v, want %v", err, kit.ErrNotFound)
	}
	if !cardExists(t, db, id) {
		t.Errorf("card %s was deleted by another owner", id)
	}
}

// TestStore_Delete_RejectsNonUUID pins that learning_cards.id is a UUID column
// rather than TEXT (which would return kit.ErrNotFound instead of 22P02). The
// owner has a card, so the query on the cards runs.
func TestStore_Delete_RejectsNonUUID(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	insertCard(t, db, "01a1730e-199d-7f9f-b59d-3bcd6f84066c", "Title", "Description")

	_, err := s.Delete(t.Context(), deleteParams{ID: "not-a-uuid", OwnerID: owner})
	testkit.AssertPgCode(t, err, testkit.PgCodeInvalidTextRepresentation)
}

func TestStore_Delete_CanceledContext(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := s.Delete(ctx, deleteParams{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", OwnerID: owner})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}

// A deletion takes the owner's next number and returns it. One that finds
// no card, someone else's or none at all, takes none, whether its user has
// cards or not (ADR 0080).
func TestStore_Delete_ChangeNumber(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const (
		id1    = "01a1730e-199d-7f9f-b59d-3bcd6f84066a"
		id2    = "01a1730e-199d-7f9f-b59d-3bcd6f84066b"
		others = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	)
	insertCard(t, db, id1, "Title", "Description")
	insertCard(t, db, id2, "Title", "Description")
	lcardstest.InsertCard(t, db, lcardstest.Card{ID: others, OwnerID: other, Title: "Title", Description: "Description"})

	got, err := s.Delete(t.Context(), deleteParams{ID: id1, OwnerID: owner})
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got != 3 {
		t.Errorf("number: got %d, want 3", got)
	}

	for _, p := range []deleteParams{
		{ID: id1, OwnerID: owner},
		{ID: others, OwnerID: owner},
		{ID: id2, OwnerID: "019a0000-0000-7000-8000-000000000003"},
	} {
		if _, err := s.Delete(t.Context(), p); !errors.Is(err, kit.ErrNotFound) {
			t.Fatalf("delete of %s by %s: got %v, want %v", p.ID, p.OwnerID, err, kit.ErrNotFound)
		}
	}
	for ownerID, want := range map[string]int64{owner: 3, other: 1, "019a0000-0000-7000-8000-000000000003": 0} {
		if got := lcardstest.LatestChange(t, db, ownerID); got != want {
			t.Errorf("latest change of %s: got %d, want %d", ownerID, got, want)
		}
	}
}

// A second transaction that holds the owner's counter makes a deletion wait
// before it touches the card, so writes that touch the same card can't
// deadlock, and one that takes a number later commits later (ADR 0080).
func TestStore_Delete_TakesTheNumberFirst(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	insertCard(t, db, id, "Title", "Description")

	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(t.Context(), nextChangeSQL, owner); err != nil {
		t.Fatalf("take a number: %v", err)
	}

	type result struct {
		number int64
		err    error
	}
	done := make(chan result, 1)
	go func() {
		number, err := s.Delete(t.Context(), deleteParams{ID: id, OwnerID: owner})
		done <- result{number, err}
	}()
	lcardstest.WaitForBlocked(t, db)

	// Were the card already locked, this would fail at once.
	if _, err := tx.ExecContext(t.Context(),
		`SELECT 1 FROM learning_cards WHERE id = $1 FOR UPDATE NOWAIT`, id,
	); err != nil {
		t.Errorf("lock the card: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	got := <-done
	if got.err != nil {
		t.Fatalf("unexpected error: %v", got.err)
	}
	if got.number != 3 {
		t.Errorf("number: got %d, want 3, after the one that held the counter", got.number)
	}
}

// A deletion moves the updated_at of the owner's counter, and keeps its
// created_at.
func TestStore_Delete_CounterTimestamps(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	insertCard(t, db, id, "Title", "Description")
	lcardstest.AssertUpdatesCounter(t, db, owner, func() {
		if _, err := s.Delete(t.Context(), deleteParams{ID: id, OwnerID: owner}); err != nil {
			t.Fatalf("delete: %v", err)
		}
	})
}
