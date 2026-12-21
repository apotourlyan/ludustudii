//go:build integration

package cleanup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/testkit"
)

const hash = "$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHQ$aGFzaGhhc2hoYXNoaGFzaA"

var cutoff = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

func hashOf(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// insertSessions adds a user with a session for each token, expiring at its
// time, directly, so the tests don't depend on registration or login, and
// returns the user's ID and each token's session ID.
func insertSessions(t *testing.T, db *sql.DB, expiresAt map[string]time.Time) (string, map[string]string) {
	t.Helper()
	var uid string
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (email, password_hash, created_at, updated_at) VALUES ('user@example.com', $1, now(), now()) RETURNING id`,
		hash,
	).Scan(&uid); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	ids := map[string]string{}
	for tok, exp := range expiresAt {
		var id string
		if err := db.QueryRowContext(t.Context(), `
			INSERT INTO sessions (user_id, token_hash, last_seen_at, expires_at, created_at, updated_at)
			VALUES ($1, $2, $3, $4, now(), now()) RETURNING id`, uid, hashOf(tok), exp.Add(-time.Hour), exp,
		).Scan(&id); err != nil {
			t.Fatalf("insert session: %v", err)
		}
		ids[tok] = id
	}
	return uid, ids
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

// sessionsOf returns the deleted sessions of user uid with these tokens'
// IDs, sorted by session ID.
func sessionsOf(uid string, ids map[string]string, tokens ...string) []deleteExpiredSessionsResult {
	var sessions []deleteExpiredSessionsResult
	for _, tok := range tokens {
		sessions = append(sessions, deleteExpiredSessionsResult{UserID: uid, SessionID: ids[tok]})
	}
	slices.SortFunc(sessions, compareSessions)
	return sessions
}

func compareSessions(a, b deleteExpiredSessionsResult) int {
	return strings.Compare(a.SessionID, b.SessionID)
}

// DeleteExpiredSessions deletes the sessions that expire before or at the
// cutoff, keeps the later ones, and returns those it deleted. Running it
// again deletes nothing, returns none and isn't an error.
func TestStore_DeleteExpiredSessions(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	uid, ids := insertSessions(t, db, map[string]time.Time{
		"expired":       cutoff.Add(-time.Hour),
		"at the cutoff": cutoff,
		"valid":         cutoff.Add(time.Microsecond),
		"valid later":   cutoff.Add(time.Hour),
	})
	tokens := []string{"expired", "at the cutoff", "valid", "valid later"}
	want := []string{"valid", "valid later"}
	store := NewStore(db)

	deleted, err := store.DeleteExpiredSessions(t.Context(), cutoff)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(deleted, compareSessions)
	if wantDeleted := sessionsOf(uid, ids, "expired", "at the cutoff"); !slices.Equal(deleted, wantDeleted) {
		t.Errorf("deleted: got %v, want %v", deleted, wantDeleted)
	}
	if got := remaining(t, db, tokens...); !slices.Equal(got, want) {
		t.Errorf("sessions left: got %q, want %q", got, want)
	}

	deleted, err = store.DeleteExpiredSessions(t.Context(), cutoff)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(deleted) != 0 {
		t.Errorf("deleted by the second run: got %v, want none", deleted)
	}
	if got := remaining(t, db, tokens...); !slices.Equal(got, want) {
		t.Errorf("sessions left after the second run: got %q, want %q", got, want)
	}
}

// Two runs at once each return only the sessions they deleted themselves:
// together, every expired session once.
func TestStore_DeleteExpiredSessions_Concurrent(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	expiresAt := map[string]time.Time{}
	var tokens []string
	for i := range 20 {
		tok := "expired " + strconv.Itoa(i)
		expiresAt[tok] = cutoff.Add(-time.Duration(i+1) * time.Minute)
		tokens = append(tokens, tok)
	}
	uid, ids := insertSessions(t, db, expiresAt)
	store := NewStore(db)

	results := make([][]deleteExpiredSessionsResult, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() { results[i], errs[i] = store.DeleteExpiredSessions(t.Context(), cutoff) })
	}
	wg.Wait()

	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	deleted := slices.Concat(results...)
	slices.SortFunc(deleted, compareSessions)
	if want := sessionsOf(uid, ids, tokens...); !slices.Equal(deleted, want) {
		t.Errorf("deleted by both runs: got %v, want each expired session once, %v", deleted, want)
	}
}

func TestStore_DeleteExpiredSessions_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewStore(testkit.NewDB(t)).DeleteExpiredSessions(ctx, cutoff)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}
