//go:build unit

package sessions

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	userID    = "019a0000-0000-7000-8000-0000000000aa"
	sessionID = "019a0000-0000-7000-8000-0000000000bb"
)

var start = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

// mockStore records what Create is given and returns it as stored.
type mockStore struct {
	created []NewSession
	err     error
}

func (s *mockStore) Create(_ context.Context, n NewSession) (Session, error) {
	if s.err != nil {
		return Session{}, s.err
	}
	s.created = append(s.created, n)
	return Session{ID: sessionID, UserID: n.UserID, LastSeenAt: n.LastSeenAt, ExpiresAt: n.ExpiresAt, CreatedAt: start}, nil
}

func newTestManager(store Store) *Manager {
	return &Manager{
		store:  store,
		policy: Policy{IdleTimeout: 7 * day, AbsoluteTimeout: 30 * day},
		now:    func() time.Time { return start },
	}
}

func TestManager_Start(t *testing.T) {
	t.Parallel()

	store := &mockStore{}
	rec := httptest.NewRecorder()
	s, err := newTestManager(store).Start(t.Context(), rec, userID)
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != sessionID {
		t.Errorf("session: got %+v, want the stored one", s)
	}
	if len(store.created) != 1 {
		t.Fatalf("stored sessions: got %d, want 1", len(store.created))
	}
	n := store.created[0]
	if n.UserID != userID || !n.LastSeenAt.Equal(start) || !n.ExpiresAt.Equal(start.Add(7*day)) {
		t.Errorf("stored: got %+v, want last seen now and expiring after the idle timeout", n)
	}

	header := rec.Header().Get("Set-Cookie")
	for _, want := range []string{"__Host-session=", "Path=/", "Max-Age=2592000", "HttpOnly", "Secure", "SameSite=Lax"} {
		if !strings.Contains(header, want) {
			t.Errorf("Set-Cookie %q lacks %q", header, want)
		}
	}
	if strings.Contains(header, "Domain") {
		t.Errorf("Set-Cookie %q has a Domain, which __Host- forbids", header)
	}

	// The store gets the SHA-256 of the 32 decoded bytes, never the token.
	token := rec.Result().Cookies()[0].Value
	raw, err := tokenEncoding.DecodeString(token)
	if err != nil || len(raw) != tokenBytes || len(token) != 43 {
		t.Fatalf("token %q: %d bytes, %v; want 32 bytes as 43 base64url characters", token, len(raw), err)
	}
	if sum := sha256.Sum256(raw); string(n.TokenHash) != string(sum[:]) {
		t.Errorf("stored hash %x, want the token's SHA-256 %x", n.TokenHash, sum)
	}
}

// When the store fails, Start returns its error and sets no cookie.
func TestManager_Start_StoreError(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("boom")
	rec := httptest.NewRecorder()
	_, err := newTestManager(&mockStore{err: storeErr}).Start(t.Context(), rec, userID)
	if !errors.Is(err, storeErr) {
		t.Errorf("error: got %v, want %v", err, storeErr)
	}
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("Set-Cookie: got %q, want none", got)
	}
}

func TestNewToken(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	for range 100 {
		token, hash := newToken()
		if seen[token] {
			t.Fatalf("token repeated: %q", token)
		}
		seen[token] = true
		raw, err := tokenEncoding.DecodeString(token)
		if err != nil || len(raw) != tokenBytes {
			t.Fatalf("token %q: %d bytes, %v; want %d", token, len(raw), err, tokenBytes)
		}
		if sum := sha256.Sum256(raw); string(hash) != string(sum[:]) {
			t.Fatalf("hash of %q: got %x, want %x", token, hash, sum)
		}
	}
}

// The cookie the Manager sets is one a browser accepts under the __Host-
// prefix, with the absolute timeout as its lifetime.
func TestManager_Cookie(t *testing.T) {
	t.Parallel()

	m := newTestManager(&mockStore{})
	m.policy.AbsoluteTimeout = 90 * time.Minute
	c := m.cookie("token")
	want := http.Cookie{
		Name: "__Host-session", Value: "token", Path: "/", MaxAge: 5400,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}
	if c.String() != want.String() {
		t.Errorf("cookie: got %q, want %q", c.String(), want.String())
	}
}
