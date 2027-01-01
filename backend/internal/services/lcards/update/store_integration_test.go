//go:build integration

package update

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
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

type cardRow struct {
	ID          string
	OwnerID     string
	Title       string
	Description string
}

func getCard(t *testing.T, db *sql.DB, id string) cardRow {
	t.Helper()
	var got cardRow
	err := db.QueryRowContext(t.Context(),
		`SELECT id, owner_id, title, description FROM learning_cards WHERE id = $1`, id,
	).Scan(&got.ID, &got.OwnerID, &got.Title, &got.Description)
	if err != nil {
		t.Fatalf("query card: %v", err)
	}
	return got
}

func TestStore_Update(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const (
		id1 = "01a1730e-199d-7f9f-b59d-3bcd6f84066a"
		id2 = "01a1730e-199d-7f9f-b59d-3bcd6f84066b"
	)
	another := updateParams{
		ID:          id1,
		OwnerID:     owner,
		Title:       "Other Title",
		Description: "Other Description",
	}
	insertCard(t, db, another.ID, another.Title, another.Description)
	insertCard(t, db, id2, "Old Title", "Old Description")

	want := updateParams{
		ID:          id2,
		OwnerID:     owner,
		Title:       "New Title",
		Description: "New Description",
	}
	if _, err := s.Update(t.Context(), want); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := getCard(t, db, id2); got != cardRow(want) {
		t.Errorf("updated card: got %+v, want %+v", got, want)
	}
	if got := getCard(t, db, id1); got != cardRow(another) {
		t.Errorf("other card: got %+v, want %+v", got, another)
	}
}

// Someone else's card is not found, exactly like one that doesn't exist, and
// stays as it was (ADR 0055).
func TestStore_Update_OtherOwner(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	insertCard(t, db, id, "Original Title", "Original Description")
	original := getCard(t, db, id)

	_, err := s.Update(t.Context(), updateParams{
		ID:          id,
		OwnerID:     other,
		Title:       "New Title",
		Description: "New Description",
	})
	if !errors.Is(err, kit.ErrNotFound) {
		t.Errorf("err: got %v, want %v", err, kit.ErrNotFound)
	}
	if got := getCard(t, db, id); got != original {
		t.Errorf("card: got %+v, want unchanged %+v", got, original)
	}
}

func TestStore_Update_MaxLengths(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	insertCard(t, db, id, "Old Title", "Old Description")

	want := updateParams{
		ID:          id,
		OwnerID:     owner,
		Title:       strings.Repeat("\u00E9", domain.TitleMaxLength),
		Description: strings.Repeat("\u00E9", domain.DescriptionMaxLength),
	}
	if _, err := s.Update(t.Context(), want); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := getCard(t, db, id); got != cardRow(want) {
		t.Errorf("row lengths: got (%d, %d), want (%d, %d)",
			utf8.RuneCountInString(got.Title), utf8.RuneCountInString(got.Description),
			utf8.RuneCountInString(want.Title), utf8.RuneCountInString(want.Description))
	}
}

func TestStore_Update_NotFound(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	_, err := s.Update(t.Context(), updateParams{
		ID:          "01a1730e-199d-7f9f-b59d-3bcd6f84066c",
		OwnerID:     owner,
		Title:       "Title",
		Description: "Description",
	})
	if !errors.Is(err, kit.ErrNotFound) {
		t.Errorf("err: got %v, want %v", err, kit.ErrNotFound)
	}
}

// A deleted card is not found, though its row is still there, and
// stays as it was (ADR 0080).
func TestStore_Update_Deleted(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	insertCard(t, db, id, "Original Title", "Original Description")
	original := getCard(t, db, id)
	deletion := lcardstest.DeleteCard(t, db, owner, id)

	_, err := s.Update(t.Context(), updateParams{ID: id, OwnerID: owner, Title: "New Title", Description: "New Description"})
	if !errors.Is(err, kit.ErrNotFound) {
		t.Errorf("err: got %v, want %v", err, kit.ErrNotFound)
	}
	if got := getCard(t, db, id); got != original {
		t.Errorf("card: got %+v, want unchanged %+v", got, original)
	}
	if got := lcardstest.LatestChange(t, db, owner); got != deletion {
		t.Errorf("latest change: got %d, want the deletion's %d", got, deletion)
	}
}

// TestStore_Update_RejectsNonUUID pins that learning_cards.id is a UUID column
// rather than TEXT (which would return kit.ErrNotFound instead of 22P02). The
// owner has a card, so the query on the cards runs.
func TestStore_Update_RejectsNonUUID(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	insertCard(t, db, "01a1730e-199d-7f9f-b59d-3bcd6f84066c", "Title", "Description")

	_, err := s.Update(t.Context(), updateParams{
		ID:          "not-a-uuid",
		OwnerID:     owner,
		Title:       "Title",
		Description: "Description",
	})
	testkit.AssertPgCode(t, err, testkit.PgCodeInvalidTextRepresentation)
}

func TestStore_Update_CheckConstraints(t *testing.T) {
	t.Parallel()

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"

	tests := []struct {
		name           string
		params         updateParams
		wantConstraint string
	}{
		{
			name: "empty title",
			params: updateParams{
				ID:          id,
				OwnerID:     owner,
				Title:       "",
				Description: "Description",
			},
			wantConstraint: "learning_cards_title_check",
		},
		{
			name: "title over max length",
			params: updateParams{
				ID:          id,
				OwnerID:     owner,
				Title:       strings.Repeat("a", domain.TitleMaxLength+1),
				Description: "Description",
			},
			wantConstraint: "learning_cards_title_check",
		},
		{
			name: "empty description",
			params: updateParams{
				ID:          id,
				OwnerID:     owner,
				Title:       "Title",
				Description: "",
			},
			wantConstraint: "learning_cards_description_check",
		},
		{
			name: "description over max length",
			params: updateParams{
				ID:          id,
				OwnerID:     owner,
				Title:       "Title",
				Description: strings.Repeat("a", domain.DescriptionMaxLength+1),
			},
			wantConstraint: "learning_cards_description_check",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := testkit.NewDB(t)
			s := NewStore(db)

			original := updateParams{
				ID:          id,
				OwnerID:     owner,
				Title:       "Original Title",
				Description: "Original Description",
			}
			insertCard(t, db, original.ID, original.Title, original.Description)

			_, err := s.Update(t.Context(), tt.params)
			testkit.AssertPgConstraint(t, err, tt.wantConstraint)

			if got := getCard(t, db, id); got != cardRow(original) {
				t.Errorf("card after failed update: got %+v, want %+v", got, original)
			}
		})
	}
}

func TestStore_Update_CanceledContext(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := s.Update(ctx, updateParams{
		ID:          "01a1730e-199d-7f9f-b59d-3bcd6f84066c",
		OwnerID:     owner,
		Title:       "Title",
		Description: "Description",
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}

func TestStore_Update_Timestamps(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t)
	s := NewStore(db)
	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	// Seed an earlier database timestamp so strict advancement needs no sleep.
	insertCard(t, db, id, "Original", "Original description")
	if _, err := db.ExecContext(t.Context(), `
		UPDATE learning_cards
		SET created_at = now() - interval '1 second', updated_at = now() - interval '1 second'`); err != nil {
		t.Fatalf("set timestamps: %v", err)
	}
	createdBefore, updatedBefore := getTimestamps(t, db, id)
	p := updateParams{ID: id, OwnerID: owner, Title: "Updated", Description: "Updated description"}
	data, err := s.Update(t.Context(), p)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	createdAfter, updatedAfter := getTimestamps(t, db, id)
	if !createdAfter.Equal(createdBefore) || !updatedAfter.After(updatedBefore) {
		t.Fatalf("timestamps after update: created_at %v (was %v), updated_at %v (was %v)",
			createdAfter, createdBefore, updatedAfter, updatedBefore)
	}

	// The card returned is the one stored, which its event carries.
	want := updateResult{ID: id, Title: p.Title, Description: p.Description, CreatedAt: createdAfter, UpdatedAt: updatedAfter, ChangeNumber: 2}
	if data.ID != want.ID || data.Title != want.Title || data.Description != want.Description ||
		!data.CreatedAt.Equal(want.CreatedAt) || !data.UpdatedAt.Equal(want.UpdatedAt) ||
		data.ChangeNumber != want.ChangeNumber {
		t.Errorf("returned card: got %+v, want %+v", data, want)
	}
}

func getTimestamps(t *testing.T, db *sql.DB, id string) (time.Time, time.Time) {
	t.Helper()
	var createdAt, updatedAt time.Time
	if err := db.QueryRowContext(t.Context(),
		`SELECT created_at, updated_at FROM learning_cards WHERE id = $1`, id,
	).Scan(&createdAt, &updatedAt); err != nil {
		t.Fatalf("query timestamps: %v", err)
	}
	return createdAt, updatedAt
}

// Each update takes the owner's next number and stores it on the card, and
// on no other. One that finds no card, someone else's or none at all, takes
// none, whether its user has cards or not (ADR 0080).
func TestStore_Update_ChangeNumber(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const (
		id      = "01a1730e-199d-7f9f-b59d-3bcd6f84066a"
		another = "01a1730e-199d-7f9f-b59d-3bcd6f84066b"
		others  = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
		missing = "01a1730e-199d-7f9f-b59d-3bcd6f84066d"
	)
	insertCard(t, db, id, "Title", "Description")
	insertCard(t, db, another, "Title", "Description")
	lcardstest.InsertCard(t, db, lcardstest.Card{ID: others, OwnerID: other, Title: "Title", Description: "Description"})

	for _, want := range []int64{3, 4} {
		data, err := s.Update(t.Context(), updateParams{ID: id, OwnerID: owner, Title: "New", Description: "New"})
		if err != nil {
			t.Fatalf("update: %v", err)
		}
		if data.ChangeNumber != want {
			t.Errorf("returned number: got %d, want %d", data.ChangeNumber, want)
		}
	}

	for _, p := range []updateParams{
		{ID: others, OwnerID: owner, Title: "New", Description: "New"},
		{ID: missing, OwnerID: owner, Title: "New", Description: "New"},
		{ID: id, OwnerID: "019a0000-0000-7000-8000-000000000003", Title: "New", Description: "New"},
	} {
		if _, err := s.Update(t.Context(), p); !errors.Is(err, kit.ErrNotFound) {
			t.Fatalf("update of %s by %s: got %v, want %v", p.ID, p.OwnerID, err, kit.ErrNotFound)
		}
	}

	for cardID, want := range map[string]int64{id: 4, another: 2, others: 1} {
		var got int64
		if err := db.QueryRowContext(t.Context(),
			`SELECT change_number FROM learning_cards WHERE id = $1`, cardID,
		).Scan(&got); err != nil {
			t.Fatalf("query change number: %v", err)
		}
		if got != want {
			t.Errorf("card %s: got number %d, want %d", cardID, got, want)
		}
	}
	for ownerID, want := range map[string]int64{owner: 4, other: 1, "019a0000-0000-7000-8000-000000000003": 0} {
		if got := lcardstest.LatestChange(t, db, ownerID); got != want {
			t.Errorf("latest change of %s: got %d, want %d", ownerID, got, want)
		}
	}
}

// A second transaction that holds the owner's counter makes an update wait
// before it touches the card, so writes that touch the same card can't
// deadlock, and one that takes a number later commits later (ADR 0080).
func TestStore_Update_TakesTheNumberFirst(t *testing.T) {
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
		data, err := s.Update(t.Context(), updateParams{ID: id, OwnerID: owner, Title: "New", Description: "New"})
		done <- result{data.ChangeNumber, err}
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

// An update moves the updated_at of the owner's counter, and keeps its
// created_at.
func TestStore_Update_CounterTimestamps(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	insertCard(t, db, id, "Title", "Description")
	lcardstest.AssertUpdatesCounter(t, db, owner, func() {
		if _, err := s.Update(t.Context(), updateParams{ID: id, OwnerID: owner, Title: "New", Description: "New"}); err != nil {
			t.Fatalf("update: %v", err)
		}
	})
}
