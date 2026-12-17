//go:build integration

package login

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/testkit"
)

const hash = "$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHQ$aGFzaGhhc2hoYXNoaGFzaA"

func TestStore_FindUser(t *testing.T) {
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

	got, err := s.FindUser(t.Context(), "rené@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if want := (findUserResult{ID: id, Email: "rené@example.com", PasswordHash: hash}); got != want {
		t.Errorf("user: got %+v, want %+v", got, want)
	}

	// The email is compared exactly: callers pass it canonical.
	for _, other := range []string{"RENÉ@example.com", "rene\u0301@example.com", " rené@example.com", "other@example.com"} {
		if _, err := s.FindUser(t.Context(), other); !errors.Is(err, kit.ErrNotFound) {
			t.Errorf("%q: got %v, want kit.ErrNotFound", other, err)
		}
	}
}

func TestStore_FindUser_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewStore(testkit.NewDB(t)).FindUser(ctx, "user@example.com")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}

// insertUser adds a user directly, so the session tests don't depend on
// registration.
func insertUser(t *testing.T, db *sql.DB) string {
	t.Helper()
	var id string
	if err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (email, password_hash, created_at, updated_at) VALUES ('user@example.com', $1, now(), now()) RETURNING id`,
		hash,
	).Scan(&id); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func hashOf(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// lastSeen has nanoseconds, which the store's microsecond times drop.
var lastSeen = time.Date(2026, 11, 28, 9, 30, 0, 123456789, time.UTC)

func TestStore_CreateSession(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	uid := insertUser(t, db)

	created, err := NewStore(db).CreateSession(t.Context(), createSessionParams{
		UserID: uid, TokenHash: hashOf("token"), LastSeenAt: lastSeen, ExpiresAt: lastSeen.Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := validator.UUID7("id", created.ID); err != nil {
		t.Errorf("id %q: %v", created.ID, err)
	}
	stored := lastSeen.Truncate(time.Microsecond)
	if !created.ExpiresAt.Equal(stored.Add(time.Hour)) {
		t.Errorf("expires at: got %v, want %v", created.ExpiresAt, stored.Add(time.Hour))
	}

	var userID string
	var tokenHash []byte
	var lastSeenAt, createdAt, updatedAt time.Time
	if err := db.QueryRowContext(t.Context(),
		`SELECT user_id, token_hash, last_seen_at, created_at, updated_at FROM sessions WHERE id = $1`, created.ID,
	).Scan(&userID, &tokenHash, &lastSeenAt, &createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if userID != uid || !lastSeenAt.Equal(stored) {
		t.Errorf("row: user %s, last seen %v; want %s, %v", userID, lastSeenAt, uid, stored)
	}
	if !bytes.Equal(tokenHash, hashOf("token")) {
		t.Errorf("token_hash: got %x, want %x", tokenHash, hashOf("token"))
	}
	if !createdAt.Equal(updatedAt) {
		t.Errorf("timestamps: created_at %v, updated_at %v; want equal", createdAt, updatedAt)
	}
	if !created.CreatedAt.Equal(createdAt) {
		t.Errorf("created at: got %v, want the stored %v", created.CreatedAt, createdAt)
	}
}

func TestStore_CreateSession_Constraints(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	store := NewStore(db)
	valid := createSessionParams{UserID: insertUser(t, db), TokenHash: hashOf("token"), LastSeenAt: lastSeen, ExpiresAt: lastSeen.Add(time.Hour)}
	if _, err := store.CreateSession(t.Context(), valid); err != nil {
		t.Fatal(err)
	}

	t.Run("token hash taken", func(t *testing.T) {
		t.Parallel()
		_, err := store.CreateSession(t.Context(), valid)
		testkit.AssertPgCode(t, err, testkit.PgCodeUniqueViolation)
	})
	t.Run("token hash not 32 bytes", func(t *testing.T) {
		t.Parallel()
		s := valid
		s.TokenHash = []byte("short")
		_, err := store.CreateSession(t.Context(), s)
		testkit.AssertPgConstraint(t, err, "sessions_token_hash_check")
	})
	t.Run("expired at its last use", func(t *testing.T) {
		t.Parallel()
		s := valid
		s.TokenHash, s.ExpiresAt = hashOf("expired"), lastSeen
		_, err := store.CreateSession(t.Context(), s)
		testkit.AssertPgConstraint(t, err, "sessions_expiry_check")
	})
	t.Run("unknown user", func(t *testing.T) {
		t.Parallel()
		s := valid
		s.UserID, s.TokenHash = "019a0000-0000-7000-8000-000000000001", hashOf("orphan")
		_, err := store.CreateSession(t.Context(), s)
		testkit.AssertPgCode(t, err, testkit.PgCodeForeignKeyViolation)
	})
}

func TestStore_CreateSession_CanceledContext(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	uid := insertUser(t, db)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewStore(db).CreateSession(ctx, createSessionParams{
		UserID: uid, TokenHash: hashOf("token"), LastSeenAt: lastSeen, ExpiresAt: lastSeen.Add(time.Hour),
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}

// Deleting a user deletes its sessions: both tables belong to identity, so
// the foreign key cascades (ADR 0001 forbids them only across services).
func TestStore_CreateSession_UserDeletionCascades(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	uid := insertUser(t, db)
	if _, err := NewStore(db).CreateSession(t.Context(), createSessionParams{
		UserID: uid, TokenHash: hashOf("token"), LastSeenAt: lastSeen, ExpiresAt: lastSeen.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `DELETE FROM users WHERE id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM sessions`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("sessions of a deleted user: got %d, want 0", n)
	}
}

// UpdatePasswordHash replaces the user's hash and moves updated_at, leaving
// created_at alone.
func TestStore_UpdatePasswordHash(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	uid := insertUser(t, db)
	// Backdate both timestamps, so the update visibly moves updated_at.
	if _, err := db.ExecContext(t.Context(),
		`UPDATE users SET created_at = now() - interval '1 hour', updated_at = now() - interval '1 hour' WHERE id = $1`, uid,
	); err != nil {
		t.Fatal(err)
	}
	var createdBefore, updatedBefore time.Time
	if err := db.QueryRowContext(t.Context(),
		`SELECT created_at, updated_at FROM users WHERE id = $1`, uid,
	).Scan(&createdBefore, &updatedBefore); err != nil {
		t.Fatal(err)
	}

	const newHash = "$argon2id$v=19$m=128,t=2,p=1$c29tZXNhbHRzb21lc2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g"
	if err := NewStore(db).UpdatePasswordHash(t.Context(), uid, newHash); err != nil {
		t.Fatal(err)
	}

	var got string
	var createdAt, updatedAt time.Time
	if err := db.QueryRowContext(t.Context(),
		`SELECT password_hash, created_at, updated_at FROM users WHERE id = $1`, uid,
	).Scan(&got, &createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if got != newHash {
		t.Errorf("password_hash: got %q, want %q", got, newHash)
	}
	if !createdAt.Equal(createdBefore) {
		t.Errorf("created_at: got %v, want it unchanged at %v", createdAt, createdBefore)
	}
	if !updatedAt.After(updatedBefore) {
		t.Errorf("updated_at: got %v, want after %v", updatedAt, updatedBefore)
	}
}

func TestStore_UpdatePasswordHash_UnknownUser(t *testing.T) {
	t.Parallel()

	err := NewStore(testkit.NewDB(t)).UpdatePasswordHash(t.Context(), "019a0000-0000-7000-8000-000000000001", hash)
	if !errors.Is(err, kit.ErrNotFound) {
		t.Errorf("err: got %v, want kit.ErrNotFound", err)
	}
}

func TestStore_UpdatePasswordHash_CanceledContext(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	uid := insertUser(t, db)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := NewStore(db).UpdatePasswordHash(ctx, uid, hash); !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}

// DeleteSession deletes the session with the hash, returns it, and leaves
// the others; a hash that matches none, such as one already deleted, isn't
// an error.
func TestStore_DeleteSession(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	uid := insertUser(t, db)
	store := NewStore(db)
	var one createSessionResult
	for _, tok := range []string{"one", "two"} {
		s, err := store.CreateSession(t.Context(), createSessionParams{
			UserID: uid, TokenHash: hashOf(tok), LastSeenAt: lastSeen, ExpiresAt: lastSeen.Add(time.Hour),
		})
		if err != nil {
			t.Fatal(err)
		}
		if tok == "one" {
			one = s
		}
	}

	deleted, err := store.DeleteSession(t.Context(), hashOf("one"))
	if err != nil {
		t.Fatal(err)
	}
	if want := (deleteSessionResult{SessionID: one.ID, UserID: uid}); deleted == nil || *deleted != want {
		t.Errorf("deleted: got %+v, want %+v", deleted, want)
	}
	if got := sessionHashes(t, db); len(got) != 1 || !bytes.Equal(got[0], hashOf("two")) {
		t.Errorf("sessions left: got %x, want only %x", got, hashOf("two"))
	}

	for _, tok := range []string{"one", "none"} {
		if deleted, err := store.DeleteSession(t.Context(), hashOf(tok)); err != nil || deleted != nil {
			t.Errorf("deleting %q, which matches none: got %+v, %v, want nil, nil", tok, deleted, err)
		}
	}
	if got := sessionHashes(t, db); len(got) != 1 {
		t.Errorf("sessions left: got %d, want 1", len(got))
	}
}

func TestStore_DeleteSession_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := NewStore(testkit.NewDB(t)).DeleteSession(ctx, hashOf("token")); !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}

// sessionHashes returns the token hashes of every stored session.
func sessionHashes(t *testing.T, db *sql.DB) [][]byte {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), `SELECT token_hash FROM sessions`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var hashes [][]byte
	for rows.Next() {
		var h []byte
		if err := rows.Scan(&h); err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, h)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return hashes
}
