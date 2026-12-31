//go:build integration

package lcards_test

import (
	"database/sql"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/pipeline"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/apitest"
	"github.com/apotourlyan/ludustudii/internal/testkit/lcardstest"
	"github.com/google/uuid"
)

// newServer serves the API surface alone on a new database and returns it,
// the database, and a user registered on it, whom the tests act as.
func newServer(t *testing.T) (*httptest.Server, *sql.DB, apitest.User) {
	t.Helper()
	db := testkit.NewDB(t)
	log := slog.New(slog.DiscardHandler)
	onError := pipeline.ErrorHandler(log)
	srv := httptest.NewServer(pipeline.New(log, onError, apitest.New(t, db, onError)))
	t.Cleanup(srv.Close)
	return srv, db, apitest.NewUser(t, srv)
}

// do sends the request o describes to srv as u, with u's session cookie.
func do(t *testing.T, srv *httptest.Server, u apitest.User, o testkit.DoOpts) testkit.Response {
	t.Helper()
	o.Cookies = append(o.Cookies, u.Cookie)
	return testkit.Do(t, srv, o)
}

type cardRow struct {
	Title       string
	Description string
}

// The timestamps insertCard gives every card, in another zone than UTC.
// Responses give the same instants in UTC, as RFC 3339:
// "2026-11-18T09:15:30.123456Z" and "2026-11-18T09:20:00Z". They differ, so
// a response that swaps them fails.
var (
	seededCreatedAt = time.Date(2026, 11, 18, 10, 15, 30, 123456000, time.FixedZone("UTC+1", 60*60))
	seededUpdatedAt = time.Date(2026, 11, 18, 10, 20, 0, 0, time.FixedZone("UTC+1", 60*60))
)

// insertCard inserts a card owned by the user whose ID is ownerID, as the
// owner's next change.
func insertCard(t *testing.T, db *sql.DB, ownerID, id, title, description string) {
	t.Helper()
	lcardstest.InsertCard(t, db, lcardstest.Card{
		ID: id, OwnerID: ownerID, Title: title, Description: description,
		CreatedAt: seededCreatedAt, UpdatedAt: seededUpdatedAt,
	})
}

func getCard(t *testing.T, db *sql.DB, id string) cardRow {
	t.Helper()
	var got cardRow
	err := db.QueryRowContext(t.Context(),
		`SELECT title, description FROM learning_cards WHERE id = $1`, id,
	).Scan(&got.Title, &got.Description)
	if err != nil {
		t.Fatalf("query card: %v", err)
	}
	return got
}

// cardExists reports whether card id is there and isn't marked deleted.
func cardExists(t *testing.T, db *sql.DB, id string) bool {
	t.Helper()
	var exists bool
	err := db.QueryRowContext(t.Context(),
		`SELECT EXISTS (SELECT 1 FROM learning_cards WHERE id = $1 AND deleted_at IS NULL)`, id,
	).Scan(&exists)
	if err != nil {
		t.Fatalf("check card exists: %v", err)
	}
	return exists
}

func TestRouting(t *testing.T) {
	t.Parallel()

	t.Run("GET extra segment under card ID returns 404", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodGet,
			Path:   "/api/library/cards/01a1730e-199d-7f9f-b59d-3bcd6f84066c/extra",
		})
		testkit.AssertStatus(t, resp, http.StatusNotFound)
		testkit.AssertJSON(t, resp.Body, `{"code":"not_found"}`)
	})

	t.Run("HEAD /api/library/cards returns 200 with JSON content-type", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodHead,
			Path:   "/api/library/cards",
		})
		testkit.AssertStatus(t, resp, http.StatusOK)
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("content-type: got %q, want JSON", ct)
		}
	})

	// AutoHandleHEAD runs the GET handler and suppresses its body for both
	// successful lookups and errors. Both API paths document HEAD explicitly.
	for _, status := range []int{http.StatusOK, http.StatusNotFound} {
		t.Run(fmt.Sprintf("HEAD /api/library/cards/{id} returns %d", status), func(t *testing.T) {
			t.Parallel()
			srv, db, u := newServer(t)
			const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
			if status == http.StatusOK {
				insertCard(t, db, u.ID, id, "Title", "Description")
			}
			resp := do(t, srv, u, testkit.DoOpts{Method: http.MethodHead, Path: "/api/library/cards/" + id})
			testkit.AssertStatus(t, resp, status)
			if len(resp.Body) != 0 {
				t.Errorf("body: got %q, want empty", resp.Body)
			}
			if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Errorf("content-type: got %q, want JSON", ct)
			}
		})
	}

	t.Run("PATCH /api/library/cards returns 405 with Allow header", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodPatch,
			Path:   "/api/library/cards",
		})
		testkit.AssertStatus(t, resp, http.StatusMethodNotAllowed)
		if got := resp.Header.Get("Allow"); got != "GET, HEAD, POST" {
			t.Errorf("Allow: got %q, want %q", got, "GET, HEAD, POST")
		}
		testkit.AssertJSON(t, resp.Body, `{"code":"method_not_allowed"}`)
	})

	t.Run("PATCH /api/library/cards/{id} returns 405 with Allow header", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodPatch,
			Path:   "/api/library/cards/01a1730e-199d-7f9f-b59d-3bcd6f84066c",
		})
		testkit.AssertStatus(t, resp, http.StatusMethodNotAllowed)
		if got := resp.Header.Get("Allow"); got != "DELETE, GET, HEAD, PUT" {
			t.Errorf("Allow: got %q, want %q", got, "DELETE, GET, HEAD, PUT")
		}
		testkit.AssertJSON(t, resp.Body, `{"code":"method_not_allowed"}`)
	})
}

func TestList(t *testing.T) {
	t.Parallel()

	t.Run("empty DB", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodGet,
			Path:   "/api/library/cards",
		})
		testkit.AssertStatus(t, resp, http.StatusOK)
		testkit.AssertJSON(t, resp.Body, `{"items":[],"next_cursor":null}`)
	})

	t.Run("two seeded rows newest first", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		const (
			olderID = "01a1730e-199d-7f9f-b59d-3bcd6f84066a"
			newerID = "01a1730e-199d-7f9f-b59d-3bcd6f84066b"
		)
		insertCard(t, db, u.ID, olderID, "Older Title", "Older Description")
		insertCard(t, db, u.ID, newerID, "Newer Title", "Newer Description")

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodGet,
			Path:   "/api/library/cards",
		})
		testkit.AssertStatus(t, resp, http.StatusOK)
		testkit.AssertJSON(t, resp.Body, `{
			"items": [
				{"id":"01a1730e-199d-7f9f-b59d-3bcd6f84066b","title":"Newer Title","description":"Newer Description","created_at":"2026-11-18T09:15:30.123456Z","updated_at":"2026-11-18T09:20:00Z","change_number":2},
				{"id":"01a1730e-199d-7f9f-b59d-3bcd6f84066a","title":"Older Title","description":"Older Description","created_at":"2026-11-18T09:15:30.123456Z","updated_at":"2026-11-18T09:20:00Z","change_number":1}
			],
			"next_cursor": null
		}`)
	})

	t.Run("walk pages with limit 1", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		const (
			idA = "01a1730e-199d-7f9f-b59d-3bcd6f84066a"
			idB = "01a1730e-199d-7f9f-b59d-3bcd6f84066b"
			idC = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
		)
		insertCard(t, db, u.ID, idA, "Title A", "Description A")
		insertCard(t, db, u.ID, idB, "Title B", "Description B")
		insertCard(t, db, u.ID, idC, "Title C", "Description C")

		wantPages := []string{
			`{"items":[{"id":"01a1730e-199d-7f9f-b59d-3bcd6f84066c","title":"Title C","description":"Description C","created_at":"2026-11-18T09:15:30.123456Z","updated_at":"2026-11-18T09:20:00Z","change_number":3}],
				"next_cursor":"01a1730e-199d-7f9f-b59d-3bcd6f84066c"}`,
			`{"items":[{"id":"01a1730e-199d-7f9f-b59d-3bcd6f84066b","title":"Title B","description":"Description B","created_at":"2026-11-18T09:15:30.123456Z","updated_at":"2026-11-18T09:20:00Z","change_number":2}],
				"next_cursor":"01a1730e-199d-7f9f-b59d-3bcd6f84066b"}`,
			`{"items":[{"id":"01a1730e-199d-7f9f-b59d-3bcd6f84066a","title":"Title A","description":"Description A","created_at":"2026-11-18T09:15:30.123456Z","updated_at":"2026-11-18T09:20:00Z","change_number":1}],
				"next_cursor":null}`,
		}

		path := "/api/library/cards?limit=1"
		var pages int
		for {
			if pages == len(wantPages) {
				t.Fatalf("pages: got more than %d, want %d", pages, len(wantPages))
			}

			resp := do(t, srv, u, testkit.DoOpts{
				Method: http.MethodGet,
				Path:   path,
			})
			testkit.AssertStatus(t, resp, http.StatusOK)
			testkit.AssertJSON(t, resp.Body, wantPages[pages])
			pages++

			var got struct {
				NextCursor *string `json:"next_cursor"`
			}
			if err := json.Unmarshal(resp.Body, &got); err != nil {
				t.Fatalf("unmarshal response: %v\n%s", err, resp.Body)
			}
			if got.NextCursor == nil {
				break
			}
			path = "/api/library/cards?limit=1&cursor=" + *got.NextCursor
		}
		if pages != len(wantPages) {
			t.Errorf("pages: got %v, want %v", pages, len(wantPages))
		}
	})

	t.Run("uppercase cursor", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		const (
			idA = "01a1730e-199d-7f9f-b59d-3bcd6f84066a"
			idB = "01a1730e-199d-7f9f-b59d-3bcd6f84066b"
		)
		insertCard(t, db, u.ID, idA, "Title A", "Description A")
		insertCard(t, db, u.ID, idB, "Title B", "Description B")

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodGet,
			Path:   "/api/library/cards?cursor=" + strings.ToUpper(idB),
		})
		testkit.AssertStatus(t, resp, http.StatusOK)
		testkit.AssertJSON(t, resp.Body, `{
			"items": [{"id":"01a1730e-199d-7f9f-b59d-3bcd6f84066a","title":"Title A","description":"Description A","created_at":"2026-11-18T09:15:30.123456Z","updated_at":"2026-11-18T09:20:00Z","change_number":1}],
			"next_cursor": null
		}`)
	})

	t.Run("default limit", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		for range 21 {
			insertCard(t, db, u.ID, uuid.Must(uuid.NewV7()).String(), "Title", "Description")
		}

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodGet,
			Path:   "/api/library/cards",
		})
		testkit.AssertStatus(t, resp, http.StatusOK)

		var got struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
			NextCursor *string `json:"next_cursor"`
		}
		if err := json.Unmarshal(resp.Body, &got); err != nil {
			t.Fatalf("unmarshal response: %v\n%s", err, resp.Body)
		}
		if len(got.Items) != 20 {
			t.Fatalf("items: got %v, want %v", len(got.Items), 20)
		}
		// The cursor must be the last item on the page, not just any non-null
		// value.
		if got.NextCursor == nil {
			t.Fatalf("next_cursor: got %v, want %v", got.NextCursor, got.Items[19].ID)
		}
		if *got.NextCursor != got.Items[19].ID {
			t.Errorf("next_cursor: got %v, want %v", *got.NextCursor, got.Items[19].ID)
		}
	})

	invalid := []struct {
		name  string
		query string
		want  string
	}{
		{
			name:  "limit not an integer",
			query: "?limit=abc",
			want:  `{"code":"validation_error","errors":[{"field":"limit","code":"invalid_integer"}]}`,
		},
		{
			name:  "limit not canonical",
			query: "?limit=05",
			want:  `{"code":"validation_error","errors":[{"field":"limit","code":"invalid_integer"}]}`,
		},
		{
			name:  "limit overflow",
			query: "?limit=99999999999999999999999999999",
			want:  `{"code":"validation_error","errors":[{"field":"limit","code":"invalid_integer"}]}`,
		},
		{
			name:  "limit below min",
			query: "?limit=0",
			want:  `{"code":"validation_error","errors":[{"field":"limit","code":"out_of_range"}]}`,
		},
		{
			name:  "limit above max",
			query: "?limit=101",
			want:  `{"code":"validation_error","errors":[{"field":"limit","code":"out_of_range"}]}`,
		},
		{
			name:  "cursor not a uuid",
			query: "?cursor=not-a-uuid",
			want:  `{"code":"validation_error","errors":[{"field":"cursor","code":"invalid_cursor"}]}`,
		},
		{
			name:  "limit and cursor invalid",
			query: "?limit=0&cursor=bad",
			want: `{"code":"validation_error","errors":[
				{"field":"limit","code":"out_of_range"},
				{"field":"cursor","code":"invalid_cursor"}
			]}`,
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv, _, u := newServer(t)

			resp := do(t, srv, u, testkit.DoOpts{
				Method: http.MethodGet,
				Path:   "/api/library/cards" + tt.query,
			})
			testkit.AssertStatus(t, resp, http.StatusBadRequest)
			testkit.AssertJSON(t, resp.Body, tt.want)
		})
	}
}

func TestGet(t *testing.T) {
	t.Parallel()

	t.Run("seeded row", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
		insertCard(t, db, u.ID, id, "Title", "Description")

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodGet,
			Path:   "/api/library/cards/" + id,
		})
		testkit.AssertStatus(t, resp, http.StatusOK)
		testkit.AssertJSON(t, resp.Body, `{
			"id": "01a1730e-199d-7f9f-b59d-3bcd6f84066c",
			"title": "Title",
			"description": "Description",
			"created_at": "2026-11-18T09:15:30.123456Z",
			"updated_at": "2026-11-18T09:20:00Z",
			"change_number": 1
		}`)
	})

	t.Run("uppercase ID", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		const (
			lowerID = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
			upperID = "01A1730E-199D-7F9F-B59D-3BCD6F84066C"
		)
		insertCard(t, db, u.ID, lowerID, "Title", "Description")

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodGet,
			Path:   "/api/library/cards/" + upperID,
		})
		testkit.AssertStatus(t, resp, http.StatusOK)
		testkit.AssertJSON(t, resp.Body, `{
			"id": "01a1730e-199d-7f9f-b59d-3bcd6f84066c",
			"title": "Title",
			"description": "Description",
			"created_at": "2026-11-18T09:15:30.123456Z",
			"updated_at": "2026-11-18T09:20:00Z",
			"change_number": 1
		}`)
	})

	t.Run("missing UUIDv7", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodGet,
			Path:   "/api/library/cards/01a1730e-199d-7f9f-b59d-3bcd6f84066c",
		})
		testkit.AssertStatus(t, resp, http.StatusNotFound)
		testkit.AssertJSON(t, resp.Body, `{"code":"not_found"}`)
	})

	t.Run("urn:uuid prefix", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodGet,
			Path:   "/api/library/cards/urn:uuid:01a1730e-199d-7f9f-b59d-3bcd6f84066c",
		})
		testkit.AssertStatus(t, resp, http.StatusBadRequest)
		testkit.AssertJSON(t, resp.Body, `{"code":"validation_error","errors":[{"field":"id","code":"invalid_uuid7"}]}`)
	})
}

func TestCreate(t *testing.T) {
	t.Parallel()

	t.Run("valid", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPost,
			Path:        "/api/library/cards",
			ContentType: "application/json",
			Body:        `{"title":"\t Cafe\u0301 Title \n","description":"\t Cafe\u0301 Description \n"}`,
		})
		testkit.AssertStatus(t, resp, http.StatusCreated)

		var got struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(resp.Body, &got); err != nil {
			t.Fatalf("unmarshal response: %v\n%s", err, resp.Body)
		}
		// The body is the card as its GET returns it (ADR 0072).
		testkit.AssertJSON(t, resp.Body, string(getCardBody(t, srv, u, got.ID)))

		wantLocation := "/api/library/cards/" + got.ID
		if location := resp.Header.Get("Location"); location != wantLocation {
			t.Errorf("location: got %q, want %q", location, wantLocation)
		}

		parsed, err := uuid.Parse(got.ID)
		if err != nil {
			t.Fatalf("parse id %q: %v", got.ID, err)
		}
		if parsed.Version() != 7 {
			t.Errorf("uuid version: got %d, want 7", parsed.Version())
		}

		wantRow := cardRow{
			Title:       "Caf\u00E9 Title",
			Description: "Caf\u00E9 Description",
		}
		if row := getCard(t, db, got.ID); row != wantRow {
			t.Errorf("stored row: got %+q, want %+q", row, wantRow)
		}

		// The card belongs to the user whose session created it.
		var ownerID string
		if err := db.QueryRowContext(t.Context(),
			`SELECT owner_id FROM learning_cards WHERE id = $1`, got.ID,
		).Scan(&ownerID); err != nil {
			t.Fatalf("query owner: %v", err)
		}
		if ownerID != u.ID {
			t.Errorf("owner_id: got %q, want %q", ownerID, u.ID)
		}
	})

	t.Run("mixed case JSON media type", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPost,
			Path:        "/api/library/cards",
			ContentType: "Application/JSON; Charset=UTF-8",
			Body:        `{"title":"Title","description":"Description"}`,
		})
		testkit.AssertStatus(t, resp, http.StatusCreated)
	})

	t.Run("no Content-Type with a body", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodPost,
			Path:   "/api/library/cards",
			Body:   `{"title":"Title","description":"Description"}`,
		})
		testkit.AssertStatus(t, resp, http.StatusUnsupportedMediaType)
		testkit.AssertJSON(t, resp.Body, `{"code":"unsupported_media_type"}`)
	})

	t.Run("malformed JSON", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPost,
			Path:        "/api/library/cards",
			ContentType: "application/json",
			Body:        `{"title":`,
		})
		testkit.AssertStatus(t, resp, http.StatusBadRequest)
		testkit.AssertJSON(t, resp.Body, `{"code":"bind_error"}`)
	})

	// An empty body skips the media-type check (app/binder.go) and BindBody
	// returns early, so the request reaches validation with zero-value fields.
	t.Run("empty body", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPost,
			Path:        "/api/library/cards",
			ContentType: "application/json",
			Body:        "",
		})
		testkit.AssertStatus(t, resp, http.StatusBadRequest)
		testkit.AssertJSON(t, resp.Body, `{
			"code": "validation_error",
			"errors": [
				{"field": "title", "code": "required"},
				{"field": "description", "code": "required"}
			]
		}`)
	})

	t.Run("XML body", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPost,
			Path:        "/api/library/cards",
			ContentType: "application/xml",
			Body:        `<request><Title>Title</Title><Description>Description</Description></request>`,
		})
		testkit.AssertStatus(t, resp, http.StatusUnsupportedMediaType)
		testkit.AssertJSON(t, resp.Body, `{"code":"unsupported_media_type"}`)
	})

	t.Run("body over MaxBodyBytes", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPost,
			Path:        "/api/library/cards",
			ContentType: "application/json",
			Body:        strings.Repeat("a", pipeline.MaxBodyBytes+1),
		})
		testkit.AssertStatus(t, resp, http.StatusRequestEntityTooLarge)
		testkit.AssertJSON(t, resp.Body, `{"code":"payload_too_large"}`)
	})

	// Without a Content-Length the body-limit middleware cannot reject the
	// request up front; the limit is hit while the handler binds the body.
	t.Run("chunked body over MaxBodyBytes", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPost,
			Path:        "/api/library/cards",
			ContentType: "application/json",
			Body:        strings.Repeat("a", pipeline.MaxBodyBytes+1),
			Chunked:     true,
		})
		testkit.AssertStatus(t, resp, http.StatusRequestEntityTooLarge)
		testkit.AssertJSON(t, resp.Body, `{"code":"payload_too_large"}`)
	})
}

func TestUpdate(t *testing.T) {
	t.Parallel()

	t.Run("valid", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
		insertCard(t, db, u.ID, id, "Old Title", "Old Description")

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPut,
			Path:        "/api/library/cards/" + id,
			ContentType: "application/json",
			Body:        `{"title":"\t Cafe\u0301 New Title \n","description":"\t Cafe\u0301 New Description \n"}`,
		})
		testkit.AssertStatus(t, resp, http.StatusOK)
		// The body is the card as its GET returns it (ADR 0072).
		testkit.AssertJSON(t, resp.Body, string(getCardBody(t, srv, u, id)))

		wantRow := cardRow{
			Title:       "Caf\u00E9 New Title",
			Description: "Caf\u00E9 New Description",
		}
		if row := getCard(t, db, id); row != wantRow {
			t.Errorf("stored row: got %+q, want %+q", row, wantRow)
		}
	})

	t.Run("missing ID", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPut,
			Path:        "/api/library/cards/01a1730e-199d-7f9f-b59d-3bcd6f84066c",
			ContentType: "application/json",
			Body:        `{"title":"Title","description":"Description"}`,
		})
		testkit.AssertStatus(t, resp, http.StatusNotFound)
		testkit.AssertJSON(t, resp.Body, `{"code":"not_found"}`)
	})

	t.Run("urn:uuid prefix", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPut,
			Path:        "/api/library/cards/urn:uuid:01a1730e-199d-7f9f-b59d-3bcd6f84066c",
			ContentType: "application/json",
			Body:        `{"title":"Title","description":"Description"}`,
		})
		testkit.AssertStatus(t, resp, http.StatusBadRequest)
		testkit.AssertJSON(t, resp.Body, `{"code":"validation_error","errors":[{"field":"id","code":"invalid_uuid7"}]}`)
	})

	t.Run("XML body", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
		original := cardRow{
			Title:       "Original Title",
			Description: "Original Description",
		}
		insertCard(t, db, u.ID, id, original.Title, original.Description)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPut,
			Path:        "/api/library/cards/" + id,
			ContentType: "application/xml",
			Body:        `<request><Title>New Title</Title><Description>New Description</Description></request>`,
		})
		testkit.AssertStatus(t, resp, http.StatusUnsupportedMediaType)
		testkit.AssertJSON(t, resp.Body, `{"code":"unsupported_media_type"}`)

		if row := getCard(t, db, id); row != original {
			t.Errorf("stored row: got %+q, want %+q", row, original)
		}
	})

	t.Run("invalid field leaves row unchanged", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
		original := cardRow{
			Title:       "Original Title",
			Description: "Original Description",
		}
		insertCard(t, db, u.ID, id, original.Title, original.Description)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPut,
			Path:        "/api/library/cards/" + id,
			ContentType: "application/json",
			Body:        `{"title":"","description":"New Description"}`,
		})
		testkit.AssertStatus(t, resp, http.StatusBadRequest)
		testkit.AssertJSON(t, resp.Body, `{
			"code": "validation_error",
			"errors": [
				{"field": "title", "code": "required"}
			]
		}`)

		if row := getCard(t, db, id); row != original {
			t.Errorf("stored row: got %+q, want %+q", row, original)
		}
	})

	t.Run("chunked body over MaxBodyBytes", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
		original := cardRow{
			Title:       "Original Title",
			Description: "Original Description",
		}
		insertCard(t, db, u.ID, id, original.Title, original.Description)

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPut,
			Path:        "/api/library/cards/" + id,
			ContentType: "application/json",
			Body:        strings.Repeat("a", pipeline.MaxBodyBytes+1),
			Chunked:     true,
		})
		testkit.AssertStatus(t, resp, http.StatusRequestEntityTooLarge)
		testkit.AssertJSON(t, resp.Body, `{"code":"payload_too_large"}`)

		if row := getCard(t, db, id); row != original {
			t.Errorf("stored row: got %+q, want %+q", row, original)
		}
	})
}

func TestDelete(t *testing.T) {
	t.Parallel()

	t.Run("seeded row then second delete returns 404", func(t *testing.T) {
		t.Parallel()
		srv, db, u := newServer(t)

		const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
		insertCard(t, db, u.ID, id, "Title", "Description")

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodDelete,
			Path:   "/api/library/cards/" + id,
		})
		testkit.AssertStatus(t, resp, http.StatusNoContent)
		if len(resp.Body) != 0 {
			t.Errorf("first delete body: got %q, want empty", resp.Body)
		}
		if cardExists(t, db, id) {
			t.Errorf("card %s still exists after delete", id)
		}

		resp = do(t, srv, u, testkit.DoOpts{
			Method: http.MethodDelete,
			Path:   "/api/library/cards/" + id,
		})
		testkit.AssertStatus(t, resp, http.StatusNotFound)
		testkit.AssertJSON(t, resp.Body, `{"code":"not_found"}`)
	})

	t.Run("urn:uuid prefix", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		resp := do(t, srv, u, testkit.DoOpts{
			Method: http.MethodDelete,
			Path:   "/api/library/cards/urn:uuid:01a1730e-199d-7f9f-b59d-3bcd6f84066c",
		})
		testkit.AssertStatus(t, resp, http.StatusBadRequest)
		testkit.AssertJSON(t, resp.Body, `{"code":"validation_error","errors":[{"field":"id","code":"invalid_uuid7"}]}`)
	})
}

// A deleted card is gone from every operation, though its row stays for a
// while (ADR 0080): the list has only the others, and the card itself is not
// found, exactly like one that doesn't exist.
func TestDeletedCard(t *testing.T) {
	t.Parallel()
	srv, db, u := newServer(t)

	const (
		id   = "01a1730e-199d-7f9f-b59d-3bcd6f84066a"
		kept = "01a1730e-199d-7f9f-b59d-3bcd6f84066b"
		path = "/api/library/cards"
	)
	insertCard(t, db, u.ID, id, "Deleted", "Description")
	insertCard(t, db, u.ID, kept, "Kept", "Description")
	resp := do(t, srv, u, testkit.DoOpts{Method: http.MethodDelete, Path: path + "/" + id})
	testkit.AssertStatus(t, resp, http.StatusNoContent)

	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete} {
		o := testkit.DoOpts{Method: method, Path: path + "/" + id}
		if method == http.MethodPut {
			o.ContentType = "application/json"
			o.Body = `{"title":"Back","description":"Description"}`
		}
		resp := do(t, srv, u, o)
		testkit.AssertStatus(t, resp, http.StatusNotFound)
		if method != http.MethodHead {
			testkit.AssertJSON(t, resp.Body, `{"code":"not_found"}`)
		}
	}

	resp = do(t, srv, u, testkit.DoOpts{Method: http.MethodGet, Path: path})
	testkit.AssertStatus(t, resp, http.StatusOK)
	var page struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Body, &page); err != nil {
		t.Fatalf("unmarshal page: %v\n%s", err, resp.Body)
	}
	if len(page.Items) != 1 || page.Items[0].ID != kept {
		t.Errorf("list: got %+v, want only %s", page.Items, kept)
	}
}

func TestLifecycle(t *testing.T) {
	t.Parallel()
	srv, _, u := newServer(t)

	// 1. POST
	resp := do(t, srv, u, testkit.DoOpts{
		Method:      http.MethodPost,
		Path:        "/api/library/cards",
		ContentType: "application/json",
		Body:        `{"title":"Initial Title","description":"Initial Description"}`,
	})
	testkit.AssertStatus(t, resp, http.StatusCreated)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Body, &created); err != nil {
		t.Fatalf("unmarshal POST response: %v\n%s", err, resp.Body)
	}

	location := resp.Header.Get("Location")
	if location == "" {
		t.Fatal("POST response: missing Location header")
	}

	path := "/api/library/cards/" + created.ID

	// 2. GET after create, following the Location header
	resp = do(t, srv, u, testkit.DoOpts{
		Method: http.MethodGet,
		Path:   location,
	})
	testkit.AssertStatus(t, resp, http.StatusOK)
	assertContent(t, resp.Body, cardContent{created.ID, "Initial Title", "Initial Description"})

	// 3. PUT
	resp = do(t, srv, u, testkit.DoOpts{
		Method:      http.MethodPut,
		Path:        path,
		ContentType: "application/json",
		Body:        `{"title":"Updated Title","description":"Updated Description"}`,
	})
	testkit.AssertStatus(t, resp, http.StatusOK)
	assertContent(t, resp.Body, cardContent{created.ID, "Updated Title", "Updated Description"})

	// 4. GET after update
	resp = do(t, srv, u, testkit.DoOpts{
		Method: http.MethodGet,
		Path:   path,
	})
	testkit.AssertStatus(t, resp, http.StatusOK)
	assertContent(t, resp.Body, cardContent{created.ID, "Updated Title", "Updated Description"})

	// 5. DELETE
	resp = do(t, srv, u, testkit.DoOpts{
		Method: http.MethodDelete,
		Path:   path,
	})
	testkit.AssertStatus(t, resp, http.StatusNoContent)
	if len(resp.Body) != 0 {
		t.Errorf("DELETE body: got %q, want empty", resp.Body)
	}

	// 6. GET after delete -> 404
	resp = do(t, srv, u, testkit.DoOpts{
		Method: http.MethodGet,
		Path:   path,
	})
	testkit.AssertStatus(t, resp, http.StatusNotFound)
	testkit.AssertJSON(t, resp.Body, `{"code":"not_found"}`)
}

// Each change of a user's cards takes the user's next number, which the card
// carries. Every answer that reads cards, a HEAD's included, says which change
// it's current to, and a deletion's answer gives its own number; a 404 has
// none. Another user's changes don't count (ADR 0080).
func TestChangeNumbers(t *testing.T) {
	t.Parallel()
	srv, _, u := newServer(t)
	other := apitest.NewUser(t, srv)

	const cards = "/api/library/cards"
	send := func(as apitest.User, method, path string, wantStatus int, wantHeader string) testkit.Response {
		t.Helper()
		o := testkit.DoOpts{Method: method, Path: path}
		if method == http.MethodPost || method == http.MethodPut {
			o.ContentType = "application/json"
			o.Body = `{"title":"Title","description":"Description"}`
		}
		resp := do(t, srv, as, o)
		testkit.AssertStatus(t, resp, wantStatus)
		if got := resp.Header.Get("X-Change-Number"); got != wantHeader {
			t.Errorf("%s %s: X-Change-Number: got %q, want %q", method, path, got, wantHeader)
		}
		return resp
	}
	type card struct {
		ID           string `json:"id"`
		ChangeNumber int64  `json:"change_number"`
	}
	assertCard := func(resp testkit.Response, want int64) card {
		t.Helper()
		var got card
		if err := json.Unmarshal(resp.Body, &got); err != nil {
			t.Fatalf("unmarshal card: %v\n%s", err, resp.Body)
		}
		if got.ChangeNumber != want {
			t.Errorf("change_number: got %d, want %d", got.ChangeNumber, want)
		}
		return got
	}

	send(u, http.MethodGet, cards, http.StatusOK, "0")
	first := assertCard(send(u, http.MethodPost, cards, http.StatusCreated, ""), 1)
	second := assertCard(send(u, http.MethodPost, cards, http.StatusCreated, ""), 2)
	assertCard(send(u, http.MethodPut, cards+"/"+first.ID, http.StatusOK, ""), 3)

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		send(u, method, cards, http.StatusOK, "3")
		send(u, method, cards+"/"+second.ID, http.StatusOK, "3")
		send(other, method, cards, http.StatusOK, "0")
	}
	assertCard(send(u, http.MethodGet, cards+"/"+second.ID, http.StatusOK, "3"), 2)

	send(u, http.MethodDelete, cards+"/"+second.ID, http.StatusNoContent, "4")
	send(u, http.MethodDelete, cards+"/"+second.ID, http.StatusNotFound, "")
	send(u, http.MethodPut, cards+"/"+second.ID, http.StatusNotFound, "")
	send(u, http.MethodGet, cards+"/"+second.ID, http.StatusNotFound, "")
	send(u, http.MethodGet, cards, http.StatusOK, "4")

	assertCard(send(other, http.MethodPost, cards, http.StatusCreated, ""), 1)
}

// changesPath is the changes endpoint's path, without its since.
const changesPath = "/api/library/cards/changes?since="

// changes is an answer to asking for the changes: its body, and its number.
type changes struct {
	Reload bool `json:"reload"`
	Cards  []struct {
		ID           string `json:"id"`
		ChangeNumber int64  `json:"change_number"`
	} `json:"cards"`
	DeletedIDs []string `json:"deleted_ids"`
	number     int64
}

// changesSince asks for u's changes after since.
func changesSince(t *testing.T, srv *httptest.Server, u apitest.User, since int64) changes {
	t.Helper()
	resp := do(t, srv, u, testkit.DoOpts{Method: http.MethodGet, Path: changesPath + strconv.FormatInt(since, 10)})
	testkit.AssertStatus(t, resp, http.StatusOK)
	var got changes
	if err := json.Unmarshal(resp.Body, &got); err != nil {
		t.Fatalf("unmarshal changes: %v\n%s", err, resp.Body)
	}
	number, err := strconv.ParseInt(resp.Header.Get("X-Change-Number"), 10, 64)
	if err != nil {
		t.Fatalf("X-Change-Number: %v", err)
	}
	got.number = number
	return got
}

// A client that knows a change is told the later ones: a card as its GET
// returns it, and a deleted card's ID alone. Another user is told nothing of
// them, and a HEAD answers without a body (ADR 0080).
func TestChanges(t *testing.T) {
	t.Parallel()
	srv, db, u := newServer(t)
	other := apitest.NewUser(t, srv)

	const (
		known   = "01a1730e-199d-7f9f-b59d-3bcd6f84066a"
		deleted = "01a1730e-199d-7f9f-b59d-3bcd6f84066b"
		created = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
	)
	insertCard(t, db, u.ID, known, "Known", "Description")
	insertCard(t, db, u.ID, deleted, "Deleted", "Description")
	insertCard(t, db, u.ID, created, "Created", "Description")
	resp := do(t, srv, u, testkit.DoOpts{Method: http.MethodDelete, Path: "/api/library/cards/" + deleted})
	testkit.AssertStatus(t, resp, http.StatusNoContent)

	resp = do(t, srv, u, testkit.DoOpts{Method: http.MethodGet, Path: changesPath + "2"})
	testkit.AssertStatus(t, resp, http.StatusOK)
	card := do(t, srv, u, testkit.DoOpts{Method: http.MethodGet, Path: "/api/library/cards/" + created})
	testkit.AssertStatus(t, card, http.StatusOK)
	testkit.AssertJSON(t, resp.Body,
		`{"reload":false,"cards":[`+string(card.Body)+`],"deleted_ids":["`+deleted+`"]}`)
	if got := resp.Header.Get("X-Change-Number"); got != "4" {
		t.Errorf("X-Change-Number: got %q, want %q", got, "4")
	}

	resp = do(t, srv, other, testkit.DoOpts{Method: http.MethodGet, Path: changesPath + "0"})
	testkit.AssertStatus(t, resp, http.StatusOK)
	testkit.AssertJSON(t, resp.Body, `{"reload":false,"cards":[],"deleted_ids":[]}`)

	resp = do(t, srv, u, testkit.DoOpts{Method: http.MethodHead, Path: changesPath + "2"})
	testkit.AssertStatus(t, resp, http.StatusOK)
	if got := resp.Header.Get("X-Change-Number"); got != "4" {
		t.Errorf("HEAD: X-Change-Number: got %q, want %q", got, "4")
	}
}

// Asking for the changes requires a session but doesn't extend it, since the
// client asks on its own, while listing the cards, the user's activity, does
// (ADR 0079).
func TestChanges_DoesNotExtendTheSession(t *testing.T) {
	t.Parallel()
	srv, db, u := newServer(t)

	resp := testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodGet, Path: changesPath + "0"})
	testkit.AssertStatus(t, resp, http.StatusUnauthorized)

	// Last used two minutes ago, so a route that extends the session records
	// this use.
	var lastSeenAt time.Time
	if err := db.QueryRowContext(t.Context(), `
		UPDATE sessions
		SET last_seen_at = last_seen_at - interval '2 minutes', created_at = created_at - interval '2 minutes'
		WHERE user_id = $1
		RETURNING last_seen_at`, u.ID,
	).Scan(&lastSeenAt); err != nil {
		t.Fatal(err)
	}
	extended := func() bool {
		t.Helper()
		var got time.Time
		if err := db.QueryRowContext(t.Context(),
			`SELECT last_seen_at FROM sessions WHERE user_id = $1`, u.ID,
		).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got.After(lastSeenAt)
	}

	changesSince(t, srv, u, 0)
	if extended() {
		t.Error("asking for the changes extended the session")
	}
	resp = do(t, srv, u, testkit.DoOpts{Method: http.MethodGet, Path: "/api/library/cards"})
	testkit.AssertStatus(t, resp, http.StatusOK)
	if !extended() {
		t.Error("listing the cards didn't extend the session")
	}
}

func TestChanges_InvalidSince(t *testing.T) {
	t.Parallel()
	srv, _, u := newServer(t)

	for since, code := range map[string]string{"": "required", "abc": "invalid_integer", "-1": "out_of_range"} {
		resp := do(t, srv, u, testkit.DoOpts{Method: http.MethodGet, Path: changesPath + since})
		testkit.AssertStatus(t, resp, http.StatusBadRequest)
		testkit.AssertJSON(t, resp.Body, `{"code":"validation_error","errors":[{"field":"since","code":"`+code+`"}]}`)
	}
}

// With 100 changed cards the changes are told, and with 101 the client is
// told to reload, which is a normal answer with the current number.
func TestChanges_TooMany(t *testing.T) {
	t.Parallel()
	srv, db, u := newServer(t)
	for range 101 {
		insertCard(t, db, u.ID, uuid.Must(uuid.NewV7()).String(), "Title", "Description")
	}

	got := changesSince(t, srv, u, 1)
	if got.Reload || len(got.Cards) != 100 || got.number != 101 {
		t.Errorf("100 changes: got reload %v, %d cards, number %d; want 100 cards and number 101",
			got.Reload, len(got.Cards), got.number)
	}
	got = changesSince(t, srv, u, 0)
	if !got.Reload || len(got.Cards) != 0 || got.number != 101 {
		t.Errorf("101 changes: got reload %v, %d cards, number %d; want only to reload, and number 101",
			got.Reload, len(got.Cards), got.number)
	}
}

// Cards that one user creates at once are all told to a client that asks as
// they're stored, each time from the number of its last answer, whichever is
// stored first: an answer has every change up to its number, so none is ever
// behind the client (ADR 0080).
func TestChanges_WritesAtOnce(t *testing.T) {
	t.Parallel()
	srv, _, u := newServer(t)

	const writers, cardsEach = 5, 8
	created := make(chan struct{})
	var wg sync.WaitGroup
	defer wg.Wait() // A failure below still waits for the writers.
	for range writers {
		wg.Go(func() {
			for range cardsEach {
				resp := do(t, srv, u, testkit.DoOpts{
					Method: http.MethodPost, Path: "/api/library/cards", ContentType: "application/json",
					Body: `{"title":"Title","description":"Description"}`,
				})
				if resp.StatusCode != http.StatusCreated {
					t.Errorf("create: got %d, want 201\n%s", resp.StatusCode, resp.Body)
				}
			}
		})
	}
	go func() {
		wg.Wait()
		close(created)
	}()

	var since int64
	for asked := false; !asked; {
		select {
		case <-created:
			asked = true // This is the last time: nothing changes anymore.
		default:
		}
		got := changesSince(t, srv, u, since)
		// Each change is another card, so the answer has one per number.
		if want := got.number - since; int64(len(got.Cards)) != want {
			t.Fatalf("since %d: got %d cards up to %d, want %d", since, len(got.Cards), got.number, want)
		}
		for i, c := range got.Cards {
			if want := since + int64(i) + 1; c.ChangeNumber != want {
				t.Fatalf("since %d: card %d: got number %d, want %d", since, i, c.ChangeNumber, want)
			}
		}
		since = got.number
	}
	if since != writers*cardsEach {
		t.Errorf("last number: got %d, want %d", since, writers*cardsEach)
	}
}

// Strict binding rejects any field a request body doesn't take, the card's
// read-only timestamps included, and the card stays as it was.
func TestUnknownRequestFields(t *testing.T) {
	t.Parallel()
	bodies := []struct {
		name string
		body string
	}{
		{"unknown field", `{"title":"Changed","description":"Changed description","extra":true}`},
		{"created_at", `{"title":"Changed","description":"Changed description","created_at":"2026-11-18T09:00:00Z"}`},
		{"updated_at", `{"title":"Changed","description":"Changed description","updated_at":"2026-11-18T09:00:00Z"}`},
	}
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		for _, tt := range bodies {
			t.Run(method+" "+tt.name, func(t *testing.T) {
				t.Parallel()
				srv, db, u := newServer(t)
				const id = "01a1730e-199d-7f9f-b59d-3bcd6f84066c"
				original := cardRow{Title: "Original", Description: "Original description"}
				insertCard(t, db, u.ID, id, original.Title, original.Description)
				path := "/api/library/cards"
				if method == http.MethodPut {
					path += "/" + id
				}
				resp := do(t, srv, u, testkit.DoOpts{
					Method:      method,
					Path:        path,
					ContentType: "application/json",
					Body:        tt.body,
				})
				testkit.AssertStatus(t, resp, http.StatusBadRequest)
				testkit.AssertJSON(t, resp.Body, `{"code":"bind_error"}`)
				if row := getCard(t, db, id); row != original {
					t.Errorf("stored row: got %+q, want %+q", row, original)
				}
				var count int
				if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM learning_cards`).Scan(&count); err != nil {
					t.Fatal(err)
				}
				if count != 1 {
					t.Errorf("card count: got %d, want 1", count)
				}
			})
		}
	}
}

func TestTimestamps(t *testing.T) {
	t.Parallel()

	t.Run("a created card's updated_at equals its created_at", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		id := createCard(t, srv, u, `{"title":"Title","description":"Description"}`)

		got := readTimes(t, getCardBody(t, srv, u, id))
		if !got.UpdatedAt.Equal(got.CreatedAt) {
			t.Errorf("updated_at: got %v, want created_at %v", got.UpdatedAt, got.CreatedAt)
		}
	})

	t.Run("an update moves updated_at and keeps created_at", func(t *testing.T) {
		t.Parallel()
		srv, _, u := newServer(t)

		id := createCard(t, srv, u, `{"title":"Title","description":"Description"}`)
		before := readTimes(t, getCardBody(t, srv, u, id))

		resp := do(t, srv, u, testkit.DoOpts{
			Method:      http.MethodPut,
			Path:        "/api/library/cards/" + id,
			ContentType: "application/json",
			Body:        `{"title":"New Title","description":"New Description"}`,
		})
		testkit.AssertStatus(t, resp, http.StatusOK)

		after := readTimes(t, getCardBody(t, srv, u, id))
		if !after.CreatedAt.Equal(before.CreatedAt) {
			t.Errorf("created_at: got %v, want unchanged %v", after.CreatedAt, before.CreatedAt)
		}
		if !after.UpdatedAt.After(before.UpdatedAt) {
			t.Errorf("updated_at: got %v, want later than %v", after.UpdatedAt, before.UpdatedAt)
		}

		// The list gives the same timestamps as the card's own response.
		resp = do(t, srv, u, testkit.DoOpts{Method: http.MethodGet, Path: "/api/library/cards"})
		testkit.AssertStatus(t, resp, http.StatusOK)
		var page struct {
			Items []jsontext.Value `json:"items"`
		}
		if err := json.Unmarshal(resp.Body, &page); err != nil {
			t.Fatalf("unmarshal list: %v\n%s", err, resp.Body)
		}
		if len(page.Items) != 1 {
			t.Fatalf("items: got %d, want 1", len(page.Items))
		}
		if listed := readTimes(t, page.Items[0]); listed != after {
			t.Errorf("listed timestamps: got %+v, want %+v", listed, after)
		}
	})
}

// A card belongs to the user who created it (ADR 0055): another user
// doesn't list it, and their GET, HEAD, PUT and DELETE of it answer exactly
// what they answer for an ID no card has, and leave it as it was.
func TestOwnership(t *testing.T) {
	t.Parallel()

	const (
		ownedID   = "01a1730e-199d-7f9f-b59d-3bcd6f84066a"
		missingID = "01a1730e-199d-7f9f-b59d-3bcd6f84066b"
	)
	original := cardRow{Title: "Owner's Title", Description: "Owner's Description"}

	t.Run("another user's list leaves the card out", func(t *testing.T) {
		t.Parallel()
		srv, db, owner := newServer(t)
		other := apitest.NewUser(t, srv)
		insertCard(t, db, owner.ID, ownedID, original.Title, original.Description)
		insertCard(t, db, other.ID, missingID, "Other's Title", "Other's Description")

		resp := do(t, srv, other, testkit.DoOpts{Method: http.MethodGet, Path: "/api/library/cards"})
		testkit.AssertStatus(t, resp, http.StatusOK)
		testkit.AssertJSON(t, resp.Body, `{
			"items": [{"id":"01a1730e-199d-7f9f-b59d-3bcd6f84066b","title":"Other's Title","description":"Other's Description","created_at":"2026-11-18T09:15:30.123456Z","updated_at":"2026-11-18T09:20:00Z","change_number":1}],
			"next_cursor": null
		}`)

		// The owner's cursor doesn't reach into the owner's cards either.
		resp = do(t, srv, other, testkit.DoOpts{Method: http.MethodGet, Path: "/api/library/cards?cursor=" + missingID})
		testkit.AssertStatus(t, resp, http.StatusOK)
		testkit.AssertJSON(t, resp.Body, `{"items":[],"next_cursor":null}`)
	})

	requests := []struct {
		method string
		opts   func(path string) testkit.DoOpts
	}{
		{http.MethodGet, func(path string) testkit.DoOpts {
			return testkit.DoOpts{Method: http.MethodGet, Path: path}
		}},
		{http.MethodHead, func(path string) testkit.DoOpts {
			return testkit.DoOpts{Method: http.MethodHead, Path: path}
		}},
		{http.MethodPut, func(path string) testkit.DoOpts {
			return testkit.DoOpts{
				Method:      http.MethodPut,
				Path:        path,
				ContentType: "application/json",
				Body:        `{"title":"Other's Title","description":"Other's Description"}`,
			}
		}},
		{http.MethodDelete, func(path string) testkit.DoOpts {
			return testkit.DoOpts{Method: http.MethodDelete, Path: path}
		}},
	}
	for _, tt := range requests {
		t.Run(tt.method+" of another user's card is not found", func(t *testing.T) {
			t.Parallel()
			srv, db, owner := newServer(t)
			other := apitest.NewUser(t, srv)
			insertCard(t, db, owner.ID, ownedID, original.Title, original.Description)

			missing := do(t, srv, other, tt.opts("/api/library/cards/"+missingID))
			testkit.AssertStatus(t, missing, http.StatusNotFound)
			if tt.method != http.MethodHead {
				testkit.AssertJSON(t, missing.Body, `{"code":"not_found"}`)
			}

			owned := do(t, srv, other, tt.opts("/api/library/cards/"+ownedID))
			if owned.StatusCode != missing.StatusCode || string(owned.Body) != string(missing.Body) {
				t.Errorf("another user's card: got %d %s, want %d %s, as for a missing card",
					owned.StatusCode, owned.Body, missing.StatusCode, missing.Body)
			}

			if row := getCard(t, db, ownedID); row != original {
				t.Errorf("stored row: got %+q, want unchanged %+q", row, original)
			}

			// The owner still reads it.
			resp := do(t, srv, owner, testkit.DoOpts{Method: http.MethodGet, Path: "/api/library/cards/" + ownedID})
			testkit.AssertStatus(t, resp, http.StatusOK)
		})
	}
}

// cardContent is what a card response holds besides its timestamps.
type cardContent struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

func assertContent(t *testing.T, body []byte, want cardContent) {
	t.Helper()
	var got cardContent
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal card: %v\n%s", err, body)
	}
	if got != want {
		t.Errorf("card: got %+v, want %+v", got, want)
	}
}

// cardTimes are a card response's timestamps.
type cardTimes struct {
	CreatedAt time.Time
	UpdatedAt time.Time
}

// readTimes returns the timestamps of the card in body, failing the test
// unless each is an RFC 3339 timestamp in UTC.
func readTimes(t *testing.T, body []byte) cardTimes {
	t.Helper()
	var raw struct {
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("unmarshal card: %v\n%s", err, body)
	}
	return cardTimes{
		CreatedAt: parseUTC(t, "created_at", raw.CreatedAt),
		UpdatedAt: parseUTC(t, "updated_at", raw.UpdatedAt),
	}
}

func parseUTC(t *testing.T, field, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		t.Fatalf("%s: %v", field, err)
	}
	if !strings.HasSuffix(value, "Z") {
		t.Errorf("%s: got %q, want UTC", field, value)
	}
	return parsed
}

// createCard creates a card from body through the API as u and returns its
// ID.
func createCard(t *testing.T, srv *httptest.Server, u apitest.User, body string) string {
	t.Helper()
	resp := do(t, srv, u, testkit.DoOpts{
		Method:      http.MethodPost,
		Path:        "/api/library/cards",
		ContentType: "application/json",
		Body:        body,
	})
	testkit.AssertStatus(t, resp, http.StatusCreated)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Body, &created); err != nil {
		t.Fatalf("unmarshal POST response: %v\n%s", err, resp.Body)
	}
	return created.ID
}

// getCardBody returns the body of the card's GET response to u.
func getCardBody(t *testing.T, srv *httptest.Server, u apitest.User, id string) []byte {
	t.Helper()
	resp := do(t, srv, u, testkit.DoOpts{Method: http.MethodGet, Path: "/api/library/cards/" + id})
	testkit.AssertStatus(t, resp, http.StatusOK)
	return resp.Body
}
