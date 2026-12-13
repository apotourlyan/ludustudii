//go:build integration

package authenticate

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/testkit"
)

const hash = "$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHQ$aGFzaGhhc2hoYXNoaGFzaA"

// lastSeen is a session's last use, in whole microseconds as the database
// stores it.
var lastSeen = time.Date(2026, 11, 28, 9, 30, 0, 123456000, time.UTC)

func hashOf(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// stored is a session row as insertSession writes it.
type stored struct {
	id, userID string
	createdAt  time.Time
}

// insertSession adds a user and a session with the hash of token, last used
// at lastSeen and expiring at expiresAt, directly, so these tests don't
// depend on another slice.
func insertSession(t *testing.T, db *sql.DB, token string, expiresAt time.Time) stored {
	t.Helper()
	var s stored
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (email, password_hash, created_at, updated_at) VALUES ('user@example.com', $1, now(), now()) RETURNING id`,
		hash,
	).Scan(&s.userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO sessions (user_id, token_hash, last_seen_at, expires_at, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, now(), now()) RETURNING id, created_at`,
		s.userID, hashOf(token), lastSeen, expiresAt,
	).Scan(&s.id, &s.createdAt); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	return s
}

func TestStore_FindSession(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	expiresAt := lastSeen.Add(time.Hour)
	s := insertSession(t, db, "token", expiresAt)
	store := NewStore(db)

	got, err := store.FindSession(t.Context(), findSessionParams{TokenHash: hashOf("token"), Now: lastSeen})
	if err != nil {
		t.Fatal(err)
	}
	want := findSessionResult{ID: s.id, UserID: s.userID, LastSeenAt: lastSeen, CreatedAt: s.createdAt}
	if got.ID != want.ID || got.UserID != want.UserID || !got.LastSeenAt.Equal(want.LastSeenAt) || !got.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("session: got %+v, want %+v", got, want)
	}

	// A session expiring at now has expired, and no session has an unknown
	// hash.
	for name, find := range map[string]func() error{
		"expires at now": func() error {
			_, err := store.FindSession(t.Context(), findSessionParams{TokenHash: hashOf("token"), Now: expiresAt})
			return err
		},
		"unknown hash": func() error {
			_, err := store.FindSession(t.Context(), findSessionParams{TokenHash: hashOf("other"), Now: lastSeen})
			return err
		},
	} {
		if err := find(); !errors.Is(err, kit.ErrNotFound) {
			t.Errorf("%s: got %v, want kit.ErrNotFound", name, err)
		}
	}
}

func TestStore_CanceledContext(t *testing.T) {
	t.Parallel()

	store := NewStore(testkit.NewDB(t))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := store.FindSession(ctx, findSessionParams{TokenHash: hashOf("token"), Now: lastSeen}); !errors.Is(err, context.Canceled) {
		t.Errorf("find: got %v, want %v", err, context.Canceled)
	}
}
