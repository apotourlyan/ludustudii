//go:build unit

package domain

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/token"
)

const day = 24 * time.Hour

func TestNewSessionPolicy(t *testing.T) {
	t.Parallel()

	p, err := NewSessionPolicy(7*day, 30*day)
	if err != nil {
		t.Fatalf("valid timeouts: %v", err)
	}
	if want := (SessionPolicy{idleTimeout: 7 * day, absoluteTimeout: 30 * day}); p != want {
		t.Errorf("policy: got %+v, want %+v", p, want)
	}
}

func TestNewSessionPolicy_Invalid(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name           string
		idle, absolute time.Duration
		want           []string
	}{
		{name: "zero idle", idle: 0, absolute: day, want: []string{"validate idle timeout: must be positive, got 0s"}},
		{name: "negative absolute", idle: day, absolute: -time.Hour, want: []string{"validate absolute timeout: must be at least 1s, got -1h0m0s"}},
		{name: "absolute under a second", idle: day, absolute: 500 * time.Millisecond, want: []string{"validate absolute timeout: must be at least 1s, got 500ms"}},
		{name: "both", want: []string{"validate idle timeout: ", "validate absolute timeout: "}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, err := NewSessionPolicy(tt.idle, tt.absolute)
			if err == nil {
				t.Fatalf("new policy: got %+v, want an error", p)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("new policy: got %q, want it to mention %q", err, want)
				}
			}
		})
	}
}

func TestSessionPolicy_ExpiresAt(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	policy := SessionPolicy{idleTimeout: 7 * day, absoluteTimeout: 30 * day}
	for _, tt := range []struct {
		name     string
		policy   SessionPolicy
		lastSeen time.Duration // after creation
		want     time.Duration // after creation
	}{
		{"new session: the idle timeout", policy, 0, 7 * day},
		{"used after a day: extended", policy, day, 8 * day},
		{"used after 23 days: idle meets the absolute limit", policy, 23 * day, 30 * day},
		{"used after 29 days: the absolute limit", policy, 29 * day, 30 * day},
		{"absolute limit shorter than idle: wins from the start", SessionPolicy{idleTimeout: time.Hour, absoluteTimeout: time.Minute}, 0, time.Minute},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.policy.ExpiresAt(created, created.Add(tt.lastSeen))
			if want := created.Add(tt.want); !got.Equal(want) {
				t.Errorf("expires at: got %v, want %v", got, want)
			}
		})
	}
}

// A session ends the absolute timeout after its creation, whatever the idle
// timeout.
func TestSessionPolicy_EndsAt(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name   string
		policy SessionPolicy
		want   time.Time
	}{
		{"absolute longer than idle", SessionPolicy{idleTimeout: 7 * day, absoluteTimeout: 30 * day}, created.Add(30 * day)},
		{"absolute shorter than idle", SessionPolicy{idleTimeout: time.Hour, absoluteTimeout: time.Minute}, created.Add(time.Minute)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.policy.EndsAt(created); !got.Equal(tt.want) {
				t.Errorf("ends at: got %v, want %v", got, tt.want)
			}
		})
	}
}

// A use is recorded once SessionTouchInterval has passed since the last one,
// and never for a clock that went back.
func TestSessionPolicy_NeedsTouch(t *testing.T) {
	t.Parallel()

	p := SessionPolicy{idleTimeout: 7 * day, absoluteTimeout: 30 * day}
	lastSeen := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		since time.Duration
		want  bool
	}{
		{0, false},
		{59 * time.Second, false},
		{time.Minute, true},
		{time.Hour, true},
		{-time.Second, false}, // a clock that went back
	} {
		if got := p.NeedsTouch(lastSeen, lastSeen.Add(tt.since)); got != tt.want {
			t.Errorf("%v after the last use: got %v, want %v", tt.since, got, tt.want)
		}
	}
}

// The session cookie is one a browser accepts under the __Host- prefix, with
// the absolute timeout as its lifetime.
func TestSessionCookie(t *testing.T) {
	t.Parallel()

	c := SessionCookie("token", SessionPolicy{idleTimeout: time.Minute, absoluteTimeout: 90 * time.Minute})
	want := http.Cookie{
		Name: "__Host-session", Value: "token", Path: "/", MaxAge: 5400,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}
	if c.String() != want.String() {
		t.Errorf("cookie: got %q, want %q", c.String(), want.String())
	}
	if err := c.Valid(); err != nil {
		t.Errorf("cookie: %v", err)
	}
	if c.Domain != "" {
		t.Errorf("cookie has Domain %q, which __Host- forbids", c.Domain)
	}
}

// The expired cookie is the session cookie with an empty value and
// Max-Age=0, so a browser deletes the cookie that SessionCookie set.
func TestExpiredSessionCookie(t *testing.T) {
	t.Parallel()

	c := ExpiredSessionCookie()
	const wantString = "__Host-session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax"
	if c.String() != wantString {
		t.Errorf("cookie: got %q, want %q", c.String(), wantString)
	}

	// Apart from the value and Max-Age, it has SessionCookie's attributes.
	set := SessionCookie("token", SessionPolicy{idleTimeout: time.Minute, absoluteTimeout: 90 * time.Minute})
	set.Value, set.MaxAge = "", -1
	if c.String() != set.String() {
		t.Errorf("cookie: got %q, want SessionCookie's attributes %q", c.String(), set.String())
	}
	if err := c.Valid(); err != nil {
		t.Errorf("cookie: %v", err)
	}
}

// SessionToken finds the token in the session cookie, with its hash, and
// SessionTokenHash finds that hash.
func TestSessionToken(t *testing.T) {
	t.Parallel()

	want := token.New()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/sessions", nil)
	r.AddCookie(&http.Cookie{Name: "other", Value: token.New().Value})
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: want.Value})
	got, ok := SessionToken(r)
	if !ok {
		t.Fatal("session token: not found")
	}
	if got.Value != want.Value || !bytes.Equal(got.Hash, want.Hash) {
		t.Errorf("session token: got hash %x, want %x", got.Hash, want.Hash)
	}
	if got := SessionTokenHash(r); !bytes.Equal(got, want.Hash) {
		t.Errorf("session token hash: got %x, want %x", got, want.Hash)
	}
}

// SessionToken reports false, and SessionTokenHash returns nil, without a
// session cookie, or when the cookie's value isn't a token.
func TestSessionToken_None(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name   string
		cookie *http.Cookie
	}{
		{"no cookie", nil},
		{"another cookie", &http.Cookie{Name: "session", Value: token.New().Value}},
		{"not a token", &http.Cookie{Name: SessionCookieName, Value: "not-a-token"}},
		{"empty", &http.Cookie{Name: SessionCookieName, Value: ""}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/sessions", nil)
			if tt.cookie != nil {
				r.AddCookie(tt.cookie)
			}
			if got, ok := SessionToken(r); ok || got.Hash != nil {
				t.Errorf("session token: got %v, %x; want none", ok, got.Hash)
			}
			if got := SessionTokenHash(r); got != nil {
				t.Errorf("session token hash: got %x, want nil", got)
			}
		})
	}
}
