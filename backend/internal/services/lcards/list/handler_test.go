//go:build unit

package list

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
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
	listFn func(ctx context.Context, p listParams) (listResult, error)
}

func (m *mockStore) List(ctx context.Context, p listParams) (listResult, error) {
	return m.listFn(ctx, p)
}

func testContext(t *testing.T, target string) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	req := httptest.NewRequestWithContext(authn.WithSession(t.Context(), authn.Session{ID: sessionID, UserID: ownerID}), http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	return req, rec
}

func testHandler(t *testing.T, store func(*mockStore), setup func(*Handler)) *Handler {
	t.Helper()

	m := &mockStore{
		listFn: func(ctx context.Context, p listParams) (listResult, error) {
			t.Fatal("unexpected call to listFn")
			return listResult{}, errors.New("")
		},
	}
	if store != nil {
		store(m)
	}

	h := &Handler{
		store:    m,
		parse:    func(*http.Request) (request, error) { return request{}, nil },
		validate: func(request) error { return nil },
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
		setup       func(h *Handler)
		store       func(*mockStore)
		wantCode    int
		wantResp    *response
		wantErrCode string
	}{
		{
			name: "parse error",
			setup: func(h *Handler) {
				h.parse = func(*http.Request) (request, error) {
					return request{}, httpkit.Validation(validator.NewFieldError("limit", validator.CodeInvalidInteger, errors.New("invalid integer")))
				}
				h.validate = func(request) error {
					t.Fatal("unexpected validation after parse failure")
					return nil
				}
			},
			wantCode:    http.StatusBadRequest,
			wantErrCode: erresp.CodeValidation,
		},
		{
			name: "validation error",
			setup: func(h *Handler) {
				h.validate = func(req request) error {
					return errors.New("")
				}
			},
			wantCode:    http.StatusBadRequest,
			wantErrCode: erresp.CodeValidation,
		},
		{
			name: "list error",
			store: func(m *mockStore) {
				m.listFn = func(_ context.Context, _ listParams) (listResult, error) {
					return listResult{}, errors.New("")
				}
			},
			wantCode:    http.StatusInternalServerError,
			wantErrCode: erresp.CodeUnexpected,
		},
		{
			name: "success without next cursor",
			store: func(m *mockStore) {
				m.listFn = func(_ context.Context, _ listParams) (listResult, error) {
					return listResult{Cards: []listCard{
						{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", Title: "Title", Description: "Description"},
					}}, nil
				}
			},
			wantCode: http.StatusOK,
			wantResp: &response{
				Items: []item{
					{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", Title: "Title", Description: "Description"},
				},
			},
		},
		{
			name: "success with next cursor",
			store: func(m *mockStore) {
				m.listFn = func(_ context.Context, _ listParams) (listResult, error) {
					return listResult{
						Cards: []listCard{
							{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", Title: "Title", Description: "Description"},
						},
						NextCursor: "01a1730e-199d-7f9f-b59d-3bcd6f84066c",
					}, nil
				}
			},
			wantCode: http.StatusOK,
			wantResp: &response{
				Items: []item{
					{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", Title: "Title", Description: "Description"},
				},
				NextCursor: new("01a1730e-199d-7f9f-b59d-3bcd6f84066c"),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Setup request and request/response recorder
			c, rec := testContext(t, "/api/library/cards")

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

			// Check the response body if expected response is provided
			if tt.wantResp != nil {
				var got response
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatalf("unmarshal response: %v", err)
				}
				if !reflect.DeepEqual(got, *tt.wantResp) {
					t.Errorf("resp: got %+v, want %+v", got, *tt.wantResp)
				}
			}
		})
	}
}

// Without a user in the context the handler answers 401 unauthenticated and
// never calls the store, which the mock store fails the test on.
func TestHandler_Handle_Anonymous(t *testing.T) {
	t.Parallel()

	c, rec := testContext(t, "/api/library/cards")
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

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"

	tests := []struct {
		name       string
		target     string
		wantParams listParams
	}{
		{
			name:       "query params",
			target:     "/api/library/cards?limit=5&cursor=" + id,
			wantParams: listParams{OwnerID: ownerID, Limit: 5, Cursor: id},
		},
		{
			name:       "uppercase cursor",
			target:     "/api/library/cards?cursor=" + strings.ToUpper(id),
			wantParams: listParams{OwnerID: ownerID, Limit: domain.ListDefaultLimit, Cursor: id},
		},
		{
			name:       "no query",
			target:     "/api/library/cards",
			wantParams: listParams{OwnerID: ownerID, Limit: domain.ListDefaultLimit, Cursor: ""},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, rec := testContext(t, tt.target)

			var gotParams listParams
			m := &mockStore{
				listFn: func(_ context.Context, p listParams) (listResult, error) {
					gotParams = p
					return listResult{LatestChange: 9}, nil
				},
			}
			h := NewHandler(m)

			if err := h.Handle(rec, c); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("status: got %d, want %d", rec.Code, http.StatusOK)
			}
			if gotParams != tt.wantParams {
				t.Errorf("params: got %+v, want %+v", gotParams, tt.wantParams)
			}
			if got := rec.Header().Get("X-Change-Number"); got != "9" {
				t.Errorf("X-Change-Number: got %q, want %q", got, "9")
			}
		})
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	const cursor = "01A1730E-199D-7F9F-B59D-3BCD6F84066C"
	tests := []struct {
		name    string
		query   string
		want    request
		wantErr bool
	}{
		{name: "omitted", want: request{Limit: domain.ListDefaultLimit}},
		{name: "empty", query: "?limit=", want: request{Limit: domain.ListDefaultLimit}},
		{name: "explicit", query: "?limit=5&cursor=" + cursor, want: request{Limit: 5, Cursor: cursor}},
		{name: "zero for validation", query: "?limit=0", want: request{Limit: 0}},
		{name: "negative for validation", query: "?limit=-1", want: request{Limit: -1}},
		{name: "above maximum for validation", query: "?limit=101", want: request{Limit: 101}},
		{name: "not integer", query: "?limit=abc", wantErr: true},
		{name: "fraction", query: "?limit=1.5", wantErr: true},
		{name: "leading zero", query: "?limit=05", wantErr: true},
		{name: "plus sign", query: "?limit=%2B5", wantErr: true},
		{name: "whitespace", query: "?limit=%205", wantErr: true},
		{name: "overflow", query: "?limit=99999999999999999999999999999", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r, _ := testContext(t, "/api/library/cards"+tt.query)
			got, err := parse(r)
			if tt.wantErr {
				typed, ok := errors.AsType[*httpkit.StatusError](err)
				if !ok || typed.Code != http.StatusBadRequest || typed.Response.Code != erresp.CodeValidation || typed.Err == nil {
					t.Fatalf("expected validation error retaining cause, got %v", err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("parse: got %+v, %v; want %+v", got, err, tt.want)
			}
		})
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
		{name: "default", req: request{Limit: domain.ListDefaultLimit}},
		{name: "valid", req: request{Limit: 5, Cursor: "01a1730e-199d-7f9f-b59d-3bcd6f84066c"}},
		{name: "limit at min", req: request{Limit: 1}},
		{name: "limit at max", req: request{Limit: 100}},
		{
			name:     "limit below min",
			req:      request{Limit: 0},
			wantErrs: []fieldErr{{"limit", validator.CodeOutOfRange}},
		},
		{
			name:     "limit above max",
			req:      request{Limit: 101},
			wantErrs: []fieldErr{{"limit", validator.CodeOutOfRange}},
		},
		{
			name:     "cursor invalid",
			req:      request{Limit: domain.ListDefaultLimit, Cursor: "not-a-uuid"},
			wantErrs: []fieldErr{{"cursor", domain.CodeInvalidCursor}},
		},
		{
			name:     "cursor uppercase",
			req:      request{Limit: domain.ListDefaultLimit, Cursor: "01A1730E-199D-7F9F-B59D-3BCD6F84066C"},
			wantErrs: []fieldErr{{"cursor", domain.CodeInvalidCursor}},
		},
		{
			name: "both invalid",
			req:  request{Limit: 0, Cursor: "bad"},
			wantErrs: []fieldErr{
				{"limit", validator.CodeOutOfRange},
				{"cursor", domain.CodeInvalidCursor},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := validate(tt.req)
			if len(tt.wantErrs) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			got := erresp.Validation(err).Errors
			if len(got) != len(tt.wantErrs) {
				t.Fatalf("errors: got %d, want %d (%v)", len(got), len(tt.wantErrs), err)
			}
			for i, want := range tt.wantErrs {
				if got[i].Field != want.field || got[i].Code != want.code {
					t.Errorf("errors[%d]: got %s/%s, want %s/%s",
						i, got[i].Field, got[i].Code, want.field, want.code)
				}
			}
		})
	}
}

func TestSanitize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		req  request
		want request
	}{
		{name: "empty", req: request{}, want: request{}},
		{
			name: "lowercase cursor unchanged",
			req:  request{Limit: 5, Cursor: "01a1730e-199d-7f9f-b59d-3bcd6f84066c"},
			want: request{Limit: 5, Cursor: "01a1730e-199d-7f9f-b59d-3bcd6f84066c"},
		},
		{
			name: "uppercase cursor lowercased",
			req:  request{Cursor: "01A1730E-199D-7F9F-B59D-3BCD6F84066C"},
			want: request{Cursor: "01a1730e-199d-7f9f-b59d-3bcd6f84066c"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.req
			sanitize(&got)
			if got != tt.want {
				t.Errorf("request: got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestToParams(t *testing.T) {
	t.Parallel()

	const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"

	tests := []struct {
		name string
		req  request
		want listParams
	}{
		{
			name: "default limit",
			req:  request{Limit: domain.ListDefaultLimit},
			want: listParams{OwnerID: ownerID, Limit: domain.ListDefaultLimit},
		},
		{
			name: "explicit limit and cursor",
			req:  request{Limit: 5, Cursor: id},
			want: listParams{OwnerID: ownerID, Limit: 5, Cursor: id},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := toParams(tt.req, ownerID)
			if got != tt.want {
				t.Errorf("params: got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestToResp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		data listResult
		want response
	}{
		{
			name: "nil rows",
			data: listResult{},
			want: response{Items: []item{}},
		},
		{
			name: "empty rows",
			data: listResult{Cards: []listCard{}},
			want: response{Items: []item{}},
		},
		{
			name: "preserves order",
			data: listResult{Cards: []listCard{
				{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", Title: "Title 1", Description: "Description 1"},
				{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066d", Title: "Title 2", Description: "Description 2"},
			}},
			want: response{Items: []item{
				{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", Title: "Title 1", Description: "Description 1"},
				{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066d", Title: "Title 2", Description: "Description 2"},
			}},
		},
		{
			name: "next cursor",
			data: listResult{
				Cards:      []listCard{{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", Title: "Title", Description: "Description"}},
				NextCursor: "01a1730e-199d-7f9f-b59d-3bcd6f84066c",
			},
			want: response{
				Items:      []item{{ID: "01a1730e-199d-7f9f-b59d-3bcd6f84066c", Title: "Title", Description: "Description"}},
				NextCursor: new("01a1730e-199d-7f9f-b59d-3bcd6f84066c"),
			},
		},
		{
			// The store may return the timestamps in any location; the
			// items give the same instants in UTC.
			name: "timestamps in UTC, and the change number",
			data: listResult{Cards: []listCard{{
				ID:           "01a1730e-199d-7f9f-b59d-3bcd6f84066c",
				Title:        "Title",
				Description:  "Description",
				CreatedAt:    time.Date(2026, 11, 18, 10, 0, 0, 0, time.FixedZone("UTC+1", 60*60)),
				UpdatedAt:    time.Date(2026, 11, 18, 10, 30, 0, 0, time.FixedZone("UTC+1", 60*60)),
				ChangeNumber: 7,
			}}},
			want: response{Items: []item{{
				ID:           "01a1730e-199d-7f9f-b59d-3bcd6f84066c",
				Title:        "Title",
				Description:  "Description",
				CreatedAt:    time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC),
				UpdatedAt:    time.Date(2026, 11, 18, 9, 30, 0, 0, time.UTC),
				ChangeNumber: 7,
			}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := toResp(tt.data)
			// A nil slice would serialize to null instead of [].
			if got.Items == nil {
				t.Fatal("items: got nil, want non-nil slice")
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("resp: got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestToResp_JSON(t *testing.T) {
	t.Parallel()

	// next_cursor must serialize as null, not be omitted.
	got, err := json.Marshal(toResp(listResult{}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `{"items":[],"next_cursor":null}`
	if string(got) != want {
		t.Errorf("json: got %v, want %v", string(got), want)
	}
}
