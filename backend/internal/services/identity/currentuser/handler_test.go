//go:build unit

package currentuser

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
)

const (
	userID    = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"
)

type mockStore struct {
	getUserFn func(ctx context.Context, id string) (getUserResult, error)
}

func (m *mockStore) GetUser(ctx context.Context, id string) (getUserResult, error) {
	return m.getUserFn(ctx, id)
}

// testContext returns a GET /api/users/current request whose context carries
// a session of userID, anonymous when it is empty, and a recorder for the
// response.
func testContext(t *testing.T, userID string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	ctx := t.Context()
	if userID != "" {
		ctx = authn.WithSession(ctx, authn.Session{ID: sessionID, UserID: userID})
	}
	return httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/users/current", nil), httptest.NewRecorder()
}

// testHandler returns a Handler whose store fails the test unless setup
// replaces it.
func testHandler(t *testing.T, setup func(*mockStore)) *Handler {
	t.Helper()
	m := &mockStore{getUserFn: func(context.Context, string) (getUserResult, error) {
		t.Fatal("unexpected call to getUserFn")
		return getUserResult{}, nil
	}}
	if setup != nil {
		setup(m)
	}
	return NewHandler(m)
}

func TestHandler_Handle(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("connection refused")
	tests := []struct {
		name    string
		userID  string
		setup   func(*mockStore)
		wantErr error
	}{
		{
			name:    "anonymous",
			wantErr: httpkit.ErrUnauthenticated,
		},
		{
			name:   "user not found",
			userID: userID,
			setup: func(m *mockStore) {
				m.getUserFn = func(context.Context, string) (getUserResult, error) { return getUserResult{}, kit.ErrNotFound }
			},
			wantErr: httpkit.ErrUnauthenticated,
		},
		{
			name:   "store error",
			userID: userID,
			setup: func(m *mockStore) {
				m.getUserFn = func(context.Context, string) (getUserResult, error) { return getUserResult{}, storeErr }
			},
			wantErr: storeErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req, rec := testContext(t, tt.userID)
			err := testHandler(t, tt.setup).Handle(rec, req)
			if err != tt.wantErr { //nolint:errorlint // The handler returns the error as is.
				t.Fatalf("err: got %v, want %v", err, tt.wantErr)
			}
			if rec.Body.Len() != 0 {
				t.Errorf("body: got %q, want none", rec.Body)
			}
		})
	}
}

func TestHandler_Handle_User(t *testing.T) {
	t.Parallel()

	req, rec := testContext(t, userID)
	h := testHandler(t, func(m *mockStore) {
		m.getUserFn = func(context.Context, string) (getUserResult, error) {
			return getUserResult{ID: userID, Email: "user@example.com"}, nil
		}
	})
	if err := h.Handle(rec, req); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("status: got %d, want %d", rec.Code, http.StatusOK)
	}
	var got response
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	if want := (response{ID: userID, Email: "user@example.com"}); got != want {
		t.Errorf("body: got %+v, want %+v", got, want)
	}
}

// The store gets the request's context and the ID of the request's user.
func TestHandler_Handle_StoreArguments(t *testing.T) {
	t.Parallel()

	req, rec := testContext(t, userID)
	called := false
	h := testHandler(t, func(m *mockStore) {
		m.getUserFn = func(ctx context.Context, id string) (getUserResult, error) {
			called = true
			if ctx != req.Context() {
				t.Error("get user: got a context other than the request's")
			}
			if id != userID {
				t.Errorf("get user: got ID %q, want %q", id, userID)
			}
			return getUserResult{ID: id, Email: "user@example.com"}, nil
		}
	})
	if err := h.Handle(rec, req); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("the store wasn't called")
	}
}
