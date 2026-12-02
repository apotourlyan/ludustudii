//go:build integration

// The test is external because testkit imports sessions (SessionPolicy).
package sessions_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/identity/sessions"
	"github.com/apotourlyan/ludustudii/internal/testkit"
)

func TestMain(m *testing.M) {
	os.Exit(testkit.Run(m))
}

// insertUser adds a user directly, so the store tests don't depend on
// registration.
func insertUser(t *testing.T, db *sql.DB) string {
	t.Helper()
	var id string
	err := db.QueryRowContext(t.Context(),
		`INSERT INTO users (email, password_hash, created_at, updated_at)
		 VALUES ('user@example.com', '$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHQ$aGFzaGhhc2hoYXNoaGFzaA', now(), now())
		 RETURNING id`,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func hashOf(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// now has nanoseconds, which the store's microsecond times drop.
var now = time.Date(2026, 11, 28, 9, 30, 0, 123456789, time.UTC)

func TestPostgres_Create(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	user := insertUser(t, db)

	created, err := sessions.NewPostgres(db).Create(t.Context(), sessions.NewSession{
		UserID: user, TokenHash: hashOf("token"), LastSeenAt: now, ExpiresAt: now.Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := validator.UUID7("id", created.ID); err != nil {
		t.Errorf("id %q: %v", created.ID, err)
	}
	stored := now.Truncate(time.Microsecond)
	if created.UserID != user || !created.LastSeenAt.Equal(stored) || !created.ExpiresAt.Equal(stored.Add(time.Hour)) {
		t.Errorf("session: got %+v, want user %s, last seen %v, expiring an hour later", created, user, stored)
	}

	var tokenHash []byte
	var createdAt, updatedAt time.Time
	if err := db.QueryRowContext(t.Context(),
		`SELECT token_hash, created_at, updated_at FROM sessions WHERE id = $1`, created.ID,
	).Scan(&tokenHash, &createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(tokenHash, hashOf("token")) {
		t.Errorf("token_hash: got %x, want %x", tokenHash, hashOf("token"))
	}
	if !created.CreatedAt.Equal(createdAt) || !createdAt.Equal(updatedAt) {
		t.Errorf("timestamps: returned %v, created_at %v, updated_at %v; want all equal", created.CreatedAt, createdAt, updatedAt)
	}
}

func TestPostgres_Create_Constraints(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	store := sessions.NewPostgres(db)
	user := insertUser(t, db)
	valid := sessions.NewSession{UserID: user, TokenHash: hashOf("token"), LastSeenAt: now, ExpiresAt: now.Add(time.Hour)}
	if _, err := store.Create(t.Context(), valid); err != nil {
		t.Fatal(err)
	}

	t.Run("token hash taken", func(t *testing.T) {
		t.Parallel()
		_, err := store.Create(t.Context(), valid)
		testkit.AssertPgCode(t, err, testkit.PgCodeUniqueViolation)
	})
	t.Run("token hash not 32 bytes", func(t *testing.T) {
		t.Parallel()
		s := valid
		s.TokenHash = []byte("short")
		_, err := store.Create(t.Context(), s)
		testkit.AssertPgConstraint(t, err, "sessions_token_hash_check")
	})
	t.Run("expired at its last use", func(t *testing.T) {
		t.Parallel()
		s := valid
		s.TokenHash, s.ExpiresAt = hashOf("expired"), now
		_, err := store.Create(t.Context(), s)
		testkit.AssertPgConstraint(t, err, "sessions_expiry_check")
	})
	t.Run("unknown user", func(t *testing.T) {
		t.Parallel()
		s := valid
		s.UserID, s.TokenHash = "019a0000-0000-7000-8000-000000000001", hashOf("orphan")
		_, err := store.Create(t.Context(), s)
		testkit.AssertPgCode(t, err, testkit.PgCodeForeignKeyViolation)
	})
}

func TestPostgres_Create_CanceledContext(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	user := insertUser(t, db)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := sessions.NewPostgres(db).Create(ctx, sessions.NewSession{
		UserID: user, TokenHash: hashOf("token"), LastSeenAt: now, ExpiresAt: now.Add(time.Hour),
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}

// Deleting a user deletes its sessions: both tables belong to identity, so
// the foreign key cascades (ADR 0001 forbids them only across services).
func TestPostgres_UserDeletionCascades(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	user := insertUser(t, db)
	if _, err := sessions.NewPostgres(db).Create(t.Context(), sessions.NewSession{
		UserID: user, TokenHash: hashOf("token"), LastSeenAt: now, ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `DELETE FROM users WHERE id = $1`, user); err != nil {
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
