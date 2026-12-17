//go:build unit

package register

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/erresp"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/token"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

const (
	userID = "019a0000-0000-7000-8000-000000000001"

	// The session a request carries, which may be another user's.
	carriedID     = "019a0000-0000-7000-8000-000000000003"
	carriedUserID = "019a0000-0000-7000-8000-000000000004"
)

// start is the fixed clock of the test Handler.
var start = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

// testPolicy returns the policy of the test Handler: 7 days idle and 30 days
// in all.
func testPolicy(t *testing.T) domain.SessionPolicy {
	t.Helper()
	p, err := domain.NewSessionPolicy(7*24*time.Hour, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

type mockStore struct {
	createFn func(ctx context.Context, p createParams) (createResult, error)
}

func (m *mockStore) Create(ctx context.Context, p createParams) (createResult, error) {
	return m.createFn(ctx, p)
}

// listenerFunc is a session listener that calls itself.
type listenerFunc func(ctx context.Context, userID, sessionID string)

func (f listenerFunc) OnSessionDeleted(ctx context.Context, userID, sessionID string) {
	f(ctx, userID, sessionID)
}

// assertUncancelable fails the test if the request's end, or anything
// else, can cancel ctx: the report comes after the change is committed,
// and a client that leaves mustn't cut it short.
func assertUncancelable(t *testing.T, ctx context.Context) {
	t.Helper()
	if ctx.Done() != nil {
		t.Error("reported with a context the request's end cancels")
	}
}

type mockHasher struct {
	hashFn func(ctx context.Context, password string) (string, error)
}

func (m *mockHasher) Hash(ctx context.Context, password string) (string, error) {
	return m.hashFn(ctx, password)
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

type mocks struct {
	store   *mockStore
	hasher  *mockHasher
	ipLimit *fakeLimiter
}

func testContext(t *testing.T, body string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/users", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req, httptest.NewRecorder()
}

// testHandler returns a Handler on the fixed clock and policy whose binding
// and validation succeed without effects, whose IP limit allows every
// request, and whose store and hasher fail the test unless setup replaces
// them.
func testHandler(t *testing.T, setup func(*Handler, *mocks)) *Handler {
	t.Helper()
	m := &mocks{
		store: &mockStore{createFn: func(context.Context, createParams) (createResult, error) {
			t.Fatal("unexpected call to createFn")
			return createResult{}, nil
		}},
		hasher: &mockHasher{hashFn: func(context.Context, string) (string, error) {
			t.Fatal("unexpected call to hashFn")
			return "", nil
		}},
		ipLimit: &fakeLimiter{allow: true},
	}
	h := &Handler{
		store:    m.store,
		hasher:   m.hasher,
		policy:   testPolicy(t),
		ipLimit:  m.ipLimit,
		listener: listenerFunc(func(context.Context, string, string) { t.Fatal("unexpected report of a deleted session") }),
		now:      func() time.Time { return start },
		bind:     func(*http.Request, any) error { return nil },
		validate: func(request) error { return nil },
	}
	if setup != nil {
		setup(h, m)
	}
	return h
}

func succeed(m *mocks) {
	m.hasher.hashFn = func(context.Context, string) (string, error) { return "$argon2id$hash", nil }
	m.store.createFn = func(_ context.Context, p createParams) (createResult, error) {
		return createResult{ID: userID, Email: p.Email}, nil
	}
}

func TestHandler_Handle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		setup       func(*Handler, *mocks)
		wantCode    int
		wantErrCode string
		wantField   string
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
			name: "email taken",
			setup: func(_ *Handler, m *mocks) {
				succeed(m)
				m.store.createFn = func(context.Context, createParams) (createResult, error) {
					return createResult{}, fmt.Errorf("create user: %w", domain.ErrEmailTaken)
				}
			},
			wantCode:    http.StatusBadRequest,
			wantErrCode: erresp.CodeValidation,
			wantField:   "email/taken",
		},
		{
			name: "create error",
			setup: func(_ *Handler, m *mocks) {
				succeed(m)
				m.store.createFn = func(context.Context, createParams) (createResult, error) { return createResult{}, errors.New("") }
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
			// A failed registration sets no cookie, as it writes nothing.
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
			if tt.wantField != "" {
				errs := se.Response.Errors
				if len(errs) != 1 || errs[0].Field+"/"+errs[0].Code != tt.wantField {
					t.Errorf("field errors: got %v, want %s", errs, tt.wantField)
				}
			}
		})
	}
}

// Over the per-IP limit, a registration is refused with 429 and the wait in
// Retry-After before its body is read: the hasher and store aren't called,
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

// Under the per-IP limit, the user is stored with a session last used now,
// the time the limit was asked at, expiring by the policy and holding the
// hash of the token that the session cookie carries.
func TestHandler_Success(t *testing.T) {
	t.Parallel()

	r, rec := testContext(t, `{}`)
	var stored []createParams
	var limit *fakeLimiter
	// The clock moves on at every reading, so a second one would show.
	clock := start
	h := testHandler(t, func(h *Handler, m *mocks) {
		h.now = func() time.Time {
			now := clock
			clock = clock.Add(time.Second)
			return now
		}
		limit = m.ipLimit
		succeed(m)
		create := m.store.createFn
		m.store.createFn = func(ctx context.Context, p createParams) (createResult, error) {
			stored = append(stored, p)
			return create(ctx, p)
		}
	})
	if err := h.Handle(rec, r); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusCreated {
		t.Fatalf("status: got %d, want 201", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/api/users/current" {
		t.Errorf("Location: got %q, want /api/users/current", got)
	}

	if len(stored) != 1 {
		t.Fatalf("creates: got %d, want 1", len(stored))
	}
	if len(limit.times) != 1 || !limit.times[0].Equal(start) {
		t.Fatalf("limit asked at %v, want once at %v", limit.times, start)
	}
	if read := clock.Sub(start); read != time.Second {
		t.Errorf("clock read %d times, want once", read/time.Second)
	}
	p := stored[0]
	policy := testPolicy(t)
	if len(p.TokenHash) != 32 || !p.LastSeenAt.Equal(start) || !p.ExpiresAt.Equal(policy.ExpiresAt(start, start)) {
		t.Errorf("session: got %d-byte hash, last seen %v, expiring %v; want 32 bytes, %v, %v",
			len(p.TokenHash), p.LastSeenAt, p.ExpiresAt, start, policy.ExpiresAt(start, start))
	}

	// The cookie is the domain's session cookie, and the store gets the hash
	// of its token, never the token.
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != domain.SessionCookieName {
		t.Fatalf("cookies: got %v, want one %s", cookies, domain.SessionCookieName)
	}
	if got, want := rec.Header().Get("Set-Cookie"), domain.SessionCookie(cookies[0].Value, policy).String(); got != want {
		t.Errorf("Set-Cookie: got %q, want %q", got, want)
	}
	tok, ok := token.Parse(cookies[0].Value)
	if !ok {
		t.Fatalf("cookie value %q: not a token", cookies[0].Value)
	}
	if !bytes.Equal(tok.Hash, p.TokenHash) {
		t.Errorf("stored hash %x, want the cookie token's %x", p.TokenHash, tok.Hash)
	}
	var got response
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != userID {
		t.Errorf("response: got %+v", got)
	}
}

// The hasher gets the request's context, and its error, such as the request
// ending while it waits for a hashing slot, is returned as is without storing
// anything.
func TestHandler_HashError(t *testing.T) {
	t.Parallel()

	hashErr := fmt.Errorf("wait for a hashing slot: %w", context.Canceled)
	r, rec := testContext(t, `{}`)
	h := testHandler(t, func(_ *Handler, m *mocks) {
		m.hasher.hashFn = func(ctx context.Context, _ string) (string, error) {
			if ctx != r.Context() {
				t.Error("hash: got a context other than the request's")
			}
			return "", hashErr
		}
	})
	if err := h.Handle(rec, r); err != hashErr { //nolint:errorlint // The error must be returned as is.
		t.Fatalf("returned error: got %v, want %v", err, hashErr)
	}
	if rec.Body.Len() != 0 || rec.Header().Get("Location") != "" {
		t.Errorf("response written: %v %s", rec.Header(), rec.Body.String())
	}
}

// A carried session cookie whose value is a token has the store delete that
// token's session: Create gets its hash, the session it deleted is
// reported, and the new cookie carries a new token.
func TestHandler_CarriedSession(t *testing.T) {
	t.Parallel()

	carried := token.New()
	r, rec := testContext(t, `{}`)
	r.AddCookie(&http.Cookie{Name: domain.SessionCookieName, Value: carried.Value})
	var got []byte
	var reported []string
	h := testHandler(t, func(h *Handler, m *mocks) {
		succeed(m)
		create := m.store.createFn
		m.store.createFn = func(ctx context.Context, p createParams) (createResult, error) {
			got = p.CarriedTokenHash
			data, err := create(ctx, p)
			data.Deleted = &deleteSessionResult{SessionID: carriedID, UserID: carriedUserID}
			return data, err
		}
		h.listener = listenerFunc(func(ctx context.Context, userID, sessionID string) {
			assertUncancelable(t, ctx)
			reported = append(reported, userID+"/"+sessionID)
		})
	})
	if err := h.Handle(rec, r); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, carried.Hash) {
		t.Errorf("carried hash: got %x, want the carried token's %x", got, carried.Hash)
	}
	if want := []string{carriedUserID + "/" + carriedID}; !slices.Equal(reported, want) {
		t.Errorf("reported: got %q, want %q", reported, want)
	}
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].Value == carried.Value {
		t.Errorf("cookies: got %v, want one with a new token", c)
	}
}

// Without a session cookie, or with one whose value isn't a token, there is
// nothing to delete: Create gets no carried hash.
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
				create := m.store.createFn
				m.store.createFn = func(ctx context.Context, p createParams) (createResult, error) {
					if p.CarriedTokenHash != nil {
						t.Errorf("carried hash: got %x, want nil", p.CarriedTokenHash)
					}
					return create(ctx, p)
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

// NewHandler wires the IP limit, the real binding, canonicalization and
// validation, and the policy: the limit takes the client's network, the
// email is stored canonical, the password hashed as typed apart from NFC,
// and the cookie lasts the policy's absolute timeout.
func TestHandler_Wiring(t *testing.T) {
	t.Parallel()

	var hashed string
	var stored createParams
	ipLimit := &fakeLimiter{allow: true}
	h := NewHandler(
		&mockStore{createFn: func(_ context.Context, p createParams) (createResult, error) {
			stored = p
			return createResult{ID: userID, Email: p.Email}, nil
		}},
		&mockHasher{hashFn: func(_ context.Context, pw string) (string, error) {
			hashed = pw
			return "$argon2id$hash", nil
		}},
		testPolicy(t),
		ipLimit,
		listenerFunc(func(context.Context, string, string) { t.Fatal("unexpected report of a deleted session") }),
	)

	body, _ := json.Marshal(request{
		Email:    "  Rene\u0301@Example.COM ",
		Password: "  Cafe\u0301 au lait, no sugar  ",
	})
	r, rec := testContext(t, string(body))
	r.RemoteAddr = "[2001:db8:1:2::7]:443"
	if err := h.Handle(rec, r); err != nil {
		t.Fatal(err)
	}

	if want := httpkit.ClientNetwork(r); want != "2001:db8:1:2::/64" || len(ipLimit.keys) != 1 || ipLimit.keys[0] != want {
		t.Errorf("IP limit keys: got %q, want only the client's /64, %q", ipLimit.keys, want)
	}
	if want := "  Café au lait, no sugar  "; hashed != want {
		t.Errorf("hashed password: got %q, want %q", hashed, want)
	}
	if stored.Email != "rené@example.com" || stored.PasswordHash != "$argon2id$hash" {
		t.Errorf("stored: got %+q, want email rené@example.com and hash $argon2id$hash", stored)
	}
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].MaxAge != 30*24*60*60 {
		t.Errorf("cookies: got %v, want one with Max-Age %d", c, 30*24*60*60)
	}
	assertResponse(t, rec.Body.Bytes(), response{ID: userID, Email: "rené@example.com"})
}

func assertResponse(t *testing.T, body []byte, want response) {
	t.Helper()
	var got response
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("response: got %+v, want %+v", got, want)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	type fieldErr struct{ field, code string }
	tests := []struct {
		name     string
		req      request
		wantErrs []fieldErr
	}{
		{name: "valid", req: request{Email: "a@b", Password: "correct horse battery"}},
		{name: "empty", req: request{}, wantErrs: []fieldErr{{"email", validator.CodeRequired}, {"password", validator.CodeRequired}}},
		{
			name:     "both invalid",
			req:      request{Email: "nope", Password: "short"},
			wantErrs: []fieldErr{{"email", validator.CodeInvalidFormat}, {"password", validator.CodeMinLength}},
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
