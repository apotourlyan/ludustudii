//go:build unit

package clienterrors

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/infra/logging"
	"github.com/apotourlyan/ludustudii/internal/kit/erresp"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/validator"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/domain"
)

// fakeLimits stand in for a client's own limit and the server-wide one.
// Each answers with its fakeAnswer, and checks records which were asked, in
// order.
type fakeLimits struct {
	client, server fakeAnswer
	checks         []string
}

type fakeAnswer struct {
	allow bool
	wait  time.Duration
}

// allowing returns fakeLimits that allow every request.
func allowing() *fakeLimits {
	return &fakeLimits{client: fakeAnswer{allow: true}, server: fakeAnswer{allow: true}}
}

type fakeClientLimit struct{ *fakeLimits }

func (f fakeClientLimit) Allow(*http.Request, time.Time) (bool, time.Duration) {
	f.checks = append(f.checks, "client")
	return f.client.allow, f.client.wait
}

type fakeServerLimit struct{ *fakeLimits }

func (f fakeServerLimit) Allow(time.Time) (bool, time.Duration) {
	f.checks = append(f.checks, "server")
	return f.server.allow, f.server.wait
}

// newHandler returns a Handler that writes to log, limited by l.
func newHandler(log *slog.Logger, l *fakeLimits) *Handler {
	return NewHandler(log, fakeClientLimit{l}, fakeServerLimit{l})
}

// testHandler returns a Handler that writes JSON records to logs, limited
// by l, and the logs.
func testHandler(l *fakeLimits) (*Handler, *bytes.Buffer) {
	var logs bytes.Buffer
	return newHandler(slog.New(slog.NewJSONHandler(&logs, nil)), l), &logs
}

func newRequest(t *testing.T, body []byte) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, domain.ClientErrorsPath, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

// validReport returns a report with every field, within its limits.
func validReport() map[string]any {
	return map[string]any{
		"kind":        "server",
		"message":     "Request failed with status 500",
		"stack":       "Error: Request failed\n    at load (app.js:1:2)",
		"occurred_at": "2026-12-09T09:30:00.123Z",
		"route":       "/library/cards/$id",
		"app_load_id": "3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f",
		"app_version": "1.0.0",
		"count":       2,
		"failed_request": map[string]any{
			"status":     500,
			"code":       "unexpected_error",
			"request_id": "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI",
		},
		"trail": []any{validEntry()},
	}
}

// validEntry returns a trail entry with every field, within its limits,
// whatever its kind: the fields are limited, not tied to a kind.
func validEntry() map[string]any {
	return map[string]any{
		"at":         "2026-12-09T09:29:58.004Z",
		"kind":       "response",
		"route":      "/library/cards/$id",
		"params":     map[string]any{"id": "019a0000-0000-7000-8000-000000000001"},
		"method":     "GET",
		"path":       "/api/library/cards/{id}",
		"status":     500,
		"request_id": "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI",
		"message":    "Couldn't load the card.",
		"change":     "ended",
	}
}

// minimalReport returns a report with only the required fields.
func minimalReport() map[string]any {
	return map[string]any{
		"kind":        "uncaught",
		"message":     "boom",
		"occurred_at": "2026-12-09T09:30:00Z",
		"route":       "/",
		"app_load_id": "3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f",
		"app_version": "1.0.0",
		"count":       1,
		"trail":       []any{},
	}
}

func batch(t *testing.T, reports ...map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"reports": reports})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// records decodes the JSON records in logs.
func records(t *testing.T, logs *bytes.Buffer) []map[string]any {
	t.Helper()
	var recs []map[string]any
	dec := json.NewDecoder(logs)
	for {
		var rec map[string]any
		if err := dec.Decode(&rec); errors.Is(err, io.EOF) {
			return recs
		} else if err != nil {
			t.Fatal(err)
		}
		recs = append(recs, rec)
	}
}

// assertJSONEqual fails the test unless got, decoded from JSON, equals the
// JSON want.
func assertJSONEqual(t *testing.T, got any, want string) {
	t.Helper()
	var w any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	gb, _ := json.Marshal(got)
	wb, _ := json.Marshal(w)
	if !bytes.Equal(gb, wb) {
		t.Errorf("got %s\nwant %s", gb, wb)
	}
}

// Each report becomes one error record with its fields under client, by
// their JSON names, and absent optional fields left out.
func TestHandler_LogsEachReport(t *testing.T) {
	t.Parallel()
	h, logs := testHandler(allowing())
	rec := httptest.NewRecorder()

	if err := h.Handle(rec, newRequest(t, batch(t, validReport(), minimalReport()))); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Errorf("response: got %d %q, want 202 without a body", rec.Code, rec.Body)
	}

	recs := records(t, logs)
	if len(recs) != 2 {
		t.Fatalf("records: got %d, want 2: %v", len(recs), recs)
	}
	for _, r := range recs {
		if r["level"] != "ERROR" || r["msg"] != "client error" {
			t.Errorf("record: got level %v, msg %v; want ERROR, client error", r["level"], r["msg"])
		}
	}
	assertJSONEqual(t, recs[0]["client"], `{
		"kind": "server",
		"message": "Request failed with status 500",
		"stack": "Error: Request failed\n    at load (app.js:1:2)",
		"occurred_at": "2026-12-09T09:30:00.123Z",
		"route": "/library/cards/$id",
		"app_load_id": "3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f",
		"app_version": "1.0.0",
		"count": 2,
		"failed_request": {
			"status": 500,
			"code": "unexpected_error",
			"request_id": "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI"
		},
		"trail": [{
			"at": "2026-12-09T09:29:58.004Z",
			"kind": "response",
			"route": "/library/cards/$id",
			"params": {"id": "019a0000-0000-7000-8000-000000000001"},
			"method": "GET",
			"path": "/api/library/cards/{id}",
			"status": 500,
			"request_id": "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI",
			"message": "Couldn't load the card.",
			"change": "ended"
		}]
	}`)
	assertJSONEqual(t, recs[1]["client"], `{
		"kind": "uncaught",
		"message": "boom",
		"occurred_at": "2026-12-09T09:30:00Z",
		"route": "/",
		"app_load_id": "3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f",
		"app_version": "1.0.0",
		"count": 1
	}`)
}

// A report logs only the optional fields it has: an empty message or route,
// which binding can't tell from an absent one, and an empty trail are left
// out.
func TestHandler_LogsOnlyTheReportFieldsGiven(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		modify func(map[string]any)
	}{
		{"absent", func(r map[string]any) {
			delete(r, "message")
			delete(r, "route")
			delete(r, "trail")
		}},
		{"empty", func(r map[string]any) {
			r["message"] = ""
			r["route"] = ""
			r["trail"] = []any{}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, logs := testHandler(allowing())
			r := minimalReport()
			tc.modify(r)

			if err := h.Handle(httptest.NewRecorder(), newRequest(t, batch(t, r))); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			recs := records(t, logs)
			if len(recs) != 1 {
				t.Fatalf("records: got %d, want 1", len(recs))
			}
			assertJSONEqual(t, recs[0]["client"], `{
				"kind": "uncaught",
				"occurred_at": "2026-12-09T09:30:00Z",
				"app_load_id": "3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f",
				"app_version": "1.0.0",
				"count": 1
			}`)
		})
	}
}

// A trail entry logs only the fields it has, whatever its kind.
func TestHandler_LogsOnlyTheTrailFieldsGiven(t *testing.T) {
	t.Parallel()
	h, logs := testHandler(allowing())
	r := minimalReport()
	r["trail"] = []any{
		map[string]any{"at": "2026-12-09T09:29:00Z", "kind": "navigation", "route": "/library"},
		map[string]any{"at": "2026-12-09T09:29:01Z", "kind": "session", "change": "changed"},
	}

	if err := h.Handle(httptest.NewRecorder(), newRequest(t, batch(t, r))); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	recs := records(t, logs)
	if len(recs) != 1 {
		t.Fatalf("records: got %d, want 1", len(recs))
	}
	client, _ := recs[0]["client"].(map[string]any)
	assertJSONEqual(t, client["trail"], `[
		{"at": "2026-12-09T09:29:00Z", "kind": "navigation", "route": "/library"},
		{"at": "2026-12-09T09:29:01Z", "kind": "session", "change": "changed"}
	]`)
}

// The records are written with the request's context, so they carry its
// log attribute set: its request_id, and its user_id and session_id when it
// has a session (ADR 0056), never a user from the body.
func TestHandler_RecordsCarryTheRequestsAttributes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		attrs []slog.Attr
		want  map[string]any
	}{
		{
			name:  "without a session",
			attrs: []slog.Attr{slog.String("request_id", "req-1")},
			want:  map[string]any{"request_id": "req-1"},
		},
		{
			name: "with a session",
			attrs: []slog.Attr{
				slog.String("request_id", "req-2"),
				slog.String("user_id", "user-1"),
				slog.String("session_id", "session-1"),
			},
			want: map[string]any{"request_id": "req-2", "user_id": "user-1", "session_id": "session-1"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			log, err := logging.New(logging.Options{Format: logging.FormatJSON, Output: &logs})
			if err != nil {
				t.Fatal(err)
			}
			h := newHandler(log, allowing())
			ctx := logging.WithAttrSet(t.Context())
			logging.AddAttrs(ctx, tc.attrs...)
			r := newRequest(t, batch(t, minimalReport())).WithContext(ctx)

			if err := h.Handle(httptest.NewRecorder(), r); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			recs := records(t, &logs)
			if len(recs) != 1 {
				t.Fatalf("records: got %d, want 1", len(recs))
			}
			for _, key := range []string{"request_id", "user_id", "session_id"} {
				if got, want := recs[0][key], tc.want[key]; got != want {
					t.Errorf("%s: got %v, want %v", key, got, want)
				}
			}
		})
	}
}

// A request over either limit is refused with Retry-After from the limit
// that refused, before its body is read, and none of its reports is logged.
// The client's own limit is checked first, and the server-wide one only
// when it allows.
func TestHandler_OverALimit(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		limits     *fakeLimits
		retryAfter string
		checks     []string
	}{
		{
			name: "client",
			limits: &fakeLimits{
				client: fakeAnswer{allow: false, wait: 1500 * time.Millisecond},
				server: fakeAnswer{allow: false, wait: time.Minute},
			},
			retryAfter: "2",
			checks:     []string{"client"},
		},
		{
			name: "server",
			limits: &fakeLimits{
				client: fakeAnswer{allow: true},
				server: fakeAnswer{allow: false, wait: 2500 * time.Millisecond},
			},
			retryAfter: "3",
			checks:     []string{"client", "server"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h, logs := testHandler(tt.limits)
			h.bind = func(*http.Request, any) error {
				t.Fatal("the body was read")
				return nil
			}

			err := h.Handle(httptest.NewRecorder(), newRequest(t, batch(t, minimalReport())))
			se, ok := errors.AsType[*httpkit.StatusError](err)
			if !ok || se.Code != http.StatusTooManyRequests || se.Response.Code != erresp.CodeTooManyRequests {
				t.Fatalf("error: got %v, want 429 too_many_requests", err)
			}
			if got := se.Header.Get("Retry-After"); got != tt.retryAfter {
				t.Errorf("Retry-After: got %q, want %s", got, tt.retryAfter)
			}
			if got := strings.Join(tt.limits.checks, ","); got != strings.Join(tt.checks, ",") {
				t.Errorf("limit checks: got %q, want %q", tt.limits.checks, tt.checks)
			}
			if logs.Len() != 0 {
				t.Errorf("logged %s, want nothing", logs)
			}
		})
	}
}

// Each request is checked against each limit once, the client's first,
// malformed ones too, and a batch counts once whatever its number of
// reports.
func TestHandler_CountsEachRequestOnce(t *testing.T) {
	t.Parallel()
	l := allowing()
	h, _ := testHandler(l)
	reports := make([]map[string]any, domain.MaxReports)
	for i := range reports {
		reports[i] = minimalReport()
	}

	_ = h.Handle(httptest.NewRecorder(), newRequest(t, batch(t, reports...)))
	_ = h.Handle(httptest.NewRecorder(), newRequest(t, []byte(`{`)))
	if got, want := strings.Join(l.checks, ","), "client,server,client,server"; got != want {
		t.Errorf("limit checks: got %q, want %q", got, want)
	}
}

func TestHandler_BodyLimit(t *testing.T) {
	t.Parallel()
	// A report whose message fills the body past the limit; validation
	// would refuse it too, but the size is checked first.
	r := minimalReport()
	r["message"] = strings.Repeat("a", domain.MaxBodyBytes)
	body := batch(t, r)

	for _, tc := range []struct {
		name    string
		request func() *http.Request
	}{
		{"declared length", func() *http.Request { return newRequest(t, body) }},
		{"chunked", func() *http.Request {
			req := newRequest(t, nil)
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = -1
			return req
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, logs := testHandler(allowing())
			err := h.Handle(httptest.NewRecorder(), tc.request())
			if !errors.Is(err, httpkit.ErrPayloadTooLarge) {
				t.Errorf("error: got %v, want payload too large", err)
			}
			if logs.Len() != 0 {
				t.Errorf("logged %s, want nothing", logs)
			}
		})
	}
}

// A body of exactly the limit is read.
func TestHandler_BodyAtTheLimit(t *testing.T) {
	t.Parallel()
	h, _ := testHandler(allowing())
	body := batch(t, minimalReport())
	// White space after the JSON value pads the body to the limit.
	body = append(body, bytes.Repeat([]byte(" "), domain.MaxBodyBytes-len(body))...)

	if err := h.Handle(httptest.NewRecorder(), newRequest(t, body)); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestHandler_BindErrors(t *testing.T) {
	t.Parallel()
	withField := func(m map[string]any, k string) map[string]any { m[k] = "x"; return m }
	for _, tc := range []struct {
		name string
		body func() []byte
	}{
		{"unknown top-level field", func() []byte {
			return []byte(`{"reports":[],"user_id":"someone"}`)
		}},
		{"unknown report field", func() []byte {
			return batch(t, withField(minimalReport(), "user_id"))
		}},
		{"unknown failed request field", func() []byte {
			r := validReport()
			withField(r["failed_request"].(map[string]any), "body")
			return batch(t, r)
		}},
		{"unknown trail entry field", func() []byte {
			r := minimalReport()
			r["trail"] = []any{withField(validEntry(), "value")}
			return batch(t, r)
		}},
		{"timestamp not RFC 3339", func() []byte {
			r := minimalReport()
			r["occurred_at"] = "09/12/2026"
			return batch(t, r)
		}},
		{"param not a string", func() []byte {
			r := minimalReport()
			e := validEntry()
			e["params"] = map[string]any{"id": 1}
			r["trail"] = []any{e}
			return batch(t, r)
		}},
		{"trailing data", func() []byte {
			return append(batch(t, minimalReport()), []byte(` {}`)...)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, logs := testHandler(allowing())
			err := h.Handle(httptest.NewRecorder(), newRequest(t, tc.body()))
			se, ok := errors.AsType[*httpkit.StatusError](err)
			if !ok || se.Code != http.StatusBadRequest || se.Response.Code != erresp.CodeBinding {
				t.Errorf("error: got %v, want 400 bind_error", err)
			}
			if logs.Len() != 0 {
				t.Errorf("logged %s, want nothing", logs)
			}
		})
	}
}

func TestHandler_UnsupportedMediaType(t *testing.T) {
	t.Parallel()
	h, _ := testHandler(allowing())
	r := newRequest(t, batch(t, minimalReport()))
	r.Header.Set("Content-Type", "text/plain")

	if err := h.Handle(httptest.NewRecorder(), r); !errors.Is(err, httpkit.ErrUnsupportedMediaType) {
		t.Errorf("error: got %v, want unsupported media type", err)
	}
}

// fieldCase modifies a valid report: within its limit, the batch is
// accepted; past it, refused with code for field.
type fieldCase struct {
	name   string
	modify func(r map[string]any)
	field  string // empty when the batch is valid
	code   string
}

// set returns a modification that sets key of the report to val.
func set(key string, val any) func(map[string]any) {
	return func(r map[string]any) { r[key] = val }
}

// unset returns a modification that removes key from the report.
func unset(key string) func(map[string]any) {
	return func(r map[string]any) { delete(r, key) }
}

// setFailed returns a modification that sets key of the failed request.
func setFailed(key string, val any) func(map[string]any) {
	return func(r map[string]any) { r["failed_request"].(map[string]any)[key] = val }
}

// unsetFailed returns a modification that removes key from the failed
// request.
func unsetFailed(key string) func(map[string]any) {
	return func(r map[string]any) { delete(r["failed_request"].(map[string]any), key) }
}

// setEntry returns a modification that sets key of the trail's only entry.
func setEntry(key string, val any) func(map[string]any) {
	return func(r map[string]any) { r["trail"].([]any)[0].(map[string]any)[key] = val }
}

// unsetEntry returns a modification that removes key from the trail's only
// entry.
func unsetEntry(key string) func(map[string]any) {
	return func(r map[string]any) { delete(r["trail"].([]any)[0].(map[string]any), key) }
}

// params returns n params of values val.
func params(n int, val string) map[string]any {
	m := map[string]any{}
	for i := range n {
		m["p"+strings.Repeat("x", i)] = val
	}
	return m
}

// entries returns n valid trail entries.
func entries(n int) []any {
	es := make([]any, n)
	for i := range es {
		es[i] = validEntry()
	}
	return es
}

// Every limit in the spec is enforced at its boundary: the value at the
// limit passes and the next one is refused, naming the field by its path.
// Lengths count runes, so the multibyte é counts once.
func TestHandler_FieldLimits(t *testing.T) {
	t.Parallel()
	const (
		reportField = "reports[0]."
		entryField  = "reports[0].trail[0]."
	)
	long := func(n int) string { return strings.Repeat("é", n) }
	rid := func(n int) string { return strings.Repeat("a", n) }

	for _, tc := range []fieldCase{
		{"every field", nil, "", ""},
		{"kind unknown", set("kind", "fatal"), reportField + "kind", validator.CodeInvalidFormat},
		{"kind missing", unset("kind"), reportField + "kind", validator.CodeInvalidFormat},
		{"message missing", unset("message"), "", ""},
		{"message empty", set("message", ""), "", ""},
		{"message at max", set("message", long(1000)), "", ""},
		{"message over max", set("message", long(1001)), reportField + "message", validator.CodeMaxLength},
		{"stack absent", unset("stack"), "", ""},
		{"stack at max", set("stack", long(10000)), "", ""},
		{"stack over max", set("stack", long(10001)), reportField + "stack", validator.CodeMaxLength},
		{"occurred_at missing", unset("occurred_at"), reportField + "occurred_at", validator.CodeRequired},
		{"occurred_at with an offset", set("occurred_at", "2026-12-09T10:30:00+01:00"), "", ""},
		{"route missing", unset("route"), "", ""},
		{"route at max", set("route", long(200)), "", ""},
		{"route over max", set("route", long(201)), reportField + "route", validator.CodeMaxLength},
		{"app_load_id another version", set("app_load_id", "019a0000-0000-7000-8000-000000000001"), "", ""},
		{"app_load_id uppercase", set("app_load_id", "3F2C8A4E-1B7D-4C2E-9A6F-0D5E7B8C9A1F"), reportField + "app_load_id", validator.CodeInvalidFormat},
		{"app_load_id without hyphens", set("app_load_id", "3f2c8a4e1b7d4c2e9a6f0d5e7b8c9a1f"), reportField + "app_load_id", validator.CodeInvalidFormat},
		{"app_load_id missing", unset("app_load_id"), reportField + "app_load_id", validator.CodeInvalidFormat},
		{"app_version missing", unset("app_version"), reportField + "app_version", validator.CodeRequired},
		{"app_version at min", set("app_version", "1"), "", ""},
		{"app_version at max", set("app_version", long(64)), "", ""},
		{"app_version over max", set("app_version", long(65)), reportField + "app_version", validator.CodeMaxLength},
		{"count missing", unset("count"), reportField + "count", validator.CodeOutOfRange},
		{"count under min", set("count", 0), reportField + "count", validator.CodeOutOfRange},
		{"count at min", set("count", 1), "", ""},
		{"count at max", set("count", 1000), "", ""},
		{"count over max", set("count", 1001), reportField + "count", validator.CodeOutOfRange},
		{"failed_request absent", unset("failed_request"), "", ""},
		{"failed_request status missing", unsetFailed("status"), reportField + "failed_request.status", validator.CodeOutOfRange},
		{"failed_request status null", setFailed("status", nil), reportField + "failed_request.status", validator.CodeOutOfRange},
		{"failed_request status under min", setFailed("status", 99), reportField + "failed_request.status", validator.CodeOutOfRange},
		{"failed_request status at min", setFailed("status", 100), "", ""},
		{"failed_request status at max", setFailed("status", 599), "", ""},
		{"failed_request status over max", setFailed("status", 600), reportField + "failed_request.status", validator.CodeOutOfRange},
		{"failed_request code at max", setFailed("code", long(64)), "", ""},
		{"failed_request code over max", setFailed("code", long(65)), reportField + "failed_request.code", validator.CodeMaxLength},
		{"failed_request request_id missing", unsetFailed("request_id"), "", ""},
		{"failed_request request_id empty", setFailed("request_id", ""), "", ""},
		{"failed_request request_id at max", setFailed("request_id", rid(128)), "", ""},
		{"failed_request request_id over max", setFailed("request_id", rid(129)), reportField + "failed_request.request_id", validator.CodeInvalidFormat},
		{"failed_request request_id invalid character", setFailed("request_id", "a/b"), reportField + "failed_request.request_id", validator.CodeInvalidFormat},
		{"trail missing", unset("trail"), "", ""},
		{"trail at max", set("trail", entries(30)), "", ""},
		{"trail over max", set("trail", entries(31)), reportField + "trail", validator.CodeMaxLength},
		{"trail at missing", unsetEntry("at"), entryField + "at", validator.CodeRequired},
		{"trail kind unknown", setEntry("kind", "click"), entryField + "kind", validator.CodeInvalidFormat},
		{"trail kind missing", unsetEntry("kind"), entryField + "kind", validator.CodeInvalidFormat},
		{"trail route at max", setEntry("route", long(200)), "", ""},
		{"trail route over max", setEntry("route", long(201)), entryField + "route", validator.CodeMaxLength},
		{"trail params at max", setEntry("params", params(10, long(200))), "", ""},
		{"trail params over max", setEntry("params", params(11, "x")), entryField + "params", validator.CodeMaxLength},
		{"trail param over max", setEntry("params", map[string]any{"id": long(201)}), entryField + "params.id", validator.CodeMaxLength},
		{"trail param key at max", setEntry("params", map[string]any{"k" + strings.Repeat("_", 63): "x"}), "", ""},
		{"trail param key splat", setEntry("params", map[string]any{"_splat": "a/b"}), "", ""},
		// A key that fails is reported on params, and its value isn't
		// checked: the value over its limit adds no second error.
		{"trail param key over max", setEntry("params", map[string]any{"k" + strings.Repeat("_", 64): long(201)}), entryField + "params", validator.CodeMaxLength},
		{"trail param key invalid character", setEntry("params", map[string]any{"card-id": long(201)}), entryField + "params", validator.CodeInvalidFormat},
		{"trail param key leading digit", setEntry("params", map[string]any{"1id": long(201)}), entryField + "params", validator.CodeInvalidFormat},
		{"trail param key non-ASCII letter", setEntry("params", map[string]any{"clé": long(201)}), entryField + "params", validator.CodeInvalidFormat},
		{"trail param key empty", setEntry("params", map[string]any{"": long(201)}), entryField + "params", validator.CodeInvalidFormat},
		// Only the first key that fails is reported.
		{"trail param keys invalid", setEntry("params", map[string]any{"1a": "x", "2b": "y", "3c": "z"}), entryField + "params", validator.CodeInvalidFormat},
		{"trail method at max", setEntry("method", long(16)), "", ""},
		{"trail method over max", setEntry("method", long(17)), entryField + "method", validator.CodeMaxLength},
		{"trail path at max", setEntry("path", long(200)), "", ""},
		{"trail path over max", setEntry("path", long(201)), entryField + "path", validator.CodeMaxLength},
		{"trail status absent", unsetEntry("status"), "", ""},
		{"trail status zero", setEntry("status", 0), entryField + "status", validator.CodeOutOfRange},
		{"trail status under min", setEntry("status", 99), entryField + "status", validator.CodeOutOfRange},
		{"trail status at min", setEntry("status", 100), "", ""},
		{"trail status at max", setEntry("status", 599), "", ""},
		{"trail status over max", setEntry("status", 600), entryField + "status", validator.CodeOutOfRange},
		{"trail request_id empty", setEntry("request_id", ""), "", ""},
		{"trail request_id at max", setEntry("request_id", rid(128)), "", ""},
		{"trail request_id over max", setEntry("request_id", rid(129)), entryField + "request_id", validator.CodeInvalidFormat},
		{"trail request_id invalid character", setEntry("request_id", "a b"), entryField + "request_id", validator.CodeInvalidFormat},
		{"trail message at max", setEntry("message", long(300)), "", ""},
		{"trail message over max", setEntry("message", long(301)), entryField + "message", validator.CodeMaxLength},
		{"trail change unknown", setEntry("change", "renewed"), entryField + "change", validator.CodeInvalidFormat},
		{"trail change empty", setEntry("change", ""), entryField + "change", validator.CodeInvalidFormat},
		{"trail change absent", unsetEntry("change"), "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := validReport()
			if tc.modify != nil {
				tc.modify(r)
			}
			assertFieldResult(t, batch(t, r), tc.field, tc.code)
		})
	}
}

// Every kind of report, trail entry and session change is accepted.
func TestHandler_EnumValues(t *testing.T) {
	t.Parallel()
	for _, kind := range domain.ReportKinds {
		r := validReport()
		r["kind"] = kind
		assertFieldResult(t, batch(t, r), "", "")
	}
	for _, kind := range domain.TrailKinds {
		r := validReport()
		setEntry("kind", kind)(r)
		assertFieldResult(t, batch(t, r), "", "")
	}
	for _, change := range domain.SessionChanges {
		r := validReport()
		setEntry("change", change)(r)
		assertFieldResult(t, batch(t, r), "", "")
	}
}

// A batch has 1 to 10 reports, and each report is checked, named by its
// index.
func TestHandler_BatchSize(t *testing.T) {
	t.Parallel()
	of := func(n int) []map[string]any {
		rs := make([]map[string]any, n)
		for i := range rs {
			rs[i] = minimalReport()
		}
		return rs
	}
	invalidSecond := of(2)
	invalidSecond[1]["count"] = 0

	for _, tc := range []struct {
		name, body  string
		field, code string
	}{
		{"empty", string(batch(t)), "reports", validator.CodeMinLength},
		{"missing", `{}`, "reports", validator.CodeMinLength},
		{"empty body", ``, "reports", validator.CodeMinLength},
		{"one", string(batch(t, of(1)...)), "", ""},
		{"ten", string(batch(t, of(10)...)), "", ""},
		{"eleven", string(batch(t, of(11)...)), "reports", validator.CodeMaxLength},
		{"second invalid", string(batch(t, invalidSecond...)), "reports[1].count", validator.CodeOutOfRange},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertFieldResult(t, []byte(tc.body), tc.field, tc.code)
		})
	}
}

// A body of thousands of empty reports, each of which would fail several
// checks, is refused for its count alone, without checking any report.
func TestHandler_ManyReports(t *testing.T) {
	t.Parallel()
	body := []byte(`{"reports":[` + strings.Repeat(`{},`, 20_999) + `{}]}`)
	if len(body) > domain.MaxBodyBytes {
		t.Fatalf("body: got %d bytes, want at most %d", len(body), domain.MaxBodyBytes)
	}
	assertFieldResult(t, body, "reports", validator.CodeMaxLength)
}

// A trail entry's errors come in the order of its fields, params in its
// place after route, as for every object in the request.
func TestHandler_TrailEntryFieldOrder(t *testing.T) {
	t.Parallel()
	r := validReport()
	setEntry("route", strings.Repeat("a", 201))(r)
	setEntry("params", map[string]any{"id": strings.Repeat("a", 201)})(r)
	setEntry("method", strings.Repeat("a", 17))(r)
	setEntry("message", strings.Repeat("a", 301))(r)

	h, _ := testHandler(allowing())
	err := h.Handle(httptest.NewRecorder(), newRequest(t, batch(t, r)))
	se, ok := errors.AsType[*httpkit.StatusError](err)
	if !ok || se.Code != http.StatusBadRequest {
		t.Fatalf("error: got %v, want 400 validation_error", err)
	}
	var got []string
	for _, fe := range se.Response.Errors {
		got = append(got, fe.Field)
	}
	const entry = "reports[0].trail[0]."
	want := []string{entry + "route", entry + "params.id", entry + "method", entry + "message"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("field errors:\ngot  %q\nwant %q", got, want)
	}
}

// Validation stops at validator.DefaultMaxErrors: reports full of invalid
// fields and trail entries answer exactly that many errors, the first in
// the order of the request's fields. They all come from the first report,
// whose 63 errors fill the limit partway through its trail, at the at of
// entry 23; no later field is reported, and no later report is checked.
func TestHandler_ErrorLimit(t *testing.T) {
	t.Parallel()
	reports := make([]map[string]any, domain.MaxReports)
	for i := range reports {
		r := minimalReport()
		r["kind"] = "fatal"
		r["count"] = 0
		r["failed_request"] = map[string]any{"status": 0}
		trail := make([]any, domain.MaxTrailEntries)
		for j := range trail {
			trail[j] = map[string]any{} // no at, no kind
		}
		r["trail"] = trail
		reports[i] = r
	}

	want := []string{"reports[0].kind", "reports[0].count", "reports[0].failed_request.status"}
	for j := 0; len(want) < validator.DefaultMaxErrors; j++ {
		entry := fmt.Sprintf("reports[0].trail[%d].", j)
		want = append(want, entry+"at", entry+"kind")
	}
	want = want[:validator.DefaultMaxErrors]
	if last := want[len(want)-1]; last != "reports[0].trail[23].at" {
		t.Fatalf("test setup: the last error is %s, want reports[0].trail[23].at", last)
	}

	body := batch(t, reports...)
	h, logs := testHandler(allowing())
	err := h.Handle(httptest.NewRecorder(), newRequest(t, body))
	se, ok := errors.AsType[*httpkit.StatusError](err)
	if !ok || se.Code != http.StatusBadRequest || se.Response.Code != erresp.CodeValidation {
		t.Fatalf("error: got %v, want 400 validation_error", err)
	}
	got := make([]string, len(se.Response.Errors))
	for i, fe := range se.Response.Errors {
		got[i] = fe.Field
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("field errors:\ngot  %q\nwant %q", got, want)
	}
	if logs.Len() != 0 {
		t.Errorf("logged %s, want nothing", logs)
	}

	// Only the first report is checked: the limit is reached within it.
	// Exactly 50 checks fail, and none runs after the 50th, not even the
	// kind of the entry whose at reached the limit.
	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	var checked []string
	var failed int
	var last error
	_ = validateReports(req.Reports, func(field string, rep report) validator.Rule {
		checked = append(checked, field)
		rule := validateReport(field, rep)
		return func(yield func(error) bool) {
			for err := range rule {
				last = err
				if err != nil {
					failed++
				}
				if !yield(err) {
					return
				}
			}
		}
	})
	if len(checked) != 1 || checked[0] != "reports[0]" {
		t.Errorf("checked %q, want [reports[0]]", checked)
	}
	if failed != validator.DefaultMaxErrors {
		t.Errorf("failed checks: got %d, want %d", failed, validator.DefaultMaxErrors)
	}
	if last == nil {
		t.Error("a check ran after the one that reached the limit")
	}
}

// assertFieldResult sends body and fails the test unless it is accepted,
// when field is empty, or refused with only code for field, and nothing is
// logged.
func assertFieldResult(t *testing.T, body []byte, field, code string) {
	t.Helper()
	h, logs := testHandler(allowing())
	rec := httptest.NewRecorder()
	err := h.Handle(rec, newRequest(t, body))
	if field == "" {
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if rec.Code != http.StatusAccepted {
			t.Errorf("status: got %d, want 202", rec.Code)
		}
		return
	}
	se, ok := errors.AsType[*httpkit.StatusError](err)
	if !ok || se.Code != http.StatusBadRequest || se.Response.Code != erresp.CodeValidation {
		t.Fatalf("error: got %v, want 400 validation_error", err)
	}
	if len(se.Response.Errors) != 1 ||
		se.Response.Errors[0].Field != field || se.Response.Errors[0].Code != code {
		var got []string
		for _, fe := range se.Response.Errors {
			got = append(got, fe.Field+": "+fe.Code)
		}
		t.Errorf("field errors: got %q, want [%s: %s]", got, field, code)
	}
	if logs.Len() != 0 {
		t.Errorf("logged %s, want nothing", logs)
	}
}
