//go:build integration

package create

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/lcardstest"
)

// owner and other are the two users whose cards the tests create.
const (
	owner = "019a0000-0000-7000-8000-000000000001"
	other = "019a0000-0000-7000-8000-000000000002"
)

func TestStore_Create(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	want := createParams{
		OwnerID:     owner,
		Title:       "Caf\u00E9 Title",
		Description: "Caf\u00E9 Description",
	}

	data, err := s.Create(t.Context(), want)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := validator.UUID7("id", data.ID); err != nil {
		t.Errorf("id %q: %v", data.ID, err)
	}

	var got createParams
	err = db.QueryRowContext(t.Context(),
		`SELECT owner_id, title, description FROM learning_cards WHERE id = $1`, data.ID,
	).Scan(&got.OwnerID, &got.Title, &got.Description)
	if err != nil {
		t.Fatalf("query created row: %v", err)
	}
	if got != want {
		t.Errorf("row: got %+v, want %+v", got, want)
	}

	var createdAt, updatedAt time.Time
	if err := db.QueryRowContext(t.Context(),
		`SELECT created_at, updated_at FROM learning_cards WHERE id = $1`, data.ID,
	).Scan(&createdAt, &updatedAt); err != nil {
		t.Fatalf("query timestamps: %v", err)
	}
	if createdAt.IsZero() || !createdAt.Equal(updatedAt) {
		t.Errorf("timestamps: created_at %v, updated_at %v; want set and equal", createdAt, updatedAt)
	}

	// The card returned is the one stored, which its event carries.
	if data.Title != want.Title || data.Description != want.Description ||
		!data.CreatedAt.Equal(createdAt) || !data.UpdatedAt.Equal(updatedAt) {
		t.Errorf("returned card: got %+v, want the stored row (%v, %v)", data, createdAt, updatedAt)
	}
}

func TestStore_Create_MaxLengths(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	want := createParams{
		OwnerID:     owner,
		Title:       strings.Repeat("\u00E9", domain.TitleMaxLength),
		Description: strings.Repeat("\u00E9", domain.DescriptionMaxLength),
	}

	data, err := s.Create(t.Context(), want)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := createParams{OwnerID: owner}
	err = db.QueryRowContext(t.Context(),
		`SELECT title, description FROM learning_cards WHERE id = $1`, data.ID,
	).Scan(&got.Title, &got.Description)
	if err != nil {
		t.Fatalf("query created row: %v", err)
	}
	if got != want {
		t.Errorf("row lengths: got (%d, %d), want (%d, %d)",
			utf8.RuneCountInString(got.Title), utf8.RuneCountInString(got.Description),
			utf8.RuneCountInString(want.Title), utf8.RuneCountInString(want.Description))
	}
}

func TestStore_Create_CheckConstraints(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		params         createParams
		wantConstraint string
	}{
		{
			name: "empty title",
			params: createParams{
				OwnerID:     owner,
				Title:       "",
				Description: "Description",
			},
			wantConstraint: "learning_cards_title_check",
		},
		{
			name: "title over max length",
			params: createParams{
				OwnerID:     owner,
				Title:       strings.Repeat("a", domain.TitleMaxLength+1),
				Description: "Description",
			},
			wantConstraint: "learning_cards_title_check",
		},
		{
			name: "empty description",
			params: createParams{
				OwnerID:     owner,
				Title:       "Title",
				Description: "",
			},
			wantConstraint: "learning_cards_description_check",
		},
		{
			name: "description over max length",
			params: createParams{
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

			_, err := s.Create(t.Context(), tt.params)
			testkit.AssertPgConstraint(t, err, tt.wantConstraint)
		})
	}
}

func TestStore_Create_CanceledContext(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := s.Create(ctx, createParams{OwnerID: owner, Title: "Title", Description: "Description"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}

// Each card takes its owner's next number, from 1, and stores it. One
// owner's cards don't move another's, and a card the database rejects takes
// none (ADR 0080).
func TestStore_Create_ChangeNumber(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	create := func(ownerID string) createResult {
		t.Helper()
		data, err := s.Create(t.Context(), createParams{OwnerID: ownerID, Title: "Title", Description: "Description"})
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		var stored int64
		if err := db.QueryRowContext(t.Context(),
			`SELECT change_number FROM learning_cards WHERE id = $1`, data.ID,
		).Scan(&stored); err != nil {
			t.Fatalf("query change number: %v", err)
		}
		if data.ChangeNumber != stored {
			t.Errorf("returned number: got %d, want the stored %d", data.ChangeNumber, stored)
		}
		return data
	}

	if got := create(owner).ChangeNumber; got != 1 {
		t.Errorf("first card: got number %d, want 1", got)
	}
	if got := create(owner).ChangeNumber; got != 2 {
		t.Errorf("second card: got number %d, want 2", got)
	}
	if got := create(other).ChangeNumber; got != 1 {
		t.Errorf("other owner's first card: got number %d, want 1", got)
	}

	if _, err := s.Create(t.Context(), createParams{OwnerID: owner, Title: "", Description: "Description"}); err == nil {
		t.Fatal("create without a title: got no error")
	}
	if got := lcardstest.LatestChange(t, db, owner); got != 2 {
		t.Errorf("latest change after a rejected card: got %d, want 2", got)
	}
}

// Cards created at once get every number once, the first card's included,
// whose counter they race to insert.
func TestStore_Create_AtOnce(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	const cards = 20
	numbers := make([]int64, cards)
	var wg sync.WaitGroup
	for i := range cards {
		wg.Go(func() {
			data, err := s.Create(t.Context(), createParams{OwnerID: owner, Title: "Title", Description: "Description"})
			if err != nil {
				t.Errorf("create: %v", err)
			}
			numbers[i] = data.ChangeNumber
		})
	}
	wg.Wait()

	slices.Sort(numbers)
	for i, got := range numbers {
		if want := int64(i + 1); got != want {
			t.Fatalf("numbers: got %v, want 1 to %d", numbers, cards)
		}
	}
}

// A card moves the updated_at of its owner's counter, and keeps its
// created_at.
func TestStore_Create_CounterTimestamps(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	create := func() {
		if _, err := s.Create(t.Context(), createParams{OwnerID: owner, Title: "Title", Description: "Description"}); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	create() // Makes the counter.
	lcardstest.AssertUpdatesCounter(t, db, owner, create)
}
