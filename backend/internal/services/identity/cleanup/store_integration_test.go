//go:build integration

package cleanup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/testkit"
)

func TestMain(m *testing.M) {
	os.Exit(testkit.Run(m))
}

const hash = "$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHQ$aGFzaGhhc2hoYXNoaGFzaA"

var cutoff = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

func hashOf(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// insertSessions adds a user with a session for each token, expiring at its
// time, directly, so the tests don't depend on registration or login.
func insertSessions(t *testing.T, db *sql.DB, expiresAt map[string]time.Time) {
	t.Helper()
	var uid string
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (email, password_hash, created_at, updated_at) VALUES ('user@example.com', $1, now(), now()) RETURNING id`,
		hash,
	).Scan(&uid); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	for tok, exp := range expiresAt {
		if _, err := db.ExecContext(t.Context(), `
			INSERT INTO sessions (user_id, token_hash, last_seen_at, expires_at, created_at, updated_at)
			VALUES ($1, $2, $3, $4, now(), now())`, uid, hashOf(tok), exp.Add(-time.Hour), exp,
		); err != nil {
			t.Fatalf("insert session: %v", err)
		}
	}
}

// remaining returns which of tokens still have a session.
func remaining(t *testing.T, db *sql.DB, tokens ...string) []string {
	t.Helper()
	var left []string
	for _, tok := range tokens {
		var ok bool
		if err := db.QueryRowContext(t.Context(),
			`SELECT EXISTS (SELECT 1 FROM sessions WHERE token_hash = $1)`, hashOf(tok),
		).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		if ok {
			left = append(left, tok)
		}
	}
	return left
}

// DeleteExpiredSessions deletes the sessions that expire before or at the
// cutoff and keeps the later ones. Running it again deletes nothing and
// isn't an error.
func TestStore_DeleteExpiredSessions(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	insertSessions(t, db, map[string]time.Time{
		"expired":       cutoff.Add(-time.Hour),
		"at the cutoff": cutoff,
		"valid":         cutoff.Add(time.Microsecond),
		"valid later":   cutoff.Add(time.Hour),
	})
	tokens := []string{"expired", "at the cutoff", "valid", "valid later"}
	want := []string{"valid", "valid later"}
	store := NewStore(db)

	if err := store.DeleteExpiredSessions(t.Context(), cutoff); err != nil {
		t.Fatal(err)
	}
	if got := remaining(t, db, tokens...); !slices.Equal(got, want) {
		t.Errorf("sessions left: got %q, want %q", got, want)
	}

	if err := store.DeleteExpiredSessions(t.Context(), cutoff); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := remaining(t, db, tokens...); !slices.Equal(got, want) {
		t.Errorf("sessions left after the second run: got %q, want %q", got, want)
	}
}

func TestStore_DeleteExpiredSessions_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := NewStore(testkit.NewDB(t)).DeleteExpiredSessions(ctx, cutoff)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}
