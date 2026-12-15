//go:build unit

package remove

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/kit"
	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/erresp"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
)

// ownerID is the user every request carries unless a test makes it
// anonymous, in the session sessionID.
const (
	ownerID   = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"
)

type mockStore struct {
	deleteFn func(ctx context.Context, p deleteParams) error
}

func (m *mockStore) Delete(ctx context.Context, p deleteParams) error {
	return m.deleteFn(ctx, p)
}

// published is an event the handler published, and the user it was for.
type published struct {
	userID string
	event  string
}

// recordingPublisher keeps what the handler publishes.
type recordingPublisher struct {
	events []published
}

func (p *recordingPublisher) Publish(userID string, event []byte) {
	p.events = append(p.events, published{userID, string(event)})
}

func testContext(t *testing.T, id string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	req := httptest.NewRequestWithContext(authn.WithSession(t.Context(), authn.Session{ID: sessionID, UserID: ownerID}), http.MethodDelete, "/api/library/cards/"+id, nil)
	rec := httptest.NewRecorder()
	req.SetPathValue("id", id)
	return req, rec
}

func testHandler(t *testing.T, store func(*mockStore), setup func(*Handler)) *Handler {
	t.Helper()

	m := &mockStore{
		deleteFn: func(ctx context.Context, p deleteParams) error {
			t.Fatal("unexpected call to deleteFn")
			return errors.New("")
		},
	}
	if store != nil {
		store(m)
	}

	h := &Handler{
		store:           m,
		events:          &recordingPublisher{},
		validateParamID: func(id string) error { return nil },
		encode:          domain.EncodeEvent,
	}
	if setup != nil {
		setup(h)
	}

	return h
}

func TestHandler_Handle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		setup       func(*Handler)
		store       func(*mockStore)
		wantCode    int
		wantErrCode string
	}{
		{
			name: "path validation error",
			setup: func(h *Handler) {
				h.validateParamID = func(id string) error {
					return errors.New("")
				}
			},
			wantCode:    http.StatusBadRequest,
			wantErrCode: erresp.CodeValidation,
		},
		{
			name: "not found error",
			store: func(m *mockStore) {
				m.deleteFn = func(_ context.Context, _ deleteParams) error {
					return kit.ErrNotFound
				}
			},
			wantCode:    http.StatusNotFound,
			wantErrCode: erresp.CodeNotFound,
		},
		{
			name: "delete error",
			store: func(m *mockStore) {
				m.deleteFn = func(_ context.Context, _ deleteParams) error {
					return errors.New("")
				}
			},
			wantCode:    http.StatusInternalServerError,
			wantErrCode: erresp.CodeUnexpected,
		},
		{
			name: "success",
			store: func(m *mockStore) {
				m.deleteFn = func(_ context.Context, _ deleteParams) error {
					return nil
				}
			},
			wantCode: http.StatusNoContent,
		},
	}

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Setup request and request/response recorder
			c, rec := testContext(t, id)

			// Setup handler with mock store
			h := testHandler(t, tt.store, tt.setup)

			err := h.Handle(rec, c)
			if tt.wantErrCode != "" {
				if err == nil {
					t.Fatal("expected returned error")
				}
				if rec.Body.Len() != 0 || rec.Flushed || len(rec.Header()) != 0 {
					t.Fatalf("error response was written: %s", rec.Body.String())
				}
				switch tt.wantCode {
				case http.StatusInternalServerError:
					if httpkit.StatusCode(err) != 0 {
						t.Fatalf("expected untyped store error, got %v", err)
					}
				case http.StatusNotFound:
					if !errors.Is(err, kit.ErrNotFound) {
						t.Fatalf("expected not found, got %v", err)
					}
				default:
					typed, ok := errors.AsType[*httpkit.StatusError](err)
					if !ok || typed.Code != tt.wantCode || typed.Response.Code != tt.wantErrCode {
						t.Fatalf("returned error: got %#v, want %d %s", err, tt.wantCode, tt.wantErrCode)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Check the status code first
			if rec.Code != tt.wantCode {
				t.Fatalf("status: got %d, want %d", rec.Code, tt.wantCode)
			}
		})
	}
}

// Without a user in the context the handler answers 401 unauthenticated and
// never calls the store, which the mock store fails the test on.
func TestHandler_Handle_Anonymous(t *testing.T) {
	t.Parallel()

	c, rec := testContext(t, "01a1730e-199d-7f9f-b59d-3bcd6f84066c")
	c = c.WithContext(t.Context()) // no user

	err := testHandler(t, nil, nil).Handle(rec, c)
	if err != httpkit.ErrUnauthenticated { //nolint:errorlint // The handler returns the error as is.
		t.Fatalf("err: got %v, want %v", err, httpkit.ErrUnauthenticated)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body: got %q, want none", rec.Body)
	}
}

func TestHandler_Wiring(t *testing.T) {
	t.Parallel()

	c, rec := testContext(t, "01A1730E-199D-7F9F-B59D-3BCD6F84066C")

	var gotParams deleteParams
	m := &mockStore{
		deleteFn: func(_ context.Context, p deleteParams) error {
			gotParams = p
			return nil
		},
	}
	h := NewHandler(m, &recordingPublisher{})

	if err := h.Handle(rec, c); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status: got %d, want %d", rec.Code, http.StatusNoContent)
	}

	wantParams := deleteParams{
		ID:      "01a1730e-199d-7f9f-b59d-3bcd6f84066c", // lowercased
		OwnerID: ownerID,
	}
	if gotParams != wantParams {
		t.Errorf("params: got %+v, want %+v", gotParams, wantParams)
	}

	if rec.Body.Len() != 0 {
		t.Errorf("body: got %q, want empty", rec.Body.String())
	}
}

// A deleted card's ID, as the path gives it in lower case, is published to
// its owner, encoded as its card.deleted event. Nothing is published when
// the store deleted no card of the owner's, or failed, and a card whose
// event can't be encoded is still deleted.
func TestHandler_Handle_Publishes(t *testing.T) {
	t.Parallel()

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	storeReturns := func(err error) func(*mockStore) {
		return func(m *mockStore) {
			m.deleteFn = func(context.Context, deleteParams) error { return err }
		}
	}

	t.Run("deleted", func(t *testing.T) {
		t.Parallel()
		var encoded domain.Event
		h := testHandler(t, storeReturns(nil), func(h *Handler) {
			h.encode = func(e domain.Event) ([]byte, error) {
				encoded = e
				return []byte("the event"), nil
			}
		})
		req, rec := testContext(t, "01A1730E-199D-7F9F-B59D-3BCD6F84066C")
		if err := h.Handle(rec, req); err != nil {
			t.Fatal(err)
		}
		if want := (domain.CardDeletedEventData{ID: id}); encoded != domain.Event(want) {
			t.Errorf("encoded: got %T %+v, want %T %+v", encoded, encoded, want, want)
		}
		got := h.events.(*recordingPublisher).events
		if want := []published{{ownerID, "the event"}}; !slices.Equal(got, want) {
			t.Errorf("published: got %+v, want %+v", got, want)
		}
	})

	for name, err := range map[string]error{"not found": kit.ErrNotFound, "store error": errors.New("")} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := testHandler(t, storeReturns(err), nil)
			req, rec := testContext(t, id)
			if err := h.Handle(rec, req); err == nil {
				t.Fatal("got no error")
			}
			if got := h.events.(*recordingPublisher).events; len(got) != 0 {
				t.Errorf("published %+v, want nothing", got)
			}
		})
	}

	t.Run("encoding error", func(t *testing.T) {
		t.Parallel()
		h := testHandler(t, storeReturns(nil), func(h *Handler) {
			h.encode = func(domain.Event) ([]byte, error) { return nil, errors.New("encode") }
		})
		req, rec := testContext(t, id)
		if err := h.Handle(rec, req); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusNoContent {
			t.Errorf("status: got %d, want 204", rec.Code)
		}
		if got := h.events.(*recordingPublisher).events; len(got) != 0 {
			t.Errorf("published %+v, want nothing", got)
		}
	})
}
