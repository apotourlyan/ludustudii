//go:build integration

package identity_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/app/api"
	"github.com/apotourlyan/ludustudii/internal/app/router"
	"github.com/apotourlyan/ludustudii/internal/testkit"
)

func TestMain(m *testing.M) {
	os.Exit(testkit.Run(m))
}

// newServer serves the API surface alone on a new database, with the test
// identity configuration.
func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	onError := router.ErrorHandler(log)
	surface, err := api.New(testkit.NewDB(t), testkit.IdentityConfig(), onError)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(router.New(log, onError, surface))
	t.Cleanup(srv.Close)
	return srv
}

func credentials(email, password string) string {
	b, _ := json.Marshal(map[string]string{"email": email, "password": password})
	return string(b)
}

func register(t *testing.T, srv *httptest.Server, body string) testkit.Response {
	t.Helper()
	return testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodPost, Path: "/api/users", ContentType: "application/json", Body: body})
}

func assertCode(t *testing.T, resp testkit.Response, status int, body string) {
	t.Helper()
	testkit.AssertStatus(t, resp, status)
	testkit.AssertJSON(t, resp.Body, body)
}

func TestRegister(t *testing.T) {
	t.Parallel()
	srv := newServer(t)

	resp := register(t, srv, credentials("  Armen@Example.COM ", "correct horse battery staple"))
	testkit.AssertStatus(t, resp, http.StatusCreated)
	if got := resp.Header.Get("Location"); got != "/api/users/me" {
		t.Errorf("Location: got %q, want /api/users/me", got)
	}
	if got := resp.Header.Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("Set-Cookie: got %q, want none", got)
	}
	var user struct{ ID, Email string }
	if err := json.Unmarshal(resp.Body, &user); err != nil {
		t.Fatal(err)
	}
	if user.Email != "Armen@Example.COM" {
		t.Errorf("email: got %q, want it trimmed", user.Email)
	}
}

func TestRegister_FieldErrors(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	const pw = "correct horse battery staple"

	for _, tt := range []struct {
		name, body, want string
	}{
		{"empty body", ``, `[{"field":"email","code":"required"},{"field":"password","code":"required"}]`},
		{"email required", credentials("   ", pw), `[{"field":"email","code":"required"}]`},
		{"password required", credentials("a@b", ""), `[{"field":"password","code":"required"}]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resp := register(t, srv, tt.body)
			assertCode(t, resp, http.StatusBadRequest, `{"code":"validation_error","errors":`+tt.want+`}`)
		})
	}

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

// An email is taken whatever white space surrounds it, since it is stored
// trimmed.
func TestRegister_Taken(t *testing.T) {
	t.Parallel()
	srv := newServer(t)

	testkit.AssertStatus(t, register(t, srv, credentials("armen@example.com", "correct horse battery staple")), http.StatusCreated)
	for _, email := range []string{" armen@example.com "} {
		resp := register(t, srv, credentials(email, "another long password"))
		assertCode(t, resp, http.StatusBadRequest, `{"code":"validation_error","errors":[{"field":"email","code":"taken"}]}`)
	}
}
