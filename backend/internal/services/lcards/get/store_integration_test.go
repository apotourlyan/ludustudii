//go:build integration

package get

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

// insertCard inserts card as it is, timestamps included, owned by ownerID,
// whose next change it is: a card's ChangeNumber says which.
func insertCard(t *testing.T, db *sql.DB, ownerID string, card getResult) {
	t.Helper()
	number := lcardstest.InsertCard(t, db, lcardstest.Card{
		ID: card.ID, OwnerID: ownerID, Title: card.Title, Description: card.Description,
		CreatedAt: card.CreatedAt, UpdatedAt: card.UpdatedAt,
	})
	if number != card.ChangeNumber {
		t.Fatalf("inserted card %s: got change number %d, want %d", card.ID, number, card.ChangeNumber)
	}
}

func TestStore_Get(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	// The timestamps all differ, so a row that gets the other card's or
	// swaps its own fails the comparison. The card isn't the owner's latest
	// change, so its number and the owner's differ too.
	another := getResult{
		ID:           "01a1730e-199d-7f9f-b59d-3bcd6f84066a",
		Title:        "Title 1",
		Description:  "Description 1",
		CreatedAt:    time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC),
		UpdatedAt:    time.Date(2026, 11, 18, 9, 5, 0, 0, time.UTC),
		ChangeNumber: 2,
	}
	want := getResult{
		ID:           "01a1730e-199d-7f9f-b59d-3bcd6f84066b",
		Title:        "Title 2",
		Description:  "Description 2",
		CreatedAt:    time.Date(2026, 11, 18, 10, 0, 0, 123456000, time.UTC),
		UpdatedAt:    time.Date(2026, 11, 18, 10, 30, 0, 654321000, time.UTC),
		ChangeNumber: 1,
		LatestChange: 2,
	}
	insertCard(t, db, owner, want)
	insertCard(t, db, owner, another)

	got, err := s.Get(t.Context(), getParams{ID: want.ID, OwnerID: owner})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The driver may return the timestamps in another location; the instant
	// is what counts.
	got.CreatedAt = got.CreatedAt.UTC()
	got.UpdatedAt = got.UpdatedAt.UTC()
	if got != want {
		t.Errorf("row: got %+v, want %+v", got, want)
	}
}

func TestStore_Get_NotFound(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	_, err := s.Get(t.Context(), getParams{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", OwnerID: owner})
	if !errors.Is(err, kit.ErrNotFound) {
		t.Errorf("err: got %v, want %v", err, kit.ErrNotFound)
	}
}

// Someone else's card is not found, exactly like one that doesn't exist
// (ADR 0055).
func TestStore_Get_OtherOwner(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	card := getResult{
		ID:           "01a1730e-199d-7f9f-b59d-3bcd6f84066c",
		Title:        "Title",
		Description:  "Description",
		CreatedAt:    time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC),
		UpdatedAt:    time.Date(2026, 11, 18, 10, 30, 0, 0, time.UTC),
		ChangeNumber: 1,
	}
	insertCard(t, db, owner, card)

	_, err := s.Get(t.Context(), getParams{ID: card.ID, OwnerID: other})
	if !errors.Is(err, kit.ErrNotFound) {
		t.Errorf("err: got %v, want %v", err, kit.ErrNotFound)
	}
}

// A deleted card is not found, though its row is still there (ADR 0080).
func TestStore_Get_Deleted(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	lcardstest.InsertCard(t, db, lcardstest.Card{ID: id, OwnerID: owner, Title: "Title", Description: "Description"})
	lcardstest.DeleteCard(t, db, owner, id)

	_, err := s.Get(t.Context(), getParams{ID: id, OwnerID: owner})
	if !errors.Is(err, kit.ErrNotFound) {
		t.Errorf("err: got %v, want %v", err, kit.ErrNotFound)
	}
}

// TestStore_Get_RejectsNonUUID pins that learning_cards.id is a UUID column
// rather than TEXT (which would return kit.ErrNotFound instead of 22P02).
func TestStore_Get_RejectsNonUUID(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	_, err := s.Get(t.Context(), getParams{ID: "not-a-uuid", OwnerID: owner})
	testkit.AssertPgCode(t, err, testkit.PgCodeInvalidTextRepresentation)
}

func TestStore_Get_CanceledContext(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := s.Get(ctx, getParams{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", OwnerID: owner})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}
