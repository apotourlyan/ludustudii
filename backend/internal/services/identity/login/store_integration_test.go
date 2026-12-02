//go:build integration

package login

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/testkit"
)

func TestMain(m *testing.M) {
	os.Exit(testkit.Run(m))
}

const hash = "$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHQ$aGFzaGhhc2hoYXNoaGFzaA"

func TestStore_FindByEmail(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	var id string
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (email, password_hash, created_at, updated_at) VALUES ($1, $2, now(), now()) RETURNING id`,
		"rené@example.com", hash,
	).Scan(&id); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	s := NewStore(db)

	got, err := s.FindByEmail(t.Context(), "rené@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if want := (user{ID: id, Email: "rené@example.com", PasswordHash: hash}); got != want {
		t.Errorf("user: got %+v, want %+v", got, want)
	}

	// The email is compared exactly: callers pass it canonical.
	for _, other := range []string{"RENÉ@example.com", "rené@example.com", " rené@example.com", "other@example.com"} {
		if _, err := s.FindByEmail(t.Context(), other); !errors.Is(err, kit.ErrNotFound) {
			t.Errorf("%q: got %v, want kit.ErrNotFound", other, err)
		}
	}
}

func TestStore_FindByEmail_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewStore(testkit.NewDB(t)).FindByEmail(ctx, "user@example.com")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}
