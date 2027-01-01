//go:build integration

package list

import (
	"context"
	"database/sql"
	"errors"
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

// insertCard inserts card as it is, timestamps included, owned by ownerID,
// whose next change it is: a card's ChangeNumber says which.
func insertCard(t *testing.T, db *sql.DB, ownerID string, card listCard) {
	t.Helper()
	number := lcardstest.InsertCard(t, db, lcardstest.Card{
		ID: card.ID, OwnerID: ownerID, Title: card.Title, Description: card.Description,
		CreatedAt: card.CreatedAt, UpdatedAt: card.UpdatedAt,
	})
	if number != card.ChangeNumber {
		t.Fatalf("inserted card %s: got change number %d, want %d", card.ID, number, card.ChangeNumber)
	}
}

// at returns the time of day on 2026-11-18 in UTC.
func at(hour, minute int) time.Time {
	return time.Date(2026, 11, 18, hour, minute, 0, 0, time.UTC)
}

// The cards' timestamps all differ, so a row that gets another card's or
// swaps its own fails the comparison. Their change numbers are the order
// seedABC inserts them in.
var (
	cardA = listCard{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066a", Title: "Title A", Description: "Description A", CreatedAt: at(9, 0), UpdatedAt: at(9, 30), ChangeNumber: 2}
	cardB = listCard{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066b", Title: "Title B", Description: "Description B", CreatedAt: at(10, 0), UpdatedAt: at(10, 45), ChangeNumber: 1}
	cardC = listCard{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", Title: "Title C", Description: "Description C", CreatedAt: at(11, 0), UpdatedAt: at(11, 0), ChangeNumber: 3}
)

// seedABC inserts owner's cards out of order to verify ORDER BY id DESC.
func seedABC(t *testing.T, db *sql.DB) {
	t.Helper()
	insertCard(t, db, owner, cardB)
	insertCard(t, db, owner, cardA)
	insertCard(t, db, owner, cardC)
}

// inUTC returns p with its rows' timestamps in UTC, so it compares with
// reflect.DeepEqual against rows built with time.UTC, whatever location the
// driver returns them in.
func inUTC(p listResult) listResult {
	for i := range p.Cards {
		p.Cards[i].CreatedAt = p.Cards[i].CreatedAt.UTC()
		p.Cards[i].UpdatedAt = p.Cards[i].UpdatedAt.UTC()
	}
	return p
}

func TestStore_List_Empty(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	got, err := s.List(t.Context(), listParams{OwnerID: owner, Limit: 20})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(got, listResult{}) {
		t.Errorf("page: got %+v, want empty, at change 0", got)
	}

	// A page after the last card is empty too, and has the number.
	seedABC(t, db)
	got, err = s.List(t.Context(), listParams{OwnerID: owner, Limit: 20, Cursor: cardA.ID})
	if err != nil {
		t.Fatalf("after the last card: unexpected error: %v", err)
	}
	if want := (listResult{LatestChange: 3}); !reflect.DeepEqual(got, want) {
		t.Errorf("page after the last card: got %+v, want %+v", got, want)
	}
}

func TestStore_List_OrderedByIDDesc(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	seedABC(t, db)

	got, err := s.List(t.Context(), listParams{OwnerID: owner, Limit: 20})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := listResult{Cards: []listCard{cardC, cardB, cardA}, LatestChange: 3}
	if !reflect.DeepEqual(inUTC(got), want) {
		t.Errorf("page: got %+v, want %+v", got, want)
	}
}

func TestStore_List_Pages(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	seedABC(t, db)

	first, err := s.List(t.Context(), listParams{OwnerID: owner, Limit: 2})
	if err != nil {
		t.Fatalf("first page: unexpected error: %v", err)
	}
	wantFirst := listResult{Cards: []listCard{cardC, cardB}, NextCursor: cardB.ID, LatestChange: 3}
	if !reflect.DeepEqual(inUTC(first), wantFirst) {
		t.Errorf("first page: got %+v, want %+v", first, wantFirst)
	}

	second, err := s.List(t.Context(), listParams{OwnerID: owner, Limit: 2, Cursor: first.NextCursor})
	if err != nil {
		t.Fatalf("second page: unexpected error: %v", err)
	}
	wantSecond := listResult{Cards: []listCard{cardA}, LatestChange: 3}
	if !reflect.DeepEqual(inUTC(second), wantSecond) {
		t.Errorf("second page: got %+v, want %+v", second, wantSecond)
	}
}

// Exactly Limit rows left means no further page, which proves the Limit+1
// check.
func TestStore_List_ExactlyLimit(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	seedABC(t, db)

	got, err := s.List(t.Context(), listParams{OwnerID: owner, Limit: 3})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := listResult{Cards: []listCard{cardC, cardB, cardA}, LatestChange: 3}
	if !reflect.DeepEqual(inUTC(got), want) {
		t.Errorf("page: got %+v, want %+v", got, want)
	}
}

// A deleted card is on no page, though its row is still there, and counts as
// none of a page's cards. Its deletion counts as the owner's latest change, and
// its ID still works as a cursor (ADR 0080).
func TestStore_List_Deleted(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	seedABC(t, db)
	lcardstest.DeleteCard(t, db, owner, cardB.ID)

	for name, tt := range map[string]struct {
		params listParams
		want   listResult
	}{
		"first page":        {listParams{Limit: 2}, listResult{Cards: []listCard{cardC, cardA}, LatestChange: 4}},
		"after a card":      {listParams{Limit: 1, Cursor: cardC.ID}, listResult{Cards: []listCard{cardA}, LatestChange: 4}},
		"after the deleted": {listParams{Limit: 2, Cursor: cardB.ID}, listResult{Cards: []listCard{cardA}, LatestChange: 4}},
	} {
		tt.params.OwnerID = owner
		got, err := s.List(t.Context(), tt.params)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		if !reflect.DeepEqual(inUTC(got), tt.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, tt.want)
		}
	}
}

// A card saved after the number is read and before the cards are is in neither:
// both are from the same moment, on the first page and on a later one (ADR
// 0080).
func TestStore_List_SavedBetweenQueries(t *testing.T) {
	t.Parallel()

	for name, cursor := range map[string]string{
		"first page":   "",
		"after a card": "01a1730e-199d-7f9f-b59d-3bcd6f84066f",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			db := testkit.NewDB(t)
			s := NewStore(db)
			seedABC(t, db)

			var got listResult
			var err error
			saved := lcardstest.Card{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066d", OwnerID: owner, Title: "Saved", Description: "Saved"}
			lcardstest.InsertCardDuring(t, db, saved, func() {
				got, err = s.List(t.Context(), listParams{OwnerID: owner, Limit: 20, Cursor: cursor})
			})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			want := listResult{Cards: []listCard{cardC, cardB, cardA}, LatestChange: 3}
			if !reflect.DeepEqual(inUTC(got), want) {
				t.Errorf("page: got %+v, want %+v", got, want)
			}
		})
	}
}

// The list holds only the owner's cards, on every page. The other owner has
// a card newer than all of the owner's and one older, so a first-page query
// without the filter lists the newer one, and a query after the cursor
// without it lists the older one.
func TestStore_List_OtherOwner(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	seedABC(t, db)
	insertCard(t, db, other, listCard{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066d", Title: "Newer", Description: "Newer", CreatedAt: at(12, 0), UpdatedAt: at(12, 0), ChangeNumber: 1})
	insertCard(t, db, other, listCard{ID: "01a1730e-199d-7f9f-b59d-3bcd6f840669", Title: "Older", Description: "Older", CreatedAt: at(8, 0), UpdatedAt: at(8, 0), ChangeNumber: 2})

	first, err := s.List(t.Context(), listParams{OwnerID: owner, Limit: 2})
	if err != nil {
		t.Fatalf("first page: unexpected error: %v", err)
	}
	wantFirst := listResult{Cards: []listCard{cardC, cardB}, NextCursor: cardB.ID, LatestChange: 3}
	if !reflect.DeepEqual(inUTC(first), wantFirst) {
		t.Errorf("first page: got %+v, want %+v", first, wantFirst)
	}

	second, err := s.List(t.Context(), listParams{OwnerID: owner, Limit: 2, Cursor: first.NextCursor})
	if err != nil {
		t.Fatalf("second page: unexpected error: %v", err)
	}
	wantSecond := listResult{Cards: []listCard{cardA}, LatestChange: 3}
	if !reflect.DeepEqual(inUTC(second), wantSecond) {
		t.Errorf("second page: got %+v, want %+v", second, wantSecond)
	}

	none, err := s.List(t.Context(), listParams{OwnerID: "019a0000-0000-7000-8000-000000000003", Limit: 20})
	if err != nil {
		t.Fatalf("third owner: unexpected error: %v", err)
	}
	if len(none.Cards) != 0 || none.NextCursor != "" {
		t.Errorf("third owner's page: got %+v, want empty", none)
	}
}

// Without the guard, 0 indexes data[-1] and -1 slices data[:-1]; both panic.
func TestStore_List_InvalidLimit(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	seedABC(t, db)

	for _, limit := range []int{0, -1} {
		got, err := s.List(t.Context(), listParams{OwnerID: owner, Limit: limit})
		if err == nil {
			t.Errorf("limit %d: got %v, want error", limit, err)
		}
		if !reflect.DeepEqual(got, listResult{}) {
			t.Errorf("limit %d: got %+v, want %+v", limit, got, listResult{})
		}
	}
}

func TestStore_List_CanceledContext(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := s.List(ctx, listParams{OwnerID: owner, Limit: 20})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}
