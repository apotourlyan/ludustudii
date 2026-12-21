//go:build unit

package login

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/erresp"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/token"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

const (
	userID     = "019a0000-0000-7000-8000-000000000001"
	sessionID  = "019a0000-0000-7000-8000-000000000002"
	storedHash = "$argon2id$stored"

	// The session a request carries, which may be another user's.
	carriedID     = "019a0000-0000-7000-8000-000000000003"
	carriedUserID = "019a0000-0000-7000-8000-000000000004"
)

// The fixed clock of the test Handler. Under its policy (newPolicy with the
// default timeouts), a new session expires after the idle timeout, at
// expiresAt. The succeeding store creates it at createdAt, a moment after
// the clock, as the database would, so it ends 30 days after createdAt.
var (
	start     = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	expiresAt = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	createdAt = time.Date(2026, 11, 28, 9, 0, 0, 5000, time.UTC)
)

// newPolicy returns the session policy for the timeouts, failing the test if
// they are invalid.
func newPolicy(t *testing.T, idle, absolute time.Duration) domain.SessionPolicy {
	t.Helper()
	p, err := domain.NewSessionPolicy(idle, absolute)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// defaultPolicy returns the policy of the test Handler: 7 days idle and 30
// days in all.
func defaultPolicy(t *testing.T) domain.SessionPolicy {
	t.Helper()
	return newPolicy(t, 7*24*time.Hour, 30*24*time.Hour)
}

type mockStore struct {
	findFn       func(ctx context.Context, email string) (findUserResult, error)
	updateHashFn func(ctx context.Context, userID, hash string) error
	deleteFn     func(ctx context.Context, tokenHash []byte) (*deleteSessionResult, error)
	createFn     func(ctx context.Context, n createSessionParams) (createSessionResult, error)
}

func (m *mockStore) FindUser(ctx context.Context, email string) (findUserResult, error) {
	return m.findFn(ctx, email)
}

func (m *mockStore) UpdatePasswordHash(ctx context.Context, userID, hash string) error {
	return m.updateHashFn(ctx, userID, hash)
}

func (m *mockStore) DeleteSession(ctx context.Context, tokenHash []byte) (*deleteSessionResult, error) {
	return m.deleteFn(ctx, tokenHash)
}

func (m *mockStore) CreateSession(ctx context.Context, n createSessionParams) (createSessionResult, error) {
	return m.createFn(ctx, n)
}

// publisherFunc is a publisher that calls itself.
type publisherFunc func(ctx context.Context, event dispatch.Keyed)

func (f publisherFunc) Publish(ctx context.Context, event dispatch.Keyed) {
	f(ctx, event)
}

// noPublisher returns a publisher that fails the test on any event.
func noPublisher(t *testing.T) publisherFunc {
	t.Helper()
	return func(_ context.Context, event dispatch.Keyed) { t.Fatalf("unexpected event published: %v", event) }
}

type mockHasher struct {
	hashFn        func(ctx context.Context, password string) (string, error)
	verifyFn      func(ctx context.Context, password, encoded string) (bool, error)
	verifyDummyFn func(ctx context.Context, password string) error
	needsRehashFn func(encoded string) bool
}

func (m *mockHasher) Hash(ctx context.Context, password string) (string, error) {
	return m.hashFn(ctx, password)
}

func (m *mockHasher) Verify(ctx context.Context, password, encoded string) (bool, error) {
	return m.verifyFn(ctx, password, encoded)
}

func (m *mockHasher) VerifyDummy(ctx context.Context, password string) error {
	return m.verifyDummyFn(ctx, password)
}

func (m *mockHasher) NeedsRehash(encoded string) bool {
	return m.needsRehashFn(encoded)
}

// fakeLimiter answers with allow and wait, and records the keys and times
// it was asked about.
type fakeLimiter struct {
	allow bool
	wait  time.Duration
	keys  []string
	times []time.Time
}

func (f *fakeLimiter) Allow(key string, now time.Time) (bool, time.Duration) {
	f.keys = append(f.keys, key)
	f.times = append(f.times, now)
	if f.allow {
		return true, 0
	}
	return false, f.wait
}

// fakeFailureLimiter answers Check with allow and wait, and records the keys
// and times it was asked about and the tokens taken from it.
type fakeFailureLimiter struct {
	allow   bool
	wait    time.Duration
	checked []string
	taken   []string
	times   []time.Time
}

func (f *fakeFailureLimiter) Check(key string, now time.Time) (bool, time.Duration) {
	f.checked = append(f.checked, key)
	f.times = append(f.times, now)
	if f.allow {
		return true, 0
	}
	return false, f.wait
}

func (f *fakeFailureLimiter) Take(key string, now time.Time) {
	f.taken = append(f.taken, key)
	f.times = append(f.times, now)
}

type mocks struct {
	store        *mockStore
	hasher       *mockHasher
	ipLimit      *fakeLimiter
	accountLimit *fakeFailureLimiter
}

func testContext(t *testing.T, body string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/sessions", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req, httptest.NewRecorder()
}

// testHandler returns a Handler on the fixed clock and policy whose binding
// and validation succeed without effects, whose limits allow every login,
// and whose store and hasher fail the test unless setup replaces them.
func testHandler(t *testing.T, setup func(*Handler, *mocks)) *Handler {
	t.Helper()
	m := &mocks{
		store: &mockStore{
			findFn: func(context.Context, string) (findUserResult, error) {
				t.Fatal("unexpected call to findFn")
				return findUserResult{}, nil
			},
			updateHashFn: func(context.Context, string, string) error {
				t.Fatal("unexpected call to updateHashFn")
				return nil
			},
			deleteFn: func(context.Context, []byte) (*deleteSessionResult, error) {
				t.Fatal("unexpected call to deleteFn")
				return nil, nil //nolint:nilnil // Unreachable: t.Fatal stops the test.
			},
			createFn: func(context.Context, createSessionParams) (createSessionResult, error) {
				t.Fatal("unexpected call to createFn")
				return createSessionResult{}, nil
			},
		},
		hasher: &mockHasher{
			hashFn: func(context.Context, string) (string, error) {
				t.Fatal("unexpected call to hashFn")
				return "", nil
			},
			verifyFn: func(context.Context, string, string) (bool, error) {
				t.Fatal("unexpected call to verifyFn")
				return false, nil
			},
			verifyDummyFn: func(context.Context, string) error {
				t.Fatal("unexpected call to verifyDummyFn")
				return nil
			},
			needsRehashFn: func(string) bool {
				t.Fatal("unexpected call to needsRehashFn")
				return false
			},
		},
		ipLimit:      &fakeLimiter{allow: true},
		accountLimit: &fakeFailureLimiter{allow: true},
	}
	h := &Handler{
		store:    m.store,
		hasher:   m.hasher,
		policy:   defaultPolicy(t),
		limits:   Limits{PerIP: m.ipLimit, PerAccount: m.accountLimit},
		events:   noPublisher(t),
		now:      func() time.Time { return start },
		bind:     func(*http.Request, any) error { return nil },
		validate: func(request) error { return nil },
	}
	if setup != nil {
		setup(h, m)
	}
	return h
}

// unknown makes the email unknown, with verifying the dummy hash succeeding.
func unknown(m *mocks) {
	m.store.findFn = func(context.Context, string) (findUserResult, error) { return findUserResult{}, kit.ErrNotFound }
	m.hasher.verifyDummyFn = func(context.Context, string) error { return nil }
}

// succeed makes every step succeed: the user exists, the password matches,
// its hash is current, a carried session is deleted and the new session is
// stored as given, created at createdAt.
func succeed(m *mocks) {
	m.store.findFn = func(_ context.Context, email string) (findUserResult, error) {
		return findUserResult{ID: userID, Email: email, PasswordHash: storedHash}, nil
	}
	m.hasher.verifyFn = func(context.Context, string, string) (bool, error) { return true, nil }
	m.hasher.needsRehashFn = func(string) bool { return false }
	m.store.deleteFn = func(context.Context, []byte) (*deleteSessionResult, error) {
		return nil, nil //nolint:nilnil // Nil means no session had the token.
	}
	m.store.createFn = func(_ context.Context, n createSessionParams) (createSessionResult, error) {
		return createSessionResult{ID: sessionID, ExpiresAt: n.ExpiresAt, CreatedAt: createdAt}, nil
	}
}

func TestHandler_Handle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		setup       func(*Handler, *mocks)
		wantCode    int
		wantErrCode string
	}{
		{
			name: "binding error",
			setup: func(h *Handler, _ *mocks) {
				h.bind = func(*http.Request, any) error {
					return &httpkit.StatusError{Code: http.StatusBadRequest, Response: erresp.Binding()}
				}
			},
			wantCode:    http.StatusBadRequest,
			wantErrCode: erresp.CodeBinding,
		},
		{
			name:        "validation error",
			setup:       func(h *Handler, _ *mocks) { h.validate = func(request) error { return errors.New("") } },
			wantCode:    http.StatusBadRequest,
			wantErrCode: erresp.CodeValidation,
		},
		{
			name:        "unknown email",
			setup:       func(_ *Handler, m *mocks) { unknown(m) },
			wantCode:    http.StatusUnauthorized,
			wantErrCode: erresp.CodeInvalidCredentials,
		},
		{
			name: "store error",
			setup: func(_ *Handler, m *mocks) {
				m.store.findFn = func(context.Context, string) (findUserResult, error) { return findUserResult{}, errors.New("") }
			},
			wantCode: http.StatusInternalServerError,
		},
		{
			name: "wrong password",
			setup: func(_ *Handler, m *mocks) {
				succeed(m)
				m.hasher.verifyFn = func(context.Context, string, string) (bool, error) { return false, nil }
			},
			wantCode:    http.StatusUnauthorized,
			wantErrCode: erresp.CodeInvalidCredentials,
		},
		{
			name: "verify error",
			setup: func(_ *Handler, m *mocks) {
				succeed(m)
				m.hasher.verifyFn = func(context.Context, string, string) (bool, error) { return false, errors.New("") }
			},
			wantCode: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, rec := testContext(t, `{}`)
			err := testHandler(t, tt.setup).Handle(rec, r)
			if err == nil {
				t.Fatal("expected returned error")
			}
			if rec.Body.Len() != 0 || len(rec.Header()) != 0 {
				t.Fatalf("response written: %v %s", rec.Header(), rec.Body.String())
			}
			if tt.wantCode == http.StatusInternalServerError {
				if httpkit.StatusCode(err) != 0 {
					t.Fatalf("expected untyped error, got %v", err)
				}
				return
			}
			se, ok := errors.AsType[*httpkit.StatusError](err)
			if !ok || se.Code != tt.wantCode || se.Response.Code != tt.wantErrCode {
				t.Fatalf("returned error: got %#v, want %d %s", err, tt.wantCode, tt.wantErrCode)
			}
		})
	}
}

// Over the per-IP limit, a login is refused with 429 and the wait in
// Retry-After before its body is read: the store and hasher aren't called,
// even for a body that wouldn't bind or validate.
func TestHandler_OverIPLimit(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ name, body string }{
		{"valid body", `{"email":"user@example.com","password":"correct horse battery staple"}`},
		{"malformed body", `{"email":`},
		{"invalid body", `{"email":"","password":""}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, rec := testContext(t, tt.body)
			var limit *fakeLimiter
			h := testHandler(t, func(h *Handler, m *mocks) {
				m.ipLimit.allow, m.ipLimit.wait = false, 6500*time.Millisecond
				limit = m.ipLimit
				h.bind, h.validate = bind, validate
			})
			err := h.Handle(rec, r)
			se, ok := errors.AsType[*httpkit.StatusError](err)
			if !ok || se.Code != http.StatusTooManyRequests || se.Response.Code != erresp.CodeTooManyRequests {
				t.Fatalf("returned error: got %#v, want 429 %s", err, erresp.CodeTooManyRequests)
			}
			if got := se.Header.Get("Retry-After"); got != "7" {
				t.Errorf("Retry-After: got %q, want 7", got)
			}
			if rec.Body.Len() != 0 || len(rec.Header()) != 0 {
				t.Errorf("response written: %v %s", rec.Header(), rec.Body.String())
			}
			if len(limit.times) != 1 || !limit.times[0].Equal(start) {
				t.Errorf("limit asked at %v, want once at the handler's clock, %v", limit.times, start)
			}
		})
	}
}

// Over the account's limit on failed logins, a login is refused with 429
// and the wait in Retry-After before the user is looked up or any password
// hashed: testHandler's default store and hasher would fail the test.
func TestHandler_OverAccountLimit(t *testing.T) {
	t.Parallel()

	r, rec := testContext(t, `{}`)
	var limit *fakeFailureLimiter
	h := testHandler(t, func(h *Handler, m *mocks) {
		m.accountLimit.allow, m.accountLimit.wait = false, 15*time.Minute
		limit = m.accountLimit
		h.bind = func(_ *http.Request, i any) error {
			*i.(*request) = request{Email: "user@example.com", Password: "correct horse battery staple"}
			return nil
		}
	})
	err := h.Handle(rec, r)
	se, ok := errors.AsType[*httpkit.StatusError](err)
	if !ok || se.Code != http.StatusTooManyRequests || se.Response.Code != erresp.CodeTooManyRequests {
		t.Fatalf("returned error: got %#v, want 429 %s", err, erresp.CodeTooManyRequests)
	}
	if got := se.Header.Get("Retry-After"); got != "900" {
		t.Errorf("Retry-After: got %q, want 900", got)
	}
	if rec.Body.Len() != 0 || len(rec.Header()) != 0 {
		t.Errorf("response written: %v %s", rec.Header(), rec.Body.String())
	}
	if len(limit.checked) != 1 || limit.checked[0] != "user@example.com" || !limit.times[0].Equal(start) {
		t.Errorf("checked %q at %v, want user@example.com once at %v", limit.checked, limit.times, start)
	}
	if len(limit.taken) != 0 {
		t.Errorf("a refused login took %q", limit.taken)
	}
}

// An unknown email and a wrong password each take a token from the account's
// limit, after checking it, at the handler's clock.
func TestHandler_FailureTakesToken(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name  string
		setup func(*mocks)
	}{
		{"unknown email", unknown},
		{"wrong password", func(m *mocks) {
			succeed(m)
			m.hasher.verifyFn = func(context.Context, string, string) (bool, error) { return false, nil }
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, rec := testContext(t, `{}`)
			var limit *fakeFailureLimiter
			h := testHandler(t, func(h *Handler, m *mocks) {
				tt.setup(m)
				limit = m.accountLimit
				h.bind = func(_ *http.Request, i any) error {
					*i.(*request) = request{Email: "user@example.com", Password: "the wrong password"}
					return nil
				}
			})
			if err := h.Handle(rec, r); err != httpkit.ErrInvalidCredentials { //nolint:errorlint // The error must be the sentinel itself.
				t.Fatalf("returned error: got %v, want httpkit.ErrInvalidCredentials", err)
			}
			if len(limit.checked) != 1 || len(limit.taken) != 1 || limit.taken[0] != "user@example.com" {
				t.Errorf("checked %q, took %q; want user@example.com once each", limit.checked, limit.taken)
			}
			for _, at := range limit.times {
				if !at.Equal(start) {
					t.Errorf("account limit asked at %v, want the handler's clock, %v", at, start)
				}
			}
		})
	}
}

// An unknown email and a wrong password return the very same error, so the
// response doesn't say which.
func TestHandler_SameFailure(t *testing.T) {
	t.Parallel()

	unknownEmail := testHandler(t, func(_ *Handler, m *mocks) { unknown(m) })
	wrong := testHandler(t, func(_ *Handler, m *mocks) {
		succeed(m)
		m.hasher.verifyFn = func(context.Context, string, string) (bool, error) { return false, nil }
	})
	r1, rec1 := testContext(t, `{}`)
	r2, rec2 := testContext(t, `{}`)
	err1, err2 := unknownEmail.Handle(rec1, r1), wrong.Handle(rec2, r2)
	if err1 != httpkit.ErrInvalidCredentials || err2 != httpkit.ErrInvalidCredentials { //nolint:errorlint // Both must be the sentinel itself, not merely wrap it.
		t.Errorf("unknown email %v, wrong password %v; want httpkit.ErrInvalidCredentials for both", err1, err2)
	}
}

// An unknown email has the hasher verify the request's password against its
// dummy hash, with the request's context, so it takes as long as a wrong
// password, and fails with invalid_credentials without storing a session.
func TestHandler_UnknownEmail(t *testing.T) {
	t.Parallel()

	r, rec := testContext(t, `{}`)
	var verified []string
	h := testHandler(t, func(h *Handler, m *mocks) {
		unknown(m)
		h.bind = func(_ *http.Request, i any) error {
			*i.(*request) = request{Email: "nobody@example.com", Password: "correct horse battery staple"}
			return nil
		}
		m.hasher.verifyDummyFn = func(ctx context.Context, pw string) error {
			if ctx != r.Context() {
				t.Error("verify dummy: got a context other than the request's")
			}
			verified = append(verified, pw)
			return nil
		}
	})
	if err := h.Handle(rec, r); err != httpkit.ErrInvalidCredentials { //nolint:errorlint // The error must be the sentinel itself.
		t.Fatalf("returned error: got %v, want httpkit.ErrInvalidCredentials", err)
	}
	if want := "correct horse battery staple"; len(verified) != 1 || verified[0] != want {
		t.Errorf("verified %q, want one verification of %q", verified, want)
	}
}

// When verifying the dummy hash fails, such as the request ending while it
// waits for a hashing slot, the hasher's error is returned as is.
func TestHandler_UnknownEmail_VerifyError(t *testing.T) {
	t.Parallel()

	verifyErr := fmt.Errorf("wait for a hashing slot: %w", context.Canceled)
	r, rec := testContext(t, `{}`)
	h := testHandler(t, func(_ *Handler, m *mocks) {
		unknown(m)
		m.hasher.verifyDummyFn = func(context.Context, string) error { return verifyErr }
	})
	if err := h.Handle(rec, r); err != verifyErr { //nolint:errorlint // The error must be returned as is.
		t.Fatalf("returned error: got %v, want %v", err, verifyErr)
	}
}

// The request's context reaches every step, the stored hash is verified,
// and the session stored for the user found is last used now, expires by the
// policy and holds the hash of the token the cookie carries.
func TestHandler_Success(t *testing.T) {
	t.Parallel()

	r, rec := testContext(t, `{}`)
	var verified string
	var stored []createSessionParams
	var limit *fakeLimiter
	var accountLimit *fakeFailureLimiter
	h := testHandler(t, func(h *Handler, m *mocks) {
		succeed(m)
		limit, accountLimit = m.ipLimit, m.accountLimit
		h.bind = func(_ *http.Request, i any) error {
			*i.(*request) = request{Email: "user@example.com", Password: "correct horse battery staple"}
			return nil
		}
		find, create := m.store.findFn, m.store.createFn
		m.store.findFn = func(ctx context.Context, email string) (findUserResult, error) {
			if ctx != r.Context() {
				t.Error("find: got a context other than the request's")
			}
			return find(ctx, email)
		}
		m.hasher.verifyFn = func(ctx context.Context, pw, encoded string) (bool, error) {
			if ctx != r.Context() {
				t.Error("verify: got a context other than the request's")
			}
			verified = pw + " against " + encoded
			return true, nil
		}
		m.store.createFn = func(ctx context.Context, n createSessionParams) (createSessionResult, error) {
			if ctx != r.Context() {
				t.Error("create: got a context other than the request's")
			}
			stored = append(stored, n)
			return create(ctx, n)
		}
	})
	if err := h.Handle(rec, r); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusCreated {
		t.Fatalf("status: got %d, want 201", rec.Code)
	}
	if len(limit.times) != 1 || !limit.times[0].Equal(start) {
		t.Errorf("limit asked at %v, want once at the handler's clock, %v", limit.times, start)
	}
	if len(accountLimit.checked) != 1 || len(accountLimit.taken) != 0 {
		t.Errorf("account limit checked %q, took %q; want one check and no token", accountLimit.checked, accountLimit.taken)
	}
	if want := "correct horse battery staple against " + storedHash; verified != want {
		t.Errorf("verified %q, want %q", verified, want)
	}
	if len(stored) != 1 {
		t.Fatalf("stored sessions: got %d, want 1", len(stored))
	}
	n := stored[0]
	if n.UserID != userID || !n.LastSeenAt.Equal(start) || !n.ExpiresAt.Equal(expiresAt) {
		t.Errorf("stored: got %+v, want user %s, last seen %v, expiring %v", n, userID, start, expiresAt)
	}

	// The cookie is the domain's session cookie, and the store gets the
	// SHA-256 of the token's 32 bytes, never the token.
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies: got %d, want 1", len(cookies))
	}
	tok := cookies[0].Value
	if got := rec.Header().Get("Location"); got != "/api/sessions/current" {
		t.Errorf("Location: got %q, want /api/sessions/current", got)
	}
	if got, want := rec.Header().Get("Set-Cookie"), domain.SessionCookie(tok, defaultPolicy(t)).String(); got != want {
		t.Errorf("Set-Cookie: got %q, want %q", got, want)
	}
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token %q: %d bytes, %v; want 32", tok, len(raw), err)
	}
	if sum := sha256.Sum256(raw); !bytes.Equal(n.TokenHash, sum[:]) {
		t.Errorf("stored hash %x, want the token's SHA-256 %x", n.TokenHash, sum)
	}

	assertJSON(t, rec.Body.Bytes(),
		`{"id":"`+sessionID+`","expires_at":"2026-12-05T09:00:00Z","ends_at":"2026-12-28T09:00:00.000005Z","user":{"id":"`+userID+`","email":"user@example.com"}}`)
}

// A current hash is checked for a rehash but not rehashed: the hasher
// doesn't hash and the store doesn't update, which testHandler's defaults
// would fail the test for.
func TestHandler_CurrentHash(t *testing.T) {
	t.Parallel()

	r, rec := testContext(t, `{}`)
	var asked []string
	h := testHandler(t, func(_ *Handler, m *mocks) {
		succeed(m)
		m.hasher.needsRehashFn = func(encoded string) bool {
			asked = append(asked, encoded)
			return false
		}
	})
	if err := h.Handle(rec, r); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != storedHash {
		t.Errorf("needs rehash asked about %q, want only %q", asked, storedHash)
	}
	if rec.Code != http.StatusCreated {
		t.Errorf("status: got %d, want 201", rec.Code)
	}
}

// An outdated hash is replaced before the session starts: the hasher hashes
// the request's password with the request's context, and the store gets the
// new hash for the user found.
func TestHandler_Rehash(t *testing.T) {
	t.Parallel()

	const newHash = "$argon2id$new"
	r, rec := testContext(t, `{}`)
	var steps []string
	h := testHandler(t, func(h *Handler, m *mocks) {
		succeed(m)
		h.bind = func(_ *http.Request, i any) error {
			*i.(*request) = request{Email: "user@example.com", Password: "correct horse battery staple"}
			return nil
		}
		m.hasher.needsRehashFn = func(encoded string) bool { return encoded == storedHash }
		m.hasher.hashFn = func(ctx context.Context, pw string) (string, error) {
			if ctx != r.Context() {
				t.Error("hash: got a context other than the request's")
			}
			steps = append(steps, "hash "+pw)
			return newHash, nil
		}
		m.store.updateHashFn = func(ctx context.Context, id, encoded string) error {
			if ctx != r.Context() {
				t.Error("update hash: got a context other than the request's")
			}
			steps = append(steps, "update "+id+" to "+encoded)
			return nil
		}
		create := m.store.createFn
		m.store.createFn = func(ctx context.Context, n createSessionParams) (createSessionResult, error) {
			steps = append(steps, "create session")
			return create(ctx, n)
		}
	})
	if err := h.Handle(rec, r); err != nil {
		t.Fatal(err)
	}
	want := []string{"hash correct horse battery staple", "update " + userID + " to " + newHash, "create session"}
	if strings.Join(steps, "\n") != strings.Join(want, "\n") {
		t.Errorf("steps:\n got %q\nwant %q", steps, want)
	}
	if rec.Code != http.StatusCreated {
		t.Errorf("status: got %d, want 201", rec.Code)
	}
}

// A failure to hash or to store the new hash, such as the request ending
// while it waits for a hashing slot, is returned as is: no session is
// created and no cookie is set.
func TestHandler_RehashError(t *testing.T) {
	t.Parallel()

	rehashErr := fmt.Errorf("wait for a hashing slot: %w", context.Canceled)
	for _, tt := range []struct {
		name  string
		setup func(*mocks)
	}{
		{"hash", func(m *mocks) {
			m.hasher.hashFn = func(context.Context, string) (string, error) { return "", rehashErr }
		}},
		{"update", func(m *mocks) {
			m.hasher.hashFn = func(context.Context, string) (string, error) { return "$argon2id$new", nil }
			m.store.updateHashFn = func(context.Context, string, string) error { return rehashErr }
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, rec := testContext(t, `{}`)
			h := testHandler(t, func(_ *Handler, m *mocks) {
				succeed(m)
				m.hasher.needsRehashFn = func(string) bool { return true }
				tt.setup(m)
				m.store.createFn = func(context.Context, createSessionParams) (createSessionResult, error) {
					t.Fatal("unexpected call to createFn")
					return createSessionResult{}, nil
				}
			})
			if err := h.Handle(rec, r); err != rehashErr { //nolint:errorlint // The error must be returned as is.
				t.Fatalf("returned error: got %v, want %v", err, rehashErr)
			}
			if rec.Body.Len() != 0 || len(rec.Header()) != 0 {
				t.Errorf("response written: %v %s", rec.Header(), rec.Body.String())
			}
		})
	}
}

// A carried session is deleted after the password is verified and rehashed
// and before the new session is created: the store gets the hash of the
// cookie's token, with the request's context, the deleted session is
// published once it's deleted, with the request's context and the session's
// and its user's IDs, and the new cookie carries a new token.
func TestHandler_DeletesCarriedSession(t *testing.T) {
	t.Parallel()

	carried := token.New()
	r, rec := testContext(t, `{}`)
	r.AddCookie(&http.Cookie{Name: domain.SessionCookieName, Value: carried.Value})
	var steps []string
	h := testHandler(t, func(h *Handler, m *mocks) {
		succeed(m)
		h.events = publisherFunc(func(ctx context.Context, event dispatch.Keyed) {
			if ctx != r.Context() {
				t.Error("publish: got a context other than the request's")
			}
			steps = append(steps, fmt.Sprintf("publish %+v", event))
		})
		m.hasher.needsRehashFn = func(string) bool { return true }
		m.hasher.hashFn = func(context.Context, string) (string, error) { return "$argon2id$new", nil }
		m.store.updateHashFn = func(context.Context, string, string) error {
			steps = append(steps, "update hash")
			return nil
		}
		m.store.deleteFn = func(ctx context.Context, tokenHash []byte) (*deleteSessionResult, error) {
			if ctx != r.Context() {
				t.Error("delete: got a context other than the request's")
			}
			if !bytes.Equal(tokenHash, carried.Hash) {
				t.Errorf("delete: got hash %x, want the carried token's %x", tokenHash, carried.Hash)
			}
			steps = append(steps, "delete session")
			return &deleteSessionResult{SessionID: carriedID, UserID: carriedUserID}, nil
		}
		create := m.store.createFn
		m.store.createFn = func(ctx context.Context, n createSessionParams) (createSessionResult, error) {
			steps = append(steps, "create session")
			return create(ctx, n)
		}
	})
	if err := h.Handle(rec, r); err != nil {
		t.Fatal(err)
	}
	published := fmt.Sprintf("publish %+v", contract.SessionDeleted{UserID: carriedUserID, SessionID: carriedID, Replaced: true})
	want := []string{"update hash", "delete session", published, "create session"}
	if strings.Join(steps, "\n") != strings.Join(want, "\n") {
		t.Errorf("steps:\n got %q\nwant %q", steps, want)
	}
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].Value == carried.Value {
		t.Errorf("cookies: got %v, want one with a new token", c)
	}
}

// Without a session cookie, or with one whose value isn't a token, there is
// nothing to delete: testHandler's default deleteFn would fail the test.
func TestHandler_NoCarriedSession(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name   string
		cookie *http.Cookie
	}{
		{"no cookie", nil},
		{"another cookie", &http.Cookie{Name: "session", Value: token.New().Value}},
		{"malformed", &http.Cookie{Name: domain.SessionCookieName, Value: "not-a-token"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, rec := testContext(t, `{}`)
			if tt.cookie != nil {
				r.AddCookie(tt.cookie)
			}
			h := testHandler(t, func(_ *Handler, m *mocks) {
				succeed(m)
				m.store.deleteFn = func(context.Context, []byte) (*deleteSessionResult, error) {
					t.Fatal("unexpected call to deleteFn")
					return nil, nil //nolint:nilnil // Unreachable: t.Fatal stops the test.
				}
			})
			if err := h.Handle(rec, r); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusCreated {
				t.Errorf("status: got %d, want 201", rec.Code)
			}
		})
	}
}

// When deleting the carried session fails, the store's error is returned as
// is: nothing is published, no session is created and no cookie is set.
func TestHandler_DeleteSessionError(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("boom")
	r, rec := testContext(t, `{}`)
	r.AddCookie(&http.Cookie{Name: domain.SessionCookieName, Value: token.New().Value})
	h := testHandler(t, func(_ *Handler, m *mocks) {
		succeed(m)
		m.store.deleteFn = func(context.Context, []byte) (*deleteSessionResult, error) {
			return nil, storeErr
		}
		m.store.createFn = func(context.Context, createSessionParams) (createSessionResult, error) {
			t.Fatal("unexpected call to createFn")
			return createSessionResult{}, nil
		}
	})
	if err := h.Handle(rec, r); err != storeErr { //nolint:errorlint // The error must be returned as is.
		t.Fatalf("returned error: got %v, want %v", err, storeErr)
	}
	if rec.Body.Len() != 0 || len(rec.Header()) != 0 {
		t.Errorf("response written: %v %s", rec.Header(), rec.Body.String())
	}
}

// A failed login leaves the carried session alone.
func TestHandler_InvalidCredentials_KeepsCarriedSession(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name  string
		setup func(*mocks)
	}{
		{"unknown email", unknown},
		{"wrong password", func(m *mocks) {
			succeed(m)
			m.hasher.verifyFn = func(context.Context, string, string) (bool, error) { return false, nil }
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, rec := testContext(t, `{}`)
			r.AddCookie(&http.Cookie{Name: domain.SessionCookieName, Value: token.New().Value})
			h := testHandler(t, func(_ *Handler, m *mocks) {
				tt.setup(m)
				m.store.deleteFn = func(context.Context, []byte) (*deleteSessionResult, error) {
					t.Fatal("unexpected call to deleteFn")
					return nil, nil //nolint:nilnil // Unreachable: t.Fatal stops the test.
				}
			})
			if err := h.Handle(rec, r); err != httpkit.ErrInvalidCredentials { //nolint:errorlint // The error must be the sentinel itself.
				t.Fatalf("returned error: got %v, want httpkit.ErrInvalidCredentials", err)
			}
		})
	}
}

// The expiry comes from the policy on the handler's clock: with an absolute
// timeout shorter than the idle one, a new session expires at the absolute
// limit.
func TestHandler_Success_ExpiryFromPolicy(t *testing.T) {
	t.Parallel()

	r, rec := testContext(t, `{}`)
	var got time.Time
	h := testHandler(t, func(h *Handler, m *mocks) {
		succeed(m)
		h.policy = newPolicy(t, time.Hour, time.Minute)
		m.store.createFn = func(_ context.Context, n createSessionParams) (createSessionResult, error) {
			got = n.ExpiresAt
			return createSessionResult{ID: sessionID, ExpiresAt: n.ExpiresAt}, nil
		}
	})
	if err := h.Handle(rec, r); err != nil {
		t.Fatal(err)
	}
	if want := start.Add(time.Minute); !got.Equal(want) {
		t.Errorf("expires at: got %v, want %v", got, want)
	}
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].MaxAge != 60 {
		t.Errorf("cookies: got %v, want one with Max-Age 60", c)
	}
}

// When storing the session fails, the store's error is returned and no
// cookie is set.
func TestHandler_CreateSessionError(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("boom")
	r, rec := testContext(t, `{}`)
	h := testHandler(t, func(_ *Handler, m *mocks) {
		succeed(m)
		m.store.createFn = func(context.Context, createSessionParams) (createSessionResult, error) {
			return createSessionResult{}, storeErr
		}
	})
	if err := h.Handle(rec, r); err != storeErr { //nolint:errorlint // The error must be returned as is.
		t.Fatalf("returned error: got %v, want %v", err, storeErr)
	}
	if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("Set-Cookie: got %q, want none", got)
	}
	if got := rec.Header().Get("Location"); got != "" {
		t.Errorf("Location: got %q, want none", got)
	}
}

// The response's expires_at and ends_at are in UTC, whatever the store's
// time zone, and ends_at is the absolute timeout after the stored creation.
func TestHandler_Success_TimesUTC(t *testing.T) {
	t.Parallel()

	r, rec := testContext(t, `{}`)
	h := testHandler(t, func(_ *Handler, m *mocks) {
		succeed(m)
		m.store.createFn = func(context.Context, createSessionParams) (createSessionResult, error) {
			east := time.FixedZone("UTC+2", 2*60*60)
			return createSessionResult{
				ID:        sessionID,
				ExpiresAt: time.Date(2026, 12, 5, 11, 0, 0, 123456000, east),
				CreatedAt: time.Date(2026, 11, 28, 11, 0, 0, 654321000, east),
			}, nil
		}
	})
	if err := h.Handle(rec, r); err != nil {
		t.Fatal(err)
	}
	var got struct {
		ExpiresAt string `json:"expires_at"`
		EndsAt    string `json:"ends_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if want := "2026-12-05T09:00:00.123456Z"; got.ExpiresAt != want {
		t.Errorf("expires_at: got %q, want %q", got.ExpiresAt, want)
	}
	if want := "2026-12-28T09:00:00.654321Z"; got.EndsAt != want {
		t.Errorf("ends_at: got %q, want %q, the absolute timeout after the creation", got.EndsAt, want)
	}
}

// The hasher's error, such as the request ending while it waits for a
// hashing slot, is returned as is without storing a session.
func TestHandler_VerifyError(t *testing.T) {
	t.Parallel()

	verifyErr := fmt.Errorf("wait for a hashing slot: %w", context.Canceled)
	r, rec := testContext(t, `{}`)
	h := testHandler(t, func(_ *Handler, m *mocks) {
		succeed(m)
		m.hasher.verifyFn = func(context.Context, string, string) (bool, error) { return false, verifyErr }
		m.store.createFn = func(context.Context, createSessionParams) (createSessionResult, error) {
			t.Fatal("unexpected call to createFn")
			return createSessionResult{}, nil
		}
	})
	if err := h.Handle(rec, r); err != verifyErr { //nolint:errorlint // The error must be returned as is.
		t.Fatalf("returned error: got %v, want %v", err, verifyErr)
	}
}

// NewHandler wires the limits and the real binding, canonicalization and
// validation: the per-IP limit takes the client's network, the account's
// limit and the lookup take the canonical email, so mixed case and
// surrounding spaces count against one account, and for an unknown email the
// hasher verifies the password as typed apart from NFC against its dummy
// hash.
func TestHandler_Wiring(t *testing.T) {
	t.Parallel()

	var found, verified string
	ipLimit := &fakeLimiter{allow: true}
	accountLimit := &fakeFailureLimiter{allow: true}
	h := NewHandler(
		&mockStore{findFn: func(_ context.Context, email string) (findUserResult, error) {
			found = email
			return findUserResult{}, kit.ErrNotFound
		}},
		&mockHasher{verifyDummyFn: func(_ context.Context, pw string) error {
			verified = pw
			return nil
		}},
		defaultPolicy(t),
		Limits{PerIP: ipLimit, PerAccount: accountLimit},
		noPublisher(t),
	)

	body, _ := json.Marshal(request{
		Email:    "  Rene\u0301@Example.COM ",
		Password: "  Cafe\u0301 au lait  ",
	})
	r, rec := testContext(t, string(body))
	r.RemoteAddr = "[2001:db8:1:2::7]:443"
	if err := h.Handle(rec, r); !errors.Is(err, httpkit.ErrInvalidCredentials) {
		t.Fatalf("returned error: got %v, want httpkit.ErrInvalidCredentials", err)
	}
	if want := httpkit.ClientNetwork(r); want != "2001:db8:1:2::/64" || len(ipLimit.keys) != 1 || ipLimit.keys[0] != want {
		t.Errorf("IP limit keys: got %q, want only the client's /64, %q", ipLimit.keys, want)
	}
	const email = "rené@example.com"
	if len(accountLimit.checked) != 1 || accountLimit.checked[0] != email || len(accountLimit.taken) != 1 || accountLimit.taken[0] != email {
		t.Errorf("account limit checked %q, took %q; want %q once each", accountLimit.checked, accountLimit.taken, email)
	}
	if found != email {
		t.Errorf("lookup: got %q, want %q", found, email)
	}
	if want := "  Café au lait  "; verified != want {
		t.Errorf("verified password: got %q, want %q", verified, want)
	}
}

func assertJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("response is not JSON: %v\n%s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad want literal: %v", err)
	}
	if gj, wj := mustMarshal(t, g), mustMarshal(t, w); gj != wj {
		t.Errorf("body:\n got %s\nwant %s", gj, wj)
	}
}

func mustMarshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestValidate(t *testing.T) {
	t.Parallel()

	type fieldErr struct{ field, code string }
	tests := []struct {
		name     string
		req      request
		wantErrs []fieldErr
	}{
		{name: "registration rules don't apply", req: request{Email: "not an email", Password: "short"}},
		{name: "empty", req: request{}, wantErrs: []fieldErr{{"email", validator.CodeRequired}, {"password", validator.CodeRequired}}},
		{
			name:     "both too long",
			req:      request{Email: strings.Repeat("a", 255), Password: strings.Repeat("a", 129)},
			wantErrs: []fieldErr{{"email", validator.CodeMaxLength}, {"password", validator.CodeMaxLength}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := erresp.Validation(validate(tt.req)).Errors
			if len(got) != len(tt.wantErrs) {
				t.Fatalf("errors: got %v, want %v", got, tt.wantErrs)
			}
			for i, want := range tt.wantErrs {
				if got[i].Field != want.field || got[i].Code != want.code {
					t.Errorf("errors[%d]: got %s/%s, want %s/%s", i, got[i].Field, got[i].Code, want.field, want.code)
				}
			}
		})
	}
}
