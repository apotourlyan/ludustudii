//go:build unit

package login

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/erresp"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

const (
	userID     = "019a0000-0000-7000-8000-000000000001"
	sessionID  = "019a0000-0000-7000-8000-000000000002"
	storedHash = "$argon2id$stored"
	dummyHash  = "$argon2id$dummy"
)

// The fixed clock of the test Handler. Under its policy (newPolicy with the
// default timeouts), a new session expires after the idle timeout, at
// expiresAt.
var (
	start     = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	expiresAt = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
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
	findFn   func(ctx context.Context, email string) (findUserResult, error)
	createFn func(ctx context.Context, n createSessionParams) (createSessionResult, error)
}

func (m *mockStore) FindUser(ctx context.Context, email string) (findUserResult, error) {
	return m.findFn(ctx, email)
}

func (m *mockStore) CreateSession(ctx context.Context, n createSessionParams) (createSessionResult, error) {
	return m.createFn(ctx, n)
}

type mockHasher struct {
	verifyFn func(ctx context.Context, password, encoded string) (bool, error)
}

func (m *mockHasher) Verify(ctx context.Context, password, encoded string) (bool, error) {
	return m.verifyFn(ctx, password, encoded)
}

type mocks struct {
	store  *mockStore
	hasher *mockHasher
}

func testContext(t *testing.T, body string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/sessions", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req, httptest.NewRecorder()
}

// testHandler returns a Handler on the fixed clock and policy whose binding
// and validation succeed without effects and whose store and hasher fail the
// test unless setup replaces them.
func testHandler(t *testing.T, setup func(*Handler, *mocks)) *Handler {
	t.Helper()
	m := &mocks{
		store: &mockStore{
			findFn: func(context.Context, string) (findUserResult, error) {
				t.Fatal("unexpected call to findFn")
				return findUserResult{}, nil
			},
			createFn: func(context.Context, createSessionParams) (createSessionResult, error) {
				t.Fatal("unexpected call to createFn")
				return createSessionResult{}, nil
			},
		},
		hasher: &mockHasher{verifyFn: func(context.Context, string, string) (bool, error) {
			t.Fatal("unexpected call to verifyFn")
			return false, nil
		}},
	}
	h := &Handler{
		store:     m.store,
		hasher:    m.hasher,
		dummyHash: dummyHash,
		policy:    defaultPolicy(t),
		now:       func() time.Time { return start },
		bind:      func(*http.Request, any) error { return nil },
		validate:  func(request) error { return nil },
	}
	if setup != nil {
		setup(h, m)
	}
	return h
}

// unknown makes the email unknown, with the password not matching the dummy
// hash.
func unknown(m *mocks) {
	m.store.findFn = func(context.Context, string) (findUserResult, error) { return findUserResult{}, kit.ErrNotFound }
	m.hasher.verifyFn = func(context.Context, string, string) (bool, error) { return false, nil }
}

// succeed makes every step succeed: the user exists, the password matches
// and the session is stored as given.
func succeed(m *mocks) {
	m.store.findFn = func(_ context.Context, email string) (findUserResult, error) {
		return findUserResult{ID: userID, Email: email, PasswordHash: storedHash}, nil
	}
	m.hasher.verifyFn = func(context.Context, string, string) (bool, error) { return true, nil }
	m.store.createFn = func(_ context.Context, n createSessionParams) (createSessionResult, error) {
		return createSessionResult{ID: sessionID, ExpiresAt: n.ExpiresAt}, nil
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

// An unknown email verifies the request's password against the dummy hash,
// with the request's context, so it takes as long as a wrong password, and
// fails with invalid_credentials whatever the result, without storing a
// session.
func TestHandler_UnknownEmail(t *testing.T) {
	t.Parallel()

	for _, match := range []bool{false, true} {
		t.Run(fmt.Sprintf("dummy hash matches %t", match), func(t *testing.T) {
			t.Parallel()

			r, rec := testContext(t, `{}`)
			var verified []string
			h := testHandler(t, func(h *Handler, m *mocks) {
				unknown(m)
				h.bind = func(_ *http.Request, i any) error {
					*i.(*request) = request{Email: "nobody@example.com", Password: "correct horse battery staple"}
					return nil
				}
				m.hasher.verifyFn = func(ctx context.Context, pw, encoded string) (bool, error) {
					if ctx != r.Context() {
						t.Error("verify: got a context other than the request's")
					}
					verified = append(verified, pw+" against "+encoded)
					return match, nil
				}
			})
			if err := h.Handle(rec, r); err != httpkit.ErrInvalidCredentials { //nolint:errorlint // The error must be the sentinel itself.
				t.Fatalf("returned error: got %v, want httpkit.ErrInvalidCredentials", err)
			}
			want := "correct horse battery staple against " + dummyHash
			if len(verified) != 1 || verified[0] != want {
				t.Errorf("verified %q, want one verification, %q", verified, want)
			}
		})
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
		m.hasher.verifyFn = func(context.Context, string, string) (bool, error) { return false, verifyErr }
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
	h := testHandler(t, func(h *Handler, m *mocks) {
		succeed(m)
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
		`{"id":"`+sessionID+`","expires_at":"2026-12-05T09:00:00Z","user":{"id":"`+userID+`","email":"user@example.com"}}`)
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

// The response's expires_at is in UTC, whatever the store's time zone.
func TestHandler_Success_ExpiresAtUTC(t *testing.T) {
	t.Parallel()

	r, rec := testContext(t, `{}`)
	h := testHandler(t, func(_ *Handler, m *mocks) {
		succeed(m)
		m.store.createFn = func(context.Context, createSessionParams) (createSessionResult, error) {
			east := time.FixedZone("UTC+2", 2*60*60)
			return createSessionResult{ID: sessionID, ExpiresAt: time.Date(2026, 12, 5, 11, 0, 0, 123456000, east)}, nil
		}
	})
	if err := h.Handle(rec, r); err != nil {
		t.Fatal(err)
	}
	var got struct {
		ExpiresAt string `json:"expires_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if want := "2026-12-05T09:00:00.123456Z"; got.ExpiresAt != want {
		t.Errorf("expires_at: got %q, want %q", got.ExpiresAt, want)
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

// NewHandler wires the real binding, canonicalization and validation, and
// the dummy hash: the lookup takes the canonical email, and for an unknown
// email the password, verified as typed apart from NFC, is checked against
// the dummy hash given.
func TestHandler_Wiring(t *testing.T) {
	t.Parallel()

	var found, verified string
	h := NewHandler(
		&mockStore{findFn: func(_ context.Context, email string) (findUserResult, error) {
			found = email
			return findUserResult{}, kit.ErrNotFound
		}},
		&mockHasher{verifyFn: func(_ context.Context, pw, encoded string) (bool, error) {
			verified = pw + " against " + encoded
			return false, nil
		}},
		dummyHash,
		defaultPolicy(t),
	)

	body, _ := json.Marshal(request{
		Email:    "  René@Example.COM ",
		Password: "  Café au lait  ",
	})
	r, rec := testContext(t, string(body))
	if err := h.Handle(rec, r); !errors.Is(err, httpkit.ErrInvalidCredentials) {
		t.Fatalf("returned error: got %v, want httpkit.ErrInvalidCredentials", err)
	}
	if want := "rené@example.com"; found != want {
		t.Errorf("lookup: got %q, want %q", found, want)
	}
	if want := "  Café au lait   against " + dummyHash; verified != want {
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
	b, err := json.Marshal(v)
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
