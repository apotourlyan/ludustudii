//go:build integration

package identity_test

import (
	"crypto/rand"
	"database/sql"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/pipeline"
	"github.com/apotourlyan/ludustudii/internal/infra/env"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/password"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/kit/token"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/apitest"
	"github.com/apotourlyan/ludustudii/internal/testkit/identitytest"
)

const cookieName = "__Host-session"

// newServer serves the API surface alone on a new database, with the test
// identity service, and returns the database too.
func newServer(t *testing.T) (*httptest.Server, *sql.DB) {
	t.Helper()
	return newServerWith(t, identitytest.Config())
}

// newServerWith is newServer with the identity service built from cfg, such
// as the test configuration with a low limit.
func newServerWith(t *testing.T, cfg identity.Config) (*httptest.Server, *sql.DB) {
	t.Helper()
	db := testkit.NewDB(t)
	log := slog.New(slog.DiscardHandler)
	d := dispatch.New(log)
	id, err := identity.New(db, d, cfg)
	if err != nil {
		t.Fatal(err)
	}
	onError := pipeline.ErrorHandler(log)
	srv := httptest.NewServer(pipeline.New(log, onError, apitest.NewWith(t, db, onError, apitest.Services{
		Dispatcher: d, Identity: id,
	})))
	t.Cleanup(srv.Close)
	return srv, db
}

func credentials(email, password string) string {
	b, _ := json.Marshal(map[string]string{"email": email, "password": password})
	return string(b)
}

func register(t *testing.T, srv *httptest.Server, body string, cookies ...*http.Cookie) testkit.Response {
	t.Helper()
	return testkit.Do(t, srv, testkit.DoOpts{
		Method: http.MethodPost, Path: "/api/users", ContentType: "application/json", Body: body, Cookies: cookies,
	})
}

func login(t *testing.T, srv *httptest.Server, body string, cookies ...*http.Cookie) testkit.Response {
	t.Helper()
	return testkit.Do(t, srv, testkit.DoOpts{
		Method: http.MethodPost, Path: "/api/sessions", ContentType: "application/json", Body: body, Cookies: cookies,
	})
}

func assertCode(t *testing.T, resp testkit.Response, status int, body string) {
	t.Helper()
	testkit.AssertStatus(t, resp, status)
	testkit.AssertJSON(t, resp.Body, body)
}

// A registration creates the account and starts no session: it stores none,
// and sends no cookie and no Location. The user logs in to it (ADR 0068).
func TestRegister(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)

	resp := register(t, srv, credentials("  User@Example.COM ", "correct horse battery staple"))
	testkit.AssertStatus(t, resp, http.StatusCreated)
	assertNoCookie(t, resp)
	if got := resp.Header.Values("Location"); len(got) != 0 {
		t.Errorf("Location: got %q, want none", got)
	}
	var user struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal(resp.Body, &user); err != nil {
		t.Fatal(err)
	}
	if user.Email != "user@example.com" {
		t.Errorf("email: got %q, want it canonical", user.Email)
	}
	if n := countSessions(t, db); n != 0 {
		t.Errorf("sessions: got %d, want none", n)
	}

	c := assertSessionCookie(t, login(t, srv, credentials("user@example.com", "correct horse battery staple")))
	if userID, _ := storedSession(t, db, c); userID != user.ID {
		t.Errorf("the login's user: got %s, want %s", userID, user.ID)
	}
}

// assertNoCookie fails the test if resp sets a cookie.
func assertNoCookie(t *testing.T, resp testkit.Response) {
	t.Helper()
	if got := resp.Header.Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("Set-Cookie: got %q, want none", got)
	}
}

func TestRegister_FieldErrors(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	const pw = "correct horse battery staple"

	for _, tt := range []struct {
		name, body, want string
	}{
		{"empty body", ``, `[{"field":"email","code":"required"},{"field":"password","code":"required"}]`},
		{"email required", credentials("   ", pw), `[{"field":"email","code":"required"}]`},
		{"email without @", credentials("user.example.com", pw), `[{"field":"email","code":"invalid_format"}]`},
		{"email with two @", credentials("a@b@c", pw), `[{"field":"email","code":"invalid_format"}]`},
		{"email too long", credentials(strings.Repeat("a", 253)+"@b", pw), `[{"field":"email","code":"max_length"}]`},
		{"password required", credentials("a@b", ""), `[{"field":"password","code":"required"}]`},
		{"password too short", credentials("a@b", strings.Repeat("a", 14)), `[{"field":"password","code":"min_length"}]`},
		{"password too long", credentials("a@b", strings.Repeat("a", 129)), `[{"field":"password","code":"max_length"}]`},
		{"password with a tab", credentials("a@b", "correct\thorse battery"), `[{"field":"password","code":"invalid_characters"}]`},
		// A raw 0xFF byte, which JSON decoding turns into U+FFFD.
		{"password with invalid UTF-8", "{\"email\":\"a@b\",\"password\":\"correct horse \xff battery\"}", `[{"field":"password","code":"invalid_characters"}]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resp := register(t, srv, tt.body)
			assertCode(t, resp, http.StatusBadRequest, `{"code":"validation_error","errors":`+tt.want+`}`)
			assertNoCookie(t, resp)
		})
	}

	t.Run("password at its limits, spaces kept", func(t *testing.T) {
		t.Parallel()
		for i, pw := range []string{strings.Repeat(" ", 15), strings.Repeat("\U0001F600", 128)} {
			resp := register(t, srv, credentials("limits-"+strconv.Itoa(i)+"@example.com", pw))
			testkit.AssertStatus(t, resp, http.StatusCreated)
		}
	})

	t.Run("unknown field", func(t *testing.T) {
		t.Parallel()
		resp := register(t, srv, `{"email":"a@b","password":"correct horse battery staple","admin":true}`)
		assertCode(t, resp, http.StatusBadRequest, `{"code":"bind_error"}`)
	})

	t.Run("not JSON", func(t *testing.T) {
		t.Parallel()
		resp := testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodPost, Path: "/api/users", ContentType: "text/plain", Body: "x"})
		assertCode(t, resp, http.StatusUnsupportedMediaType, `{"code":"unsupported_media_type"}`)
	})
}

// An email is taken whatever its case or Unicode form, since it is stored
// canonical. A taken email sets no cookie.
func TestRegister_Taken(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)

	testkit.AssertStatus(t, register(t, srv, credentials("rené@example.com", "correct horse battery staple")), http.StatusCreated)
	for _, email := range []string{"rené@example.com", " RENÉ@Example.com", "Rene\u0301@EXAMPLE.COM"} {
		resp := register(t, srv, credentials(email, "another long password"))
		assertCode(t, resp, http.StatusBadRequest, `{"code":"validation_error","errors":[{"field":"email","code":"taken"}]}`)
		assertNoCookie(t, resp)
	}
}

// account is a user registered through the API, with the session cookie its
// login set.
type account struct {
	ID, Email, Password string
	Session             *http.Cookie
}

// newAccount registers a user with a unique email, logs it in and returns
// it.
func newAccount(t *testing.T, srv *httptest.Server) account {
	t.Helper()
	email := "user-" + strings.ToLower(rand.Text()) + "@example.com"
	const pw = "correct horse battery staple"
	resp := register(t, srv, credentials(email, pw))
	testkit.AssertStatus(t, resp, http.StatusCreated)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Body, &created); err != nil {
		t.Fatal(err)
	}
	session := assertSessionCookie(t, login(t, srv, credentials(email, pw)))
	return account{ID: created.ID, Email: email, Password: pw, Session: session}
}

// assertSessionCookie checks the attributes of the session cookie resp set
// and returns it.
func assertSessionCookie(t *testing.T, resp testkit.Response) *http.Cookie {
	t.Helper()
	c := resp.Cookie(cookieName)
	if c == nil {
		t.Fatalf("no %s cookie in %q", cookieName, resp.Header.Values("Set-Cookie"))
	}
	if len(c.Value) != 43 || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode ||
		c.Path != "/" || c.Domain != "" || c.MaxAge != 30*24*60*60 {
		t.Errorf("session cookie: %q", resp.Header.Get("Set-Cookie"))
	}
	return c
}

// cookieTokenHash returns the hash of the token in c, which the sessions
// table keeps in its place, failing the test if c's value isn't a
// well-formed token.
func cookieTokenHash(t *testing.T, c *http.Cookie) []byte {
	t.Helper()
	tok, ok := token.Parse(c.Value)
	if !ok {
		t.Fatalf("session cookie %q: not a token", c.Value)
	}
	return tok.Hash
}

// storedSession returns the user and expiry of the session stored for the
// token in c, failing the test if there is none.
func storedSession(t *testing.T, db *sql.DB, c *http.Cookie) (userID string, expiresAt time.Time) {
	t.Helper()
	if err := db.QueryRowContext(t.Context(),
		`SELECT user_id, expires_at FROM sessions WHERE token_hash = $1`, cookieTokenHash(t, c),
	).Scan(&userID, &expiresAt); err != nil {
		t.Fatalf("session for cookie %q: %v", c.Value, err)
	}
	return userID, expiresAt
}

// hasSession reports whether a session is stored for the token in c.
func hasSession(t *testing.T, db *sql.DB, c *http.Cookie) bool {
	t.Helper()
	var ok bool
	if err := db.QueryRowContext(t.Context(),
		`SELECT EXISTS (SELECT 1 FROM sessions WHERE token_hash = $1)`, cookieTokenHash(t, c),
	).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

func countSessions(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM sessions`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A registration that carries a valid session is refused with 403
// already_logged_in, before validation, so an invalid or malformed body gets
// it too. It creates no account and leaves the session as it was.
func TestRegister_LoggedIn(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := newAccount(t, srv)
	const pw = "correct horse battery staple"

	for _, tt := range []struct{ name, body string }{
		{"new email", credentials("new@example.com", pw)},
		{"taken email", credentials(u.Email, pw)},
		{"invalid body", credentials("nope", "short")},
		{"malformed body", `{"email":`},
	} {
		resp := register(t, srv, tt.body, u.Session)
		assertCode(t, resp, http.StatusForbidden, `{"code":"already_logged_in"}`)
		assertNoCookie(t, resp)
	}

	var users int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM users`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if users != 1 {
		t.Errorf("users: got %d, want only the one logged in", users)
	}
	if n := countSessions(t, db); n != 1 {
		t.Errorf("sessions: got %d, want only the carried one", n)
	}
	testkit.AssertStatus(t, currentUser(t, srv, u.Session), http.StatusOK)
}

// A cookie that carries no valid session, whether its session expired, was
// logged out or never existed, or its value isn't a token, doesn't stop a
// registration.
func TestRegister_WithoutValidSession(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	expired, loggedOut := newAccount(t, srv), newAccount(t, srv)
	if _, err := db.ExecContext(t.Context(), `UPDATE sessions
		SET last_seen_at = now() - interval '2 hours', expires_at = now() - interval '1 hour', updated_at = now()
		WHERE token_hash = $1`, cookieTokenHash(t, expired.Session)); err != nil {
		t.Fatal(err)
	}
	assertLoggedOut(t, logout(t, srv, loggedOut.Session))

	for name, value := range map[string]string{
		"expired":    expired.Session.Value,
		"logged-out": loggedOut.Session.Value,
		"unknown":    token.New().Value,
		"malformed":  "not-a-token",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			resp := register(t, srv, credentials(name+"@example.com", "correct horse battery staple"),
				&http.Cookie{Name: expired.Session.Name, Value: value})
			testkit.AssertStatus(t, resp, http.StatusCreated)
			assertNoCookie(t, resp)
		})
	}
}

func TestLogin(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := newAccount(t, srv)

	before := time.Now()
	resp := login(t, srv, credentials(" "+strings.ToUpper(u.Email)+" ", u.Password))
	testkit.AssertStatus(t, resp, http.StatusCreated)
	if got := resp.Header.Get("Location"); got != "/api/sessions/current" {
		t.Errorf("Location: got %q, want /api/sessions/current", got)
	}
	var s struct {
		ID        string    `json:"id"`
		ExpiresAt time.Time `json:"expires_at"`
		EndsAt    time.Time `json:"ends_at"`
		User      struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.Unmarshal(resp.Body, &s); err != nil {
		t.Fatal(err)
	}
	if s.User.ID != u.ID || s.User.Email != u.Email {
		t.Errorf("user: got %+v, want %s %s", s.User, u.ID, u.Email)
	}
	if want := before.Add(7 * 24 * time.Hour); s.ExpiresAt.Before(want.Add(-time.Minute)) || s.ExpiresAt.After(want.Add(time.Minute)) {
		t.Errorf("expires_at: got %v, want about %v", s.ExpiresAt, want)
	}
	if want := before.Add(30 * 24 * time.Hour); s.EndsAt.Before(want.Add(-time.Minute)) || s.EndsAt.After(want.Add(time.Minute)) {
		t.Errorf("ends_at: got %v, want about %v", s.EndsAt, want)
	}

	// The cookie's token is stored only as its hash, for the user, with the
	// expiry the body reports, and appears nowhere in the body.
	c := assertSessionCookie(t, resp)
	userID, expiresAt := storedSession(t, db, c)
	if userID != u.ID || !expiresAt.Equal(s.ExpiresAt) {
		t.Errorf("stored session: user %s, expires %v; want %s, %v", userID, expiresAt, u.ID, s.ExpiresAt)
	}
	if strings.Contains(string(resp.Body), c.Value) {
		t.Errorf("body %s contains the token", resp.Body)
	}
}

// Every login creates a new session with a new token, and deletes the
// session its request carried, so a token planted before it is worthless
// after it. A failed login leaves the carried session alone.
func TestLogin_ReplacesCarriedSession(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := newAccount(t, srv)

	first := u.Session
	resp := login(t, srv, credentials(u.Email, u.Password), first)
	testkit.AssertStatus(t, resp, http.StatusCreated)
	second := assertSessionCookie(t, resp)
	if second.Value == first.Value {
		t.Fatal("login reused the carried token")
	}
	if hasSession(t, db, first) {
		t.Error("the carried session survived the login")
	}
	if userID, _ := storedSession(t, db, second); userID != u.ID {
		t.Errorf("new session's user: got %s, want %s", userID, u.ID)
	}

	testkit.AssertStatus(t, login(t, srv, credentials(u.Email, "the wrong password"), second), http.StatusUnauthorized)
	if !hasSession(t, db, second) {
		t.Error("a failed login deleted the carried session")
	}
}

// A login deletes the session its request carried even when it belongs to
// another user, and leaves that user's other sessions alone.
func TestLogin_ReplacesAnotherUsersSession(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	owner, other := newAccount(t, srv), newAccount(t, srv)

	carried := owner.Session
	kept := assertSessionCookie(t, login(t, srv, credentials(owner.Email, owner.Password)))
	fresh := assertSessionCookie(t, login(t, srv, credentials(other.Email, other.Password), carried))
	if hasSession(t, db, carried) {
		t.Errorf("the carried session of %s survived a login as %s", owner.Email, other.Email)
	}
	if !hasSession(t, db, kept) {
		t.Errorf("another session of %s was deleted", owner.Email)
	}
	if userID, _ := storedSession(t, db, fresh); userID != other.ID {
		t.Errorf("new session's user: got %s, want %s", userID, other.ID)
	}
}

// A user whose stored hash has parameters other than the service's logs in,
// and the login stores a new hash under the current parameters, which the
// next login verifies.
func TestLogin_RehashesOutdatedHash(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := newAccount(t, srv)

	older := identitytest.Argon2
	older.Iterations, older.KeyLength = 2, 16
	outdated := hashWith(t, older, u.Password)
	if _, err := db.ExecContext(t.Context(), `UPDATE users SET password_hash = $1 WHERE id = $2`, outdated, u.ID); err != nil {
		t.Fatal(err)
	}

	testkit.AssertStatus(t, login(t, srv, credentials(u.Email, u.Password)), http.StatusCreated)

	current, err := password.NewHasher(identitytest.Argon2, 1)
	if err != nil {
		t.Fatal(err)
	}
	stored := storedHash(t, db, u.ID)
	if stored == outdated || current.NeedsRehash(stored) {
		t.Errorf("stored hash %q after login: want a new one under %+v", stored, identitytest.Argon2)
	}
	testkit.AssertStatus(t, login(t, srv, credentials(u.Email, u.Password)), http.StatusCreated)
	if again := storedHash(t, db, u.ID); again != stored {
		t.Errorf("stored hash after a login with a current hash: got %q, want it unchanged at %q", again, stored)
	}
}

// hashWith returns the hash of pw under p.
func hashWith(t *testing.T, p password.Params, pw string) string {
	t.Helper()
	h, err := password.NewHasher(p, 1)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := h.Hash(t.Context(), pw)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func storedHash(t *testing.T, db *sql.DB, userID string) string {
	t.Helper()
	var encoded string
	if err := db.QueryRowContext(t.Context(), `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&encoded); err != nil {
		t.Fatal(err)
	}
	return encoded
}

// A failed login doesn't say why, sets no cookie and stores no session.
func TestLogin_InvalidCredentials(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := newAccount(t, srv)

	for _, tt := range []struct{ name, email, password string }{
		{"unknown email", "nobody@example.com", u.Password},
		{"wrong password", u.Email, "the wrong password"},
		// Login checks only presence and maximum length, so what registration
		// rejects is a failed login, not a validation error.
		{"password too short for registration", u.Email, "short"},
		{"not an email", "not an email", u.Password},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resp := login(t, srv, credentials(tt.email, tt.password))
			assertCode(t, resp, http.StatusUnauthorized, `{"code":"invalid_credentials"}`)
			if got := resp.Header.Values("Set-Cookie"); len(got) != 0 {
				t.Errorf("Set-Cookie: got %q, want none", got)
			}
			if got := resp.Header.Get("WWW-Authenticate"); got != "" {
				t.Errorf("WWW-Authenticate: got %q, want none", got)
			}
			// Every login on this database fails, so the only session is
			// newAccount's.
			if n := countSessions(t, db); n != 1 {
				t.Errorf("sessions: got %d, want 1", n)
			}
		})
	}
}

// assertTooManyRequests checks that resp is a 429 too_many_requests whose
// Retry-After is 1 to maxRetry seconds.
func assertTooManyRequests(t *testing.T, resp testkit.Response, maxRetry int) {
	t.Helper()
	assertCode(t, resp, http.StatusTooManyRequests, `{"code":"too_many_requests"}`)
	retry, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil || retry < 1 || retry > maxRetry {
		t.Errorf("Retry-After: got %q, want 1 to %d seconds", resp.Header.Get("Retry-After"), maxRetry)
	}
	assertNoCookie(t, resp)
}

// Every login attempt from one address counts against the per-IP limit,
// whether it succeeded or failed; past it, logins answer 429, even with the
// right password or a malformed body, while registration isn't limited.
func TestLogin_IPLimit(t *testing.T) {
	t.Parallel()
	cfg := identitytest.Config()
	cfg.LoginIPLimit = ratelimit.Limit{Count: 2, Per: time.Hour} // a token every 30m
	srv, _ := newServerWith(t, cfg)
	u := newAccount(t, srv) // whose login is the first attempt

	testkit.AssertStatus(t, login(t, srv, credentials(u.Email, "the wrong password")), http.StatusUnauthorized)

	for _, tt := range []struct{ name, body string }{
		{"right password", credentials(u.Email, u.Password)},
		{"wrong password", credentials(u.Email, "the wrong password")},
		{"another account", credentials("nobody@example.com", u.Password)},
		{"malformed body", `{"email":`},
	} {
		// A refused attempt takes nothing, so the order doesn't matter.
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertTooManyRequests(t, login(t, srv, tt.body), 30*60)
		})
	}

	t.Run("registration", func(t *testing.T) {
		t.Parallel()
		testkit.AssertStatus(t, register(t, srv, credentials("new@example.com", u.Password)), http.StatusCreated)
	})
}

// newRegisterLimitedServer is newServer with registrations limited to 2 an
// hour per client IP, a token every 30m.
func newRegisterLimitedServer(t *testing.T) *httptest.Server {
	t.Helper()
	cfg := identitytest.Config()
	cfg.RegisterIPLimit = ratelimit.Limit{Count: 2, Per: time.Hour}
	srv, _ := newServerWith(t, cfg)
	return srv
}

// Every registration from one address counts against the per-IP limit,
// whether it succeeded or failed; past it, registrations answer 429, even
// with a new email or a malformed body, while logins from the address
// aren't limited by it.
func TestRegister_IPLimit(t *testing.T) {
	t.Parallel()
	srv := newRegisterLimitedServer(t)
	u := newAccount(t, srv)
	testkit.AssertStatus(t, register(t, srv, credentials("nope", "short")), http.StatusBadRequest)

	for _, tt := range []struct{ name, body string }{
		{"new email", credentials("new@example.com", "correct horse battery staple")},
		{"malformed body", `{"email":`},
	} {
		// A refused attempt takes nothing, so the order doesn't matter.
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertTooManyRequests(t, register(t, srv, tt.body), 30*60)
		})
	}

	t.Run("login", func(t *testing.T) {
		t.Parallel()
		testkit.AssertStatus(t, login(t, srv, credentials(u.Email, u.Password)), http.StatusCreated)
	})
}

// A registration with a taken email counts against the per-IP limit, so
// probing which emails have accounts runs into it.
func TestRegister_IPLimitCountsTaken(t *testing.T) {
	t.Parallel()
	srv := newRegisterLimitedServer(t)
	u := newAccount(t, srv)

	resp := register(t, srv, credentials(u.Email, "another long password"))
	assertCode(t, resp, http.StatusBadRequest, `{"code":"validation_error","errors":[{"field":"email","code":"taken"}]}`)
	assertTooManyRequests(t, register(t, srv, credentials(u.Email, "another long password")), 30*60)
}

// A registration refused because it carries a session counts against the
// per-IP limit, and past the limit the answer is 429, with a session or
// without one.
func TestRegister_IPLimitCountsLoggedIn(t *testing.T) {
	t.Parallel()
	srv := newRegisterLimitedServer(t)
	u := newAccount(t, srv)
	body := credentials("new@example.com", "correct horse battery staple")

	assertCode(t, register(t, srv, body, u.Session), http.StatusForbidden, `{"code":"already_logged_in"}`)
	assertTooManyRequests(t, register(t, srv, body, u.Session), 30*60)
	assertTooManyRequests(t, register(t, srv, body), 30*60)
}

// Only failed logins count against an account's limit, by its canonical
// email; past it, even the right password answers 429, because the limit is
// checked before the password, while other accounts are unaffected.
func TestLogin_AccountLimit(t *testing.T) {
	t.Parallel()
	cfg := identitytest.Config()
	cfg.LoginAccountLimit = ratelimit.Limit{Count: 2, Per: 15 * time.Minute} // a token every 7m30s
	srv, _ := newServerWith(t, cfg)
	u := newAccount(t, srv)
	other := newAccount(t, srv)

	// Successful logins never reach the limit.
	for range 3 {
		testkit.AssertStatus(t, login(t, srv, credentials(u.Email, u.Password)), http.StatusCreated)
	}
	// Failures count against the canonical email, however it is written.
	testkit.AssertStatus(t, login(t, srv, credentials(u.Email, "the wrong password")), http.StatusUnauthorized)
	testkit.AssertStatus(t, login(t, srv, credentials(" "+strings.ToUpper(u.Email)+" ", "the wrong password")), http.StatusUnauthorized)
	assertTooManyRequests(t, login(t, srv, credentials(u.Email, u.Password)), 450)

	testkit.AssertStatus(t, login(t, srv, credentials(other.Email, other.Password)), http.StatusCreated)

	// An unknown email counts as an account of its own.
	for range 2 {
		testkit.AssertStatus(t, login(t, srv, credentials("nobody@example.com", u.Password)), http.StatusUnauthorized)
	}
	assertTooManyRequests(t, login(t, srv, credentials("nobody@example.com", u.Password)), 450)
}

func TestLogin_FieldErrors(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	const pw = "correct horse battery staple"

	for _, tt := range []struct{ name, body, want string }{
		{"empty body", ``, `{"code":"validation_error","errors":[{"field":"email","code":"required"},{"field":"password","code":"required"}]}`},
		{"email required", credentials("   ", pw), `{"code":"validation_error","errors":[{"field":"email","code":"required"}]}`},
		{"email too long", credentials(strings.Repeat("a", 253)+"@b", pw), `{"code":"validation_error","errors":[{"field":"email","code":"max_length"}]}`},
		{"password required", credentials("user@example.com", ""), `{"code":"validation_error","errors":[{"field":"password","code":"required"}]}`},
		{"password too long", credentials("user@example.com", strings.Repeat("a", 129)), `{"code":"validation_error","errors":[{"field":"password","code":"max_length"}]}`},
		{"unknown field", `{"email":"user@example.com","password":"` + pw + `","remember":true}`, `{"code":"bind_error"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assertCode(t, login(t, srv, tt.body), http.StatusBadRequest, tt.want)
		})
	}
}

func currentUser(t *testing.T, srv *httptest.Server, cookies ...*http.Cookie) testkit.Response {
	t.Helper()
	return testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodGet, Path: "/api/users/current", Cookies: cookies})
}

// assertUnauthenticated checks that resp is a 401 unauthenticated without
// WWW-Authenticate, since cookie sessions have no registered scheme.
func assertUnauthenticated(t *testing.T, resp testkit.Response) {
	t.Helper()
	assertCode(t, resp, http.StatusUnauthorized, `{"code":"unauthenticated"}`)
	if got := resp.Header.Get("WWW-Authenticate"); got != "" {
		t.Errorf("WWW-Authenticate: got %q, want none", got)
	}
}

// The session a login starts reads the registered user, with the email as
// registration stored it.
func TestCurrentUser(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)

	resp := register(t, srv, credentials("  User@Example.COM ", "correct horse battery staple"))
	testkit.AssertStatus(t, resp, http.StatusCreated)
	var registered struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal(resp.Body, &registered); err != nil {
		t.Fatal(err)
	}

	resp = login(t, srv, credentials("user@example.com", "correct horse battery staple"))
	resp = currentUser(t, srv, assertSessionCookie(t, resp))
	testkit.AssertStatus(t, resp, http.StatusOK)
	var user struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal(resp.Body, &user); err != nil {
		t.Fatal(err)
	}
	if user != registered || user.Email != "user@example.com" {
		t.Errorf("user: got %+v, want %+v with the canonical email", user, registered)
	}
}

func TestCurrentUser_WithoutValidSession(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)

	for name, cookies := range map[string][]*http.Cookie{
		"no cookie":        nil,
		"unknown cookie":   {{Name: cookieName, Value: token.New().Value}},
		"malformed cookie": {{Name: cookieName, Value: "not-a-token"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assertUnauthenticated(t, currentUser(t, srv, cookies...))
		})
	}
}

func TestCurrentUser_ExpiredSession(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := newAccount(t, srv)

	if _, err := db.ExecContext(t.Context(), `
		UPDATE sessions
		SET last_seen_at = now() - interval '2 hours', expires_at = now() - interval '1 hour'
		WHERE token_hash = $1`, cookieTokenHash(t, u.Session),
	); err != nil {
		t.Fatal(err)
	}

	assertUnauthenticated(t, currentUser(t, srv, u.Session))
}

// A login replaces the session its request carried: the old cookie no
// longer reads the user, and the new one does.
func TestCurrentUser_AfterLogin(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u := newAccount(t, srv)

	resp := login(t, srv, credentials(u.Email, u.Password), u.Session)
	testkit.AssertStatus(t, resp, http.StatusCreated)
	fresh := assertSessionCookie(t, resp)

	assertUnauthenticated(t, currentUser(t, srv, u.Session))
	testkit.AssertStatus(t, currentUser(t, srv, fresh), http.StatusOK)
}

func TestCurrentUser_Head(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u := newAccount(t, srv)

	for _, tt := range []struct {
		name    string
		cookies []*http.Cookie
		status  int
	}{
		{"with a session", []*http.Cookie{u.Session}, http.StatusOK},
		{"without a session", nil, http.StatusUnauthorized},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resp := testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodHead, Path: "/api/users/current", Cookies: tt.cookies})
			testkit.AssertStatus(t, resp, tt.status)
			if len(resp.Body) != 0 {
				t.Errorf("body: got %q, want none", resp.Body)
			}
			if got := resp.Header.Get("WWW-Authenticate"); got != "" {
				t.Errorf("WWW-Authenticate: got %q, want none", got)
			}
		})
	}
}

// A session's use, recorded at most once a minute, moves its last use
// forward and its idle expiry with it.
func TestCurrentUser_ExtendsSessionWhileUsed(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := newAccount(t, srv)

	// Last used two minutes ago, so this use is recorded. The expiry stays,
	// still after the last use.
	var id string
	var lastSeenAt time.Time
	if err := db.QueryRowContext(t.Context(), `
		UPDATE sessions
		SET last_seen_at = last_seen_at - interval '2 minutes', created_at = created_at - interval '2 minutes'
		WHERE token_hash = $1
		RETURNING id, last_seen_at`, cookieTokenHash(t, u.Session),
	).Scan(&id, &lastSeenAt); err != nil {
		t.Fatal(err)
	}

	testkit.AssertStatus(t, currentUser(t, srv, u.Session), http.StatusOK)

	var touchedAt, expiresAt time.Time
	if err := db.QueryRowContext(t.Context(),
		`SELECT last_seen_at, expires_at FROM sessions WHERE id = $1`, id,
	).Scan(&touchedAt, &expiresAt); err != nil {
		t.Fatal(err)
	}
	if !touchedAt.After(lastSeenAt.Add(time.Minute)) {
		t.Errorf("last_seen_at: got %v, want it moved forward from %v", touchedAt, lastSeenAt)
	}
	if want := touchedAt.Add(env.DefaultAuthSessionIdleTimeout); !expiresAt.Equal(want) {
		t.Errorf("expires_at: got %v, want %v, the idle timeout after the use", expiresAt, want)
	}
}

func currentSession(t *testing.T, srv *httptest.Server, cookies ...*http.Cookie) testkit.Response {
	t.Helper()
	return testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodGet, Path: "/api/sessions/current", Cookies: cookies})
}

// session is a Session as the API answers it.
type session struct {
	ID        string    `json:"id"`
	ExpiresAt time.Time `json:"expires_at"`
	EndsAt    time.Time `json:"ends_at"`
	User      struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
}

func decodeSession(t *testing.T, resp testkit.Response) session {
	t.Helper()
	var s session
	if err := json.Unmarshal(resp.Body, &s); err != nil {
		t.Fatalf("decode %s: %v", resp.Body, err)
	}
	return s
}

// The session a login starts reads back as the login answered it: the same
// session, end and user, with an expiry that reading it can only extend.
func TestCurrentSession_AfterLogin(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u := newAccount(t, srv)

	resp := login(t, srv, credentials(u.Email, u.Password))
	testkit.AssertStatus(t, resp, http.StatusCreated)
	loggedIn := decodeSession(t, resp)

	resp = currentSession(t, srv, assertSessionCookie(t, resp))
	testkit.AssertStatus(t, resp, http.StatusOK)
	got := decodeSession(t, resp)
	if got.ID != loggedIn.ID || !got.EndsAt.Equal(loggedIn.EndsAt) {
		t.Errorf("session: got %s ending %v, want %s ending %v", got.ID, got.EndsAt, loggedIn.ID, loggedIn.EndsAt)
	}
	if got.ExpiresAt.Before(loggedIn.ExpiresAt) {
		t.Errorf("expires_at: got %v, want no earlier than the login's %v", got.ExpiresAt, loggedIn.ExpiresAt)
	}
	if got.User != loggedIn.User || got.User.ID != u.ID {
		t.Errorf("user: got %+v, want %+v", got.User, loggedIn.User)
	}
}

func TestCurrentSession_Head(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u := newAccount(t, srv)

	resp := testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodHead, Path: "/api/sessions/current", Cookies: []*http.Cookie{u.Session}})
	testkit.AssertStatus(t, resp, http.StatusOK)
	if len(resp.Body) != 0 {
		t.Errorf("body: got %q, want none", resp.Body)
	}
}

// After a logout, the cookie no longer reads the session.
func TestCurrentSession_AfterLogout(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u := newAccount(t, srv)

	assertLoggedOut(t, logout(t, srv, u.Session))
	assertUnauthenticated(t, currentSession(t, srv, u.Session))
}

func logout(t *testing.T, srv *httptest.Server, cookies ...*http.Cookie) testkit.Response {
	t.Helper()
	return testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodDelete, Path: "/api/sessions/current", Cookies: cookies})
}

// assertLoggedOut checks that resp is a 204 whose only Set-Cookie expires
// the session cookie, with the attributes the cookie was set with.
func assertLoggedOut(t *testing.T, resp testkit.Response) {
	t.Helper()
	testkit.AssertStatus(t, resp, http.StatusNoContent)
	if len(resp.Body) != 0 {
		t.Errorf("body: got %q, want none", resp.Body)
	}
	got := resp.Header.Values("Set-Cookie")
	const want = "__Host-session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax"
	if len(got) != 1 || got[0] != want {
		t.Errorf("Set-Cookie: got %q, want only %q", got, want)
	}
}

// Logging out deletes the session, which then no longer reads the user, and
// expires the cookie.
func TestLogout(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := newAccount(t, srv)

	assertLoggedOut(t, logout(t, srv, u.Session))
	if hasSession(t, db, u.Session) {
		t.Error("the session survived the logout")
	}
	assertUnauthenticated(t, currentUser(t, srv, u.Session))
}

func TestLogout_WithoutCookie(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)

	assertLoggedOut(t, logout(t, srv))
}

// Logging out again with the same cookie, whose session is gone, succeeds.
func TestLogout_Twice(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u := newAccount(t, srv)

	assertLoggedOut(t, logout(t, srv, u.Session))
	assertLoggedOut(t, logout(t, srv, u.Session))
}

// A session that already expired, which authentication treats as none, is
// still deleted.
func TestLogout_ExpiredSession(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := newAccount(t, srv)

	if _, err := db.ExecContext(t.Context(), `
		UPDATE sessions
		SET last_seen_at = now() - interval '2 hours', expires_at = now() - interval '1 hour'
		WHERE token_hash = $1`, cookieTokenHash(t, u.Session),
	); err != nil {
		t.Fatal(err)
	}

	assertLoggedOut(t, logout(t, srv, u.Session))
	if hasSession(t, db, u.Session) {
		t.Error("the expired session survived the logout")
	}
}

// Logging out ends only the session the request carries: the user's other
// sessions still read the user.
func TestLogout_KeepsOtherSessions(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := newAccount(t, srv)
	other := assertSessionCookie(t, login(t, srv, credentials(u.Email, u.Password)))

	assertLoggedOut(t, logout(t, srv, u.Session))
	if !hasSession(t, db, other) {
		t.Error("another session of the user was deleted")
	}
	testkit.AssertStatus(t, currentUser(t, srv, other), http.StatusOK)
}
