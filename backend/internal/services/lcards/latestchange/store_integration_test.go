//go:build integration

package latestchange

import (
	"context"
	"errors"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/lcardstest"
)

// LatestChange returns the number of the owner's latest change, a deletion
// included, 0 for a user who never had a card, and never another owner's.
func TestStore_LatestChange(t *testing.T) {
	t.Parallel()

	const (
		owner = "019a0000-0000-7000-8000-000000000001"
		other = "019a0000-0000-7000-8000-000000000002"
		none  = "019a0000-0000-7000-8000-000000000003"
		card  = "01a1730e-199d-7f9f-b59d-3bcd6f84066a"
	)
	db := testkit.NewDB(t)
	s := NewStore(db)
	lcardstest.InsertCard(t, db, lcardstest.Card{ID: card, OwnerID: owner, Title: "Title", Description: "Description"})
	lcardstest.DeleteCard(t, db, owner, card)
	lcardstest.InsertCard(t, db, lcardstest.Card{
		ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066b", OwnerID: other, Title: "Title", Description: "Description",
	})

	for ownerID, want := range map[string]int64{owner: 2, other: 1, none: 0} {
		got, err := s.LatestChange(t.Context(), ownerID)
		if err != nil {
			t.Fatalf("%s: %v", ownerID, err)
		}
		if got != want {
			t.Errorf("%s: got %d, want %d", ownerID, got, want)
		}
	}
}

func TestStore_LatestChange_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewStore(testkit.NewDB(t)).LatestChange(ctx, "019a0000-0000-7000-8000-000000000001")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}
