//go:build integration

package logout

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/testkit"
)

func TestMain(m *testing.M) {
	os.Exit(testkit.Run(m))
}

const hash = "$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHQ$aGFzaGhhc2hoYXNoaGFzaA"

func hashOf(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// insertSessions adds a user with a session for each token, directly, so
// the tests don't depend on registration or login.
func insertSessions(t *testing.T, db *sql.DB, tokens ...string) {
	t.Helper()
	var uid string
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (email, password_hash, created_at, updated_at) VALUES ('user@example.com', $1, now(), now()) RETURNING id`,
		hash,
	).Scan(&uid); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	for _, tok := range tokens {
		if _, err := db.ExecContext(t.Context(), `
			INSERT INTO sessions (user_id, token_hash, last_seen_at, expires_at, created_at, updated_at)
			VALUES ($1, $2, now(), now() + interval '1 hour', now(), now())`, uid, hashOf(tok),
		); err != nil {
			t.Fatalf("insert session: %v", err)
		}
	}
}

// hasSession reports whether a session is stored for tok.
func hasSession(t *testing.T, db *sql.DB, tok string) bool {
	t.Helper()
	var ok bool
	if err := db.QueryRowContext(t.Context(),
		`SELECT EXISTS (SELECT 1 FROM sessions WHERE token_hash = $1)`, hashOf(tok),
	).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

// DeleteSession deletes the session with the hash and leaves the others.
func TestStore_DeleteSession(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	insertSessions(t, db, "ended", "kept")

	if err := NewStore(db).DeleteSession(t.Context(), hashOf("ended")); err != nil {
		t.Fatal(err)
	}
	if hasSession(t, db, "ended") {
		t.Error("the session survived its deletion")
	}
	if !hasSession(t, db, "kept") {
		t.Error("another session was deleted")
	}
}

// Deleting a session that doesn't exist isn't an error.
func TestStore_DeleteSession_Unknown(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	insertSessions(t, db, "kept")

	if err := NewStore(db).DeleteSession(t.Context(), hashOf("unknown")); err != nil {
		t.Errorf("err: got %v, want nil", err)
	}
	if !hasSession(t, db, "kept") {
		t.Error("another session was deleted")
	}
}

func TestStore_DeleteSession_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := NewStore(testkit.NewDB(t)).DeleteSession(ctx, hashOf("token"))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}
