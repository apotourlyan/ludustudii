//go:build integration

package sessionactive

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

// now is when the tests' sessions expire around, in whole microseconds as
// the database stores times.
var now = time.Date(2026, 12, 17, 9, 30, 0, 123456000, time.UTC)

// insertSession adds a user with email and a session of theirs, last seen
// an hour before it expires at expiresAt, directly, so these tests don't
// depend on another slice, and returns the user's and the session's IDs.
func insertSession(t *testing.T, db *sql.DB, email string, expiresAt time.Time) (userID, sessionID string) {
	t.Helper()
	tokenHash := sha256.Sum256([]byte(email))
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (email, password_hash, created_at, updated_at) VALUES ($1, $2, now(), now()) RETURNING id`,
		email, hash,
	).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO sessions (user_id, token_hash, last_seen_at, expires_at, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, now(), now()) RETURNING id`,
		userID, tokenHash[:], expiresAt.Add(-time.Hour), expiresAt,
	).Scan(&sessionID); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	return userID, sessionID
}

// ExpiresAt returns a user's session's expiry, a past one when it has
// expired, and the zero time for a missing session, and for another
// user's, asked for with the user's ID.
func TestStore_ExpiresAt(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t)
	store := NewStore(db)
	userID, active := insertSession(t, db, "user@example.com", now.Add(time.Hour))
	expiredUserID, expired := insertSession(t, db, "expired@example.com", now.Add(-time.Hour))
	_, othersSession := insertSession(t, db, "other@example.com", now.Add(time.Hour))

	for _, tt := range []struct {
		name              string
		userID, sessionID string
		want              time.Time
	}{
		{"active", userID, active, now.Add(time.Hour)},
		{"expired", expiredUserID, expired, now.Add(-time.Hour)},
		{"missing", userID, "019a0000-0000-7000-8000-000000000099", time.Time{}},
		{"another user's", userID, othersSession, time.Time{}},
	} {
		got, err := store.ExpiresAt(t.Context(), expiresAtParams{UserID: tt.userID, ID: tt.sessionID})
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if !got.Equal(tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestStore_CanceledContext(t *testing.T) {
	t.Parallel()
	store := NewStore(testkit.NewDB(t))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := store.ExpiresAt(ctx, expiresAtParams{
		UserID: "019a0000-0000-7000-8000-000000000001", ID: "019a0000-0000-7000-8000-000000000002",
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want %v", err, context.Canceled)
	}
}
