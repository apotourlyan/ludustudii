//go:build integration

package changes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/lcardstest"
)

// owner and other are the two users whose cards the tests keep apart.
const (
	owner = "019a0000-0000-7000-8000-000000000001"
	other = "019a0000-0000-7000-8000-000000000002"
)

// cardID returns the ID of the test's card n, from 0 to 4095.
func cardID(n int) string {
	return fmt.Sprintf("01a1730e-199d-7f9f-b59d-3bcd6f840%03x", n)
}

// insertCard inserts card n, owned by ownerID, as its next change, and
// returns the card as ListChanges does.
func insertCard(t *testing.T, db *sql.DB, ownerID string, n int) changedCard {
	t.Helper()
	// The timestamps differ, so a row that swaps them fails the comparison.
	card := changedCard{
		ID:          cardID(n),
		Title:       fmt.Sprintf("Title %d", n),
		Description: fmt.Sprintf("Description %d", n),
		CreatedAt:   time.Date(2026, 11, 18, 9, 0, n, 0, time.UTC),
		UpdatedAt:   time.Date(2026, 11, 18, 9, 30, n, 0, time.UTC),
	}
	card.ChangeNumber = lcardstest.InsertCard(t, db, lcardstest.Card{
		ID: card.ID, OwnerID: ownerID, Title: card.Title, Description: card.Description,
		CreatedAt: card.CreatedAt, UpdatedAt: card.UpdatedAt,
	})
	return card
}

// listChanges returns what ListChanges returns for ownerID, with the
// timestamps in UTC, so they compare whatever location the driver returns them
// in.
func listChanges(t *testing.T, s *Store, ownerID string, number int64, limit int) listChangesResult {
	t.Helper()
	got, err := s.ListChanges(t.Context(), listChangesParams{OwnerID: ownerID, Since: number, Limit: limit})
	if err != nil {
		t.Fatalf("since %d: %v", number, err)
	}
	return inUTC(got)
}

// inUTC returns r with its cards' timestamps in UTC.
func inUTC(r listChangesResult) listChangesResult {
	for i := range r.Changed {
		r.Changed[i].CreatedAt = r.Changed[i].CreatedAt.UTC()
		r.Changed[i].UpdatedAt = r.Changed[i].UpdatedAt.UTC()
	}
	return r
}

// ListChanges returns the owner's cards created or updated after the number,
// and the IDs of those deleted after it, each with its last change's number,
// and never another owner's. Another owner's changes don't move the number
// either.
func TestStore_ListChanges(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	first := insertCard(t, db, owner, 1)          // Change 1.
	second := insertCard(t, db, owner, 2)         // Change 2, moved to 5 below.
	third := insertCard(t, db, owner, 3)          // Change 3.
	lcardstest.DeleteCard(t, db, owner, first.ID) // Change 4.
	others := insertCard(t, db, other, 4)         // The other owner's change 1.
	if _, err := db.ExecContext(t.Context(), `
		WITH counter AS (
			UPDATE learning_card_counters SET latest_change = latest_change + 1
			WHERE owner_id = $1 RETURNING latest_change
		)
		UPDATE learning_cards SET change_number = latest_change FROM counter WHERE id = $2`,
		owner, second.ID,
	); err != nil {
		t.Fatalf("change the second card: %v", err)
	}
	second.ChangeNumber = 5

	deleted := []deletedCard{{ID: first.ID, ChangeNumber: 4}}
	for _, tt := range []struct {
		name    string
		ownerID string
		since   int64
		want    listChangesResult
	}{
		{"before the first", owner, 0, listChangesResult{Changed: []changedCard{third, second}, Deleted: deleted, LatestChange: 5}},
		{"before the deletion", owner, 3, listChangesResult{Changed: []changedCard{second}, Deleted: deleted, LatestChange: 5}},
		{"after the deletion", owner, 4, listChangesResult{Changed: []changedCard{second}, LatestChange: 5}},
		{"the last", owner, 5, listChangesResult{LatestChange: 5}},
		{"the other owner's", other, 0, listChangesResult{Changed: []changedCard{others}, LatestChange: 1}},
		{"a user without cards", "019a0000-0000-7000-8000-000000000003", 0, listChangesResult{}},
	} {
		if got := listChanges(t, s, tt.ownerID, tt.since, 100); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

// Deleted cards are in the order of their deletions, not of their creation, and
// one created after the number is only among the deleted.
func TestStore_ListChanges_DeletedOrder(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	for n := 1; n <= 3; n++ {
		insertCard(t, db, owner, n) // Changes 1 to 3.
	}
	for _, n := range []int{2, 3, 1} {
		lcardstest.DeleteCard(t, db, owner, cardID(n)) // Changes 4 to 6.
	}

	want := listChangesResult{
		Deleted: []deletedCard{
			{ID: cardID(2), ChangeNumber: 4}, {ID: cardID(3), ChangeNumber: 5}, {ID: cardID(1), ChangeNumber: 6},
		},
		LatestChange: 6,
	}
	if got := listChanges(t, s, owner, 2, 100); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// As many cards created, updated or deleted as the limit are told. One more,
// and the answer says to reload, without any of them, with the latest change's
// number.
func TestStore_ListChanges_Limit(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	insertCard(t, db, owner, 1)                    // Change 1, moved to 4 below.
	second := insertCard(t, db, owner, 2)          // Change 2.
	third := insertCard(t, db, owner, 3)           // Change 3.
	lcardstest.DeleteCard(t, db, owner, cardID(1)) // Change 4.

	want := listChangesResult{Changed: []changedCard{second, third}, Deleted: []deletedCard{{ID: cardID(1), ChangeNumber: 4}}, LatestChange: 4}
	if got := listChanges(t, s, owner, 0, 3); !reflect.DeepEqual(got, want) {
		t.Errorf("at the limit: got %+v, want %+v", got, want)
	}
	want = listChangesResult{Reload: true, LatestChange: 4}
	if got := listChanges(t, s, owner, 0, 2); !reflect.DeepEqual(got, want) {
		t.Errorf("over the limit: got %+v, want %+v", got, want)
	}
}

// Once a deleted card was removed for good, a client that doesn't know of its
// deletion is told to reload, since the deletion can't be told anymore. One
// that knows of it is told the changes after it.
func TestStore_ListChanges_Removed(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	insertCard(t, db, owner, 1)                    // Change 1.
	lcardstest.DeleteCard(t, db, owner, cardID(1)) // Change 2.
	third := insertCard(t, db, owner, 3)           // Change 3.
	insertCard(t, db, other, 4)                    // The other owner's change 1.
	if _, err := db.ExecContext(t.Context(), `DELETE FROM learning_cards WHERE id = $1`, cardID(1)); err != nil {
		t.Fatalf("remove the card: %v", err)
	}
	if _, err := db.ExecContext(t.Context(),
		`UPDATE learning_card_counters SET latest_removed_change = 2 WHERE owner_id = $1`, owner,
	); err != nil {
		t.Fatalf("record the removal: %v", err)
	}

	for number, want := range map[int64]listChangesResult{
		0: {Reload: true, LatestChange: 3},
		1: {Reload: true, LatestChange: 3},
		2: {Changed: []changedCard{third}, LatestChange: 3},
		3: {LatestChange: 3},
	} {
		if got := listChanges(t, s, owner, number, 100); !reflect.DeepEqual(got, want) {
			t.Errorf("since %d: got %+v, want %+v", number, got, want)
		}
	}
	if got := listChanges(t, s, other, 0, 100); got.Reload {
		t.Error("the other owner is told to reload")
	}
}

// A card saved after the number is read and before the cards are is in neither:
// both are from the same moment (ADR 0080).
func TestStore_ListChanges_SavedBetweenQueries(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	first := insertCard(t, db, owner, 1)

	var got listChangesResult
	var err error
	saved := lcardstest.Card{ID: cardID(2), OwnerID: owner, Title: "Saved", Description: "Saved"}
	lcardstest.InsertCardDuring(t, db, saved, func() {
		got, err = s.ListChanges(t.Context(), listChangesParams{OwnerID: owner, Limit: 100})
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := listChangesResult{Changed: []changedCard{first}, LatestChange: 1}
	if !reflect.DeepEqual(inUTC(got), want) {
		t.Errorf("changes: got %+v, want %+v", got, want)
	}
}

func TestStore_ListChanges_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewStore(testkit.NewDB(t)).ListChanges(ctx, listChangesParams{OwnerID: owner, Limit: 100})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}
