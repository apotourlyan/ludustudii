//go:build integration

package register

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/token"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/apotourlyan/ludustudii/internal/testkit"
)

func TestMain(m *testing.M) {
	os.Exit(testkit.Run(m))
}

const hash = "$argon2id$v=19$m=64,t=1,p=1$c29tZXNhbHQ$aGFzaGhhc2hoYXNoaGFzaA"

// lastSeen has nanoseconds, which the store's microsecond times drop.
var lastSeen = time.Date(2026, 11, 28, 9, 30, 0, 123456789, time.UTC)

// newParams returns the params for a user with email and passwordHash, and a
// valid session with a new token's hash.
func newParams(email, passwordHash string) createParams {
	return createParams{
		Email:        email,
		PasswordHash: passwordHash,
		TokenHash:    token.New().Hash,
		LastSeenAt:   lastSeen,
		ExpiresAt:    lastSeen.Add(time.Hour),
	}
}

func TestStore_Create(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)

	p := newParams("rené@example.com", hash)
	data, err := s.Create(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	if err := validator.UUID7("id", data.ID); err != nil {
		t.Errorf("id %q: %v", data.ID, err)
	}
	if data.Email != "rené@example.com" {
		t.Errorf("email: got %q", data.Email)
	}

	var email, storedHash string
	var verified *time.Time
	var createdAt, updatedAt time.Time
	if err := db.QueryRowContext(t.Context(),
		`SELECT email, password_hash, email_verified_at, created_at, updated_at FROM users WHERE id = $1`, data.ID,
	).Scan(&email, &storedHash, &verified, &createdAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if email != data.Email || storedHash != hash || verified != nil {
		t.Errorf("row: email %q, hash %q, verified %v", email, storedHash, verified)
	}
	if createdAt.IsZero() || !createdAt.Equal(updatedAt) {
		t.Errorf("timestamps: created_at %v, updated_at %v; want set and equal", createdAt, updatedAt)
	}

	// The user has one session, with the given hash and times.
	sessions := userSessions(t, db, data.ID)
	if len(sessions) != 1 {
		t.Fatalf("sessions: got %d, want 1", len(sessions))
	}
	got, stored := sessions[0], lastSeen.Truncate(time.Microsecond)
	if !bytes.Equal(got.tokenHash, p.TokenHash) || !got.lastSeenAt.Equal(stored) || !got.expiresAt.Equal(stored.Add(time.Hour)) {
		t.Errorf("session: got %x, last seen %v, expiring %v; want %x, %v, %v",
			got.tokenHash, got.lastSeenAt, got.expiresAt, p.TokenHash, stored, stored.Add(time.Hour))
	}
	if got.createdAt.IsZero() || !got.createdAt.Equal(got.updatedAt) {
		t.Errorf("session timestamps: created_at %v, updated_at %v; want set and equal", got.createdAt, got.updatedAt)
	}
}

func TestStore_Create_Taken(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	if _, err := s.Create(t.Context(), newParams("a@example.com", hash)); err != nil {
		t.Fatal(err)
	}
	taken := newParams("a@example.com", hash)
	_, err := s.Create(t.Context(), taken)
	if !errors.Is(err, domain.ErrEmailTaken) {
		t.Errorf("err: got %v, want domain.ErrEmailTaken", err)
	}
	if hasSession(t, db, taken.TokenHash) {
		t.Error("a taken email stored a session")
	}
}

// When the session insert fails, the user insert is rolled back: the
// token_hash unique constraint fails a session whose hash another session
// has, and no user with the new email remains.
func TestStore_Create_RollsBack(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	s := NewStore(db)
	other := newParams("other@example.com", hash)
	if _, err := s.Create(t.Context(), other); err != nil {
		t.Fatal(err)
	}

	p := newParams("new@example.com", hash)
	p.TokenHash = other.TokenHash
	_, err := s.Create(t.Context(), p)
	testkit.AssertPgCode(t, err, testkit.PgCodeUniqueViolation)
	if errors.Is(err, domain.ErrEmailTaken) {
		t.Errorf("err: got %v, want it not domain.ErrEmailTaken", err)
	}
	if hasUser(t, db, p.Email) {
		t.Error("the user was stored although its session wasn't")
	}
}

func TestStore_Create_MaxLength(t *testing.T) {
	t.Parallel()

	db := testkit.NewDB(t)
	email := strings.Repeat("é", domain.EmailMaxLength-2) + "@b"
	if _, err := NewStore(db).Create(t.Context(), newParams(email, hash)); err != nil {
		t.Errorf("email at max length: %v", err)
	}
}

// The longest hash kit/password accepts fits, and so does the cap.
func TestStore_Create_PasswordHashLengths(t *testing.T) {
	t.Parallel()

	longest := "$argon2id$v=19$m=4194304,t=1024,p=255$" + strings.Repeat("A", 86) + "$" + strings.Repeat("A", 86)
	if len(longest) != 211 {
		t.Fatalf("longest hash: %d characters, want 211", len(longest))
	}
	atCap := hash + strings.Repeat("a", 255-len(hash))
	for i, h := range []string{longest, atCap} {
		email := fmt.Sprintf("hash-%d@example.com", i)
		if _, err := NewStore(testkit.NewDB(t)).Create(t.Context(), newParams(email, h)); err != nil {
			t.Errorf("%d-character hash: %v", len(h), err)
		}
	}
}

func TestStore_Create_CheckConstraints(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name           string
		params         createParams
		wantConstraint string
	}{
		{"empty email", newParams("", hash), "users_email_check"},
		{"no @", newParams("example.com", hash), "users_email_check"},
		{"two @", newParams("a@b@c", hash), "users_email_check"},
		{"nothing before @", newParams("@b", hash), "users_email_check"},
		{"email over max length", newParams(strings.Repeat("a", domain.EmailMaxLength-1)+"@b", hash), "users_email_check"},
		{"not an argon2id hash", newParams("a@b", "plain text"), "users_password_hash_check"},
		{"hash over 255 characters", newParams("a@b", hash+strings.Repeat("a", 256-len(hash))), "users_password_hash_check"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := NewStore(testkit.NewDB(t)).Create(t.Context(), tt.params)
			testkit.AssertPgConstraint(t, err, tt.wantConstraint)
		})
	}
}

func TestStore_Create_CanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := NewStore(testkit.NewDB(t)).Create(ctx, newParams("a@b", hash))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err: got %v, want %v", err, context.Canceled)
	}
}

// storedSession is a session row as the store tests read it.
type storedSession struct {
	tokenHash                                   []byte
	lastSeenAt, expiresAt, createdAt, updatedAt time.Time
}

// userSessions returns the stored sessions of the user with userID.
func userSessions(t *testing.T, db *sql.DB, userID string) []storedSession {
	t.Helper()
	rows, err := db.QueryContext(t.Context(),
		`SELECT token_hash, last_seen_at, expires_at, created_at, updated_at FROM sessions WHERE user_id = $1`, userID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var sessions []storedSession
	for rows.Next() {
		var s storedSession
		if err := rows.Scan(&s.tokenHash, &s.lastSeenAt, &s.expiresAt, &s.createdAt, &s.updatedAt); err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return sessions
}

// hasSession reports whether a session with tokenHash is stored.
func hasSession(t *testing.T, db *sql.DB, tokenHash []byte) bool {
	t.Helper()
	var ok bool
	if err := db.QueryRowContext(t.Context(),
		`SELECT EXISTS (SELECT 1 FROM sessions WHERE token_hash = $1)`, tokenHash,
	).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

// hasUser reports whether a user with email is stored.
func hasUser(t *testing.T, db *sql.DB, email string) bool {
	t.Helper()
	var ok bool
	if err := db.QueryRowContext(t.Context(),
		`SELECT EXISTS (SELECT 1 FROM users WHERE email = $1)`, email,
	).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}
