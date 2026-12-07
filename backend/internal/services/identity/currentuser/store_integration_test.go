//go:build integration

package currentuser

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

func TestStore_GetUser(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	var id string
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (email, password_hash, created_at, updated_at)
		 VALUES ('user@example.com', $1, now(), now())
		 RETURNING id`, hash,
	).Scan(&id); err != nil {
		t.Fatal(err)
	}

	got, err := NewStore(db).GetUser(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if want := (getUserResult{ID: id, Email: "user@example.com"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestStore_GetUser_Unknown(t *testing.T) {
	t.Parallel()

	_, err := NewStore(testkit.NewDB(t)).GetUser(t.Context(), "019a0000-0000-7000-8000-000000000001")
	if !errors.Is(err, kit.ErrNotFound) {
		t.Errorf("err: got %v, want %v", err, kit.ErrNotFound)
	}
}

func TestStore_GetUser_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewStore(testkit.NewDB(t)).GetUser(ctx, "019a0000-0000-7000-8000-000000000001")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}
