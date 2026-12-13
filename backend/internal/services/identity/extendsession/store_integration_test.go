//go:build integration

package extendsession

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/testkit"
)

const hash = "$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHQ$aGFzaGhhc2hoYXNoaGFzaA"

// lastSeen is a session's last use, in whole microseconds as the database
// stores it.
var lastSeen = time.Date(2026, 11, 28, 9, 30, 0, 123456000, time.UTC)

// insertSession adds a user and a session last used at lastSeen and
// expiring at expiresAt, directly, so these tests don't depend on another
// slice, and returns the session's ID.
func insertSession(t *testing.T, db *sql.DB, expiresAt time.Time) string {
	t.Helper()
	var userID, id string
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (email, password_hash, created_at, updated_at) VALUES ('user@example.com', $1, now(), now()) RETURNING id`,
		hash,
	).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	tokenHash := sha256.Sum256([]byte("token"))
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO sessions (user_id, token_hash, last_seen_at, expires_at, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, now(), now()) RETURNING id`,
		userID, tokenHash[:], lastSeen, expiresAt,
	).Scan(&id); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	return id
}

// row is the stored session's times.
type row struct {
	lastSeenAt, expiresAt, createdAt, updatedAt time.Time
}

func readRow(t *testing.T, db *sql.DB, id string) row {
	t.Helper()
	var r row
	if err := db.QueryRowContext(t.Context(),
		`SELECT last_seen_at, expires_at, created_at, updated_at FROM sessions WHERE id = $1`, id,
	).Scan(&r.lastSeenAt, &r.expiresAt, &r.createdAt, &r.updatedAt); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestStore_TouchSession(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	id := insertSession(t, db, lastSeen.Add(time.Hour))
	store := NewStore(db)
	before := readRow(t, db, id)

	later := lastSeen.Add(30 * time.Minute)
	if err := store.TouchSession(t.Context(), touchSessionParams{ID: id, LastSeenAt: later, ExpiresAt: later.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	after := readRow(t, db, id)
	if !after.lastSeenAt.Equal(later) || !after.expiresAt.Equal(later.Add(time.Hour)) {
		t.Errorf("after touch: last seen %v, expires %v; want %v, %v", after.lastSeenAt, after.expiresAt, later, later.Add(time.Hour))
	}
	if !after.createdAt.Equal(before.createdAt) {
		t.Errorf("created_at: got %v, want %v unchanged", after.createdAt, before.createdAt)
	}
	if !after.updatedAt.After(before.updatedAt) {
		t.Errorf("updated_at: got %v, want after %v", after.updatedAt, before.updatedAt)
	}

	// A slower request with an earlier use doesn't move the last use back.
	for _, earlier := range []time.Time{later, lastSeen.Add(10 * time.Minute)} {
		if err := store.TouchSession(t.Context(), touchSessionParams{ID: id, LastSeenAt: earlier, ExpiresAt: earlier.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if got := readRow(t, db, id); got != after {
			t.Errorf("touch at %v: got %+v, want %+v unchanged", earlier, got, after)
		}
	}
}

// Touching a session deleted meanwhile changes nothing and isn't an error.
func TestStore_TouchSession_Deleted(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	id := insertSession(t, db, lastSeen.Add(time.Hour))
	if _, err := db.ExecContext(t.Context(), `DELETE FROM sessions WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	later := lastSeen.Add(time.Minute)
	if err := NewStore(db).TouchSession(t.Context(), touchSessionParams{ID: id, LastSeenAt: later, ExpiresAt: later.Add(time.Hour)}); err != nil {
		t.Errorf("touch a deleted session: %v", err)
	}
}

func TestStore_CanceledContext(t *testing.T) {
	t.Parallel()

	store := NewStore(testkit.NewDB(t))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := store.TouchSession(ctx, touchSessionParams{ID: "019a0000-0000-7000-8000-000000000001", LastSeenAt: lastSeen, ExpiresAt: lastSeen.Add(time.Hour)}); !errors.Is(err, context.Canceled) {
		t.Errorf("touch: got %v, want %v", err, context.Canceled)
	}
}
