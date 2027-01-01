//go:build unit

package changes

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/erresp"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
)

// ownerID is the user every request carries unless a test makes it
// anonymous, in the session sessionID.
const (
	ownerID   = "019a0000-0000-7000-8000-000000000001"
	sessionID = "019a0000-0000-7000-8000-000000000002"
)

type mockStore struct {
	listChangesFn func(ctx context.Context, p listChangesParams) (listChangesResult, error)
}

func (m *mockStore) ListChanges(ctx context.Context, p listChangesParams) (listChangesResult, error) {
	return m.listChangesFn(ctx, p)
}

// unusedStore returns a store that fails the test when it's called.
func unusedStore(t *testing.T) *mockStore {
	t.Helper()
	return &mockStore{listChangesFn: func(context.Context, listChangesParams) (listChangesResult, error) {
		t.Error("unexpected call to listChangesFn")
		return listChangesResult{}, errors.New("")
	}}
}

func testContext(t *testing.T, target string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	ctx := authn.WithSession(t.Context(), authn.Session{ID: sessionID, UserID: ownerID})
	return httptest.NewRequestWithContext(ctx, http.MethodGet, target, nil), httptest.NewRecorder()
}

// The handler asks the store for the user's changes after since, up to the
// limit, and answers them, with the latest change's number in the header.
// The timestamps are in UTC, and an answer without changes has empty arrays.
func TestHandler_Handle(t *testing.T) {
	t.Parallel()

	plusOne := time.FixedZone("UTC+1", 60*60)
	for _, tt := range []struct {
		name string
		data listChangesResult
		want string
	}{
		{
			name: "changes",
			data: listChangesResult{
				Changed: []changedCard{{
					ID:           "01a1730e-199d-7f9f-b59d-3bcd6f84066c",
					Title:        "Title",
					Description:  "Description",
					CreatedAt:    time.Date(2026, 11, 18, 10, 0, 0, 123456000, plusOne),
					UpdatedAt:    time.Date(2026, 11, 18, 10, 30, 0, 0, plusOne),
					ChangeNumber: 7,
				}},
				Deleted: []deletedCard{
					{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066d", ChangeNumber: 6},
					{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066e", ChangeNumber: 9},
				},
				LatestChange: 9,
			},
			want: `{"reload":false,"changed":[{"id":"01a1730e-199d-7f9f-b59d-3bcd6f84066c",` +
				`"title":"Title","description":"Description","created_at":"2026-11-18T09:00:00.123456Z",` +
				`"updated_at":"2026-11-18T09:30:00Z","change_number":7}],` +
				`"deleted":[{"id":"01a1730e-199d-7f9f-b59d-3bcd6f84066d","change_number":6},` +
				`{"id":"01a1730e-199d-7f9f-b59d-3bcd6f84066e","change_number":9}]}`,
		},
		{
			name: "no change",
			data: listChangesResult{LatestChange: 9},
			want: `{"reload":false,"changed":[],"deleted":[]}`,
		},
		{
			name: "reload",
			data: listChangesResult{Reload: true, LatestChange: 9},
			want: `{"reload":true,"changed":[],"deleted":[]}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var gotParams listChangesParams
			h := NewHandler(&mockStore{listChangesFn: func(_ context.Context, p listChangesParams) (listChangesResult, error) {
				gotParams = p
				return tt.data, nil
			}})
			r, rec := testContext(t, "/api/library/cards/changes?since=5")

			if err := h.Handle(rec, r); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if rec.Code != http.StatusOK {
				t.Fatalf("status: got %d, want %d", rec.Code, http.StatusOK)
			}
			if want := (listChangesParams{OwnerID: ownerID, Since: 5, Limit: domain.ChangesLimit}); gotParams != want {
				t.Errorf("params: got %+v, want %+v", gotParams, want)
			}
			if got := rec.Header().Get("X-Latest-Change"); got != "9" {
				t.Errorf("X-Latest-Change: got %q, want %q", got, "9")
			}
			var body response
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			got, err := json.Marshal(body)
			if err != nil {
				t.Fatalf("marshal response: %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("body:\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}

// A since that's missing or not a change's number gets 400, and the store
// isn't asked.
func TestHandler_Handle_InvalidSince(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, query, wantCode string
	}{
		{"missing", "", validator.CodeRequired},
		{"empty", "?since=", validator.CodeRequired},
		{"not an integer", "?since=abc", validator.CodeInvalidInteger},
		{"not canonical", "?since=05", validator.CodeInvalidInteger},
		{"overflow", "?since=99999999999999999999", validator.CodeInvalidInteger},
		{"negative", "?since=-1", validator.CodeOutOfRange},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r, rec := testContext(t, "/api/library/cards/changes"+tt.query)
			err := NewHandler(unusedStore(t)).Handle(rec, r)

			typed, ok := errors.AsType[*httpkit.StatusError](err)
			if !ok || typed.Code != http.StatusBadRequest || typed.Response.Code != erresp.CodeValidation {
				t.Fatalf("err: got %#v, want 400 %s", err, erresp.CodeValidation)
			}
			if got := typed.Response.Errors; len(got) != 1 || got[0].Field != "since" || got[0].Code != tt.wantCode {
				t.Errorf("field errors: got %+v, want since/%s", got, tt.wantCode)
			}
			if len(rec.Header()) != 0 || rec.Body.Len() != 0 {
				t.Errorf("response written: %v %q", rec.Header(), rec.Body)
			}
		})
	}
}

// A store error is returned as is, for the pipeline's error handler, and
// nothing is written, the header included.
func TestHandler_Handle_StoreError(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("connection refused")
	h := NewHandler(&mockStore{listChangesFn: func(context.Context, listChangesParams) (listChangesResult, error) {
		return listChangesResult{LatestChange: 9}, storeErr
	}})
	r, rec := testContext(t, "/api/library/cards/changes?since=5")

	if err := h.Handle(rec, r); !errors.Is(err, storeErr) {
		t.Errorf("err: got %v, want %v", err, storeErr)
	}
	if len(rec.Header()) != 0 || rec.Body.Len() != 0 {
		t.Errorf("response written: %v %q", rec.Header(), rec.Body)
	}
}

// Without a user in the context the handler answers 401 unauthenticated and
// never calls the store.
func TestHandler_Handle_Anonymous(t *testing.T) {
	t.Parallel()

	r, rec := testContext(t, "/api/library/cards/changes?since=5")
	r = r.WithContext(t.Context()) // no user

	err := NewHandler(unusedStore(t)).Handle(rec, r)
	if err != httpkit.ErrUnauthenticated { //nolint:errorlint // The handler returns the error as is.
		t.Fatalf("err: got %v, want %v", err, httpkit.ErrUnauthenticated)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body: got %q, want none", rec.Body)
	}
}
