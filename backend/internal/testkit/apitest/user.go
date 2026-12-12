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

// User is an account registered through the API: its ID and the session
// cookie its registration set, which a test sends to act as that user.
type User struct {
	ID     string
	Cookie *http.Cookie
}

// NewUser registers an account with a unique email through POST /api/users
// on srv, which serves the API surface, and returns it logged in. It fails
// the test unless registration answers 201 with a session cookie.
func NewUser(t *testing.T, srv *httptest.Server) User {
	t.Helper()
	email := "user-" + strings.ToLower(rand.Text()) + "@example.com"
	resp := testkit.Do(t, srv, testkit.DoOpts{
		Method:      http.MethodPost,
		Path:        "/api/users",
		ContentType: "application/json",
		Body:        fmt.Sprintf(`{"email":%q,"password":"correct horse battery staple"}`, email),
	})
	testkit.AssertStatus(t, resp, http.StatusCreated)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Body, &created); err != nil {
		t.Fatalf("unmarshal registration: %v\n%s", err, resp.Body)
	}
	c := resp.Cookie(domain.SessionCookieName)
	if c == nil {
		t.Fatalf("registration set no %s cookie: %q", domain.SessionCookieName, resp.Header.Values("Set-Cookie"))
	}
	return User{ID: created.ID, Cookie: c}
}
