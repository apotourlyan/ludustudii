//go:build integration

package currentsession

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/testkit"
)

func TestMain(m *testing.M) {
	os.Exit(testkit.Run(m))
}

const hash = "$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHQ$aGFzaGhhc2hoYXNoaGFzaA"

// expiresAt is a session's expiry, in whole microseconds as the database
// stores it.
var expiresAt = time.Date(2026, 12, 5, 9, 30, 0, 123456000, time.UTC)

func hashOf(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// insertSession adds a user with email and a session with the hash of
// token, expiring at expiresAt, directly, so these tests don't depend on
// another slice. It returns the session as FindSession should find it.
func insertSession(t *testing.T, db *sql.DB, email, token string) findSessionResult {
	t.Helper()
	s := findSessionResult{ExpiresAt: expiresAt, UserEmail: email}
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (email, password_hash, created_at, updated_at) VALUES ($1, $2, now(), now()) RETURNING id`,
		email, hash,
	).Scan(&s.UserID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO sessions (user_id, token_hash, last_seen_at, expires_at, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, now(), now()) RETURNING id, created_at`,
		s.UserID, hashOf(token), expiresAt.Add(-time.Hour), expiresAt,
	).Scan(&s.ID, &s.CreatedAt); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	return s
}

func assertSession(t *testing.T, got, want findSessionResult) {
	t.Helper()
	if got.ID != want.ID || !got.ExpiresAt.Equal(want.ExpiresAt) || !got.CreatedAt.Equal(want.CreatedAt) ||
		got.UserID != want.UserID || got.UserEmail != want.UserEmail {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// FindSession finds the unexpired session with the token's hash, with its
// user, and not another user's session.
func TestStore_FindSession(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	want := insertSession(t, db, "user@example.com", "token")
	other := insertSession(t, db, "other@example.com", "other token")
	store := NewStore(db)

	got, err := store.FindSession(t.Context(), findSessionParams{TokenHash: hashOf("token"), Now: expiresAt.Add(-time.Microsecond)})
	if err != nil {
		t.Fatal(err)
	}
	assertSession(t, got, want)

	got, err = store.FindSession(t.Context(), findSessionParams{TokenHash: hashOf("other token"), Now: expiresAt.Add(-time.Microsecond)})
	if err != nil {
		t.Fatal(err)
	}
	assertSession(t, got, other)
}

// FindSession doesn't find a session expired at or before now, or a token
// no session has.
func TestStore_FindSession_NotFound(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	insertSession(t, db, "user@example.com", "token")
	store := NewStore(db)

	for _, tt := range []struct {
		name  string
		token string
		now   time.Time
	}{
		{"expires now", "token", expiresAt},
		{"expired", "token", expiresAt.Add(time.Hour)},
		{"unknown token", "unknown", expiresAt.Add(-time.Hour)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := store.FindSession(t.Context(), findSessionParams{TokenHash: hashOf(tt.token), Now: tt.now})
			if !errors.Is(err, kit.ErrNotFound) {
				t.Errorf("err: got %v, want %v", err, kit.ErrNotFound)
			}
		})
	}
}

func TestStore_FindSession_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewStore(testkit.NewDB(t)).FindSession(ctx, findSessionParams{TokenHash: hashOf("token"), Now: expiresAt})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}
