package apitest

import (
	"crypto/rand"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/apotourlyan/ludustudii/internal/testkit"
)

// Password is the password of every account NewUser registers.
const Password = "correct horse battery staple"

// User is an account registered through the API: its ID, its email, and
// the session cookie its registration or a login set, which a test sends to
// act as that user in that session.
type User struct {
	ID     string
	Email  string
	Cookie *http.Cookie
}

// NewUser registers an account with a unique email through POST /api/users
// on srv, which serves the API surface, sending cookies, such as another
// session's, which registration replaces, and returns it logged in. It
// fails the test unless registration answers 201 with a session cookie.
func NewUser(t *testing.T, srv *httptest.Server, cookies ...*http.Cookie) User {
	t.Helper()
	email := "user-" + strings.ToLower(rand.Text()) + "@example.com"
	resp := testkit.Do(t, srv, testkit.DoOpts{
		Method:      http.MethodPost,
		Path:        "/api/users",
		ContentType: "application/json",
		Body:        fmt.Sprintf(`{"email":%q,"password":%q}`, email, Password),
		Cookies:     cookies,
	})
	testkit.AssertStatus(t, resp, http.StatusCreated)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Body, &created); err != nil {
		t.Fatalf("unmarshal registration: %v\n%s", err, resp.Body)
	}
	return User{ID: created.ID, Email: email, Cookie: sessionCookie(t, resp)}
}

// LogIn logs u in again through POST /api/sessions on srv, sending cookies,
// such as another session's, which the login replaces, and returns u in
// the new session. It fails the test unless the login answers 201 with a
// session cookie.
func LogIn(t *testing.T, srv *httptest.Server, u User, cookies ...*http.Cookie) User {
	t.Helper()
	resp := testkit.Do(t, srv, testkit.DoOpts{
		Method:      http.MethodPost,
		Path:        "/api/sessions",
		ContentType: "application/json",
		Body:        fmt.Sprintf(`{"email":%q,"password":%q}`, u.Email, Password),
		Cookies:     cookies,
	})
	testkit.AssertStatus(t, resp, http.StatusCreated)
	u.Cookie = sessionCookie(t, resp)
	return u
}

// sessionCookie returns the session cookie resp sets, failing the test
// without one.
func sessionCookie(t *testing.T, resp testkit.Response) *http.Cookie {
	t.Helper()
	c := resp.Cookie(domain.SessionCookieName)
	if c == nil {
		t.Fatalf("no %s cookie set: %q", domain.SessionCookieName, resp.Header.Values("Set-Cookie"))
	}
	return c
}
