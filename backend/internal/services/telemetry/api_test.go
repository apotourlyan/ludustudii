//go:build integration

package telemetry_test

import (
	"bytes"
	"database/sql"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/pipeline"
	"github.com/apotourlyan/ludustudii/internal/infra/logging"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/apitest"
)

const path = "/api/client-errors"

// syncBuffer guards a bytes.Buffer, since the server goroutine writes logs
// while the test goroutine may read them.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// records returns the JSON records written so far.
func (b *syncBuffer) records(t *testing.T) []map[string]any {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	var recs []map[string]any
	for line := range strings.Lines(b.buf.String()) {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		recs = append(recs, rec)
	}
	return recs
}

// clientErrors returns the records of client errors written so far.
func (b *syncBuffer) clientErrors(t *testing.T) []map[string]any {
	t.Helper()
	var recs []map[string]any
	for _, rec := range b.records(t) {
		if rec["msg"] == "client error" {
			recs = append(recs, rec)
		}
	}
	return recs
}

// newServer serves the API surface alone on a new database, through the
// request pipeline, with the telemetry service built from
// apitest.TelemetryConfig, changed by modify unless it's nil, and every
// record, reports and request summaries alike, written as JSON to the
// returned buffer.
func newServer(t *testing.T, modify func(*telemetry.Config)) (*httptest.Server, *syncBuffer) {
	t.Helper()
	return newServerOn(t, testkit.NewDB(t), modify)
}

// newServerOn is newServer on db, for a test that reads the database.
func newServerOn(t *testing.T, db *sql.DB, modify func(*telemetry.Config)) (*httptest.Server, *syncBuffer) {
	t.Helper()
	logs := &syncBuffer{}
	log, err := logging.New(logging.Config{Format: logging.FormatJSON, Output: logs})
	if err != nil {
		t.Fatal(err)
	}
	cfg := apitest.TelemetryConfig()
	if modify != nil {
		modify(&cfg)
	}
	tel, err := telemetry.New(log, cfg)
	if err != nil {
		t.Fatal(err)
	}
	onError := pipeline.ErrorHandler(log)
	srv := httptest.NewServer(pipeline.New(log, onError, apitest.NewWith(t, db, onError, apitest.Services{Telemetry: tel})))
	t.Cleanup(srv.Close)
	return srv, logs
}

// report is a valid report with only the required fields and message msg.
func report(msg string) string {
	return reportOf("uncaught", msg)
}

// reportOf is report, of this kind.
func reportOf(kind, msg string) string {
	return `{"kind":` + jsonString(kind) + `,"message":` + jsonString(msg) + `,` +
		`"occurred_at":"2026-12-09T09:30:00Z","route":"/library",` +
		`"app_load_id":"3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f",` +
		`"app_version":"1.0.0","count":1,"trail":[]}`
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func send(t *testing.T, srv *httptest.Server, body string, opts ...func(*testkit.DoOpts)) testkit.Response {
	t.Helper()
	o := testkit.DoOpts{Method: http.MethodPost, Path: path, ContentType: "application/json", Body: body}
	for _, opt := range opts {
		opt(&o)
	}
	return testkit.Do(t, srv, o)
}

func withCookie(c *http.Cookie) func(*testkit.DoOpts) {
	return func(o *testkit.DoOpts) { o.Cookies = append(o.Cookies, c) }
}

// A request without a session is accepted, and its reports are logged
// with its request ID and no user or session.
func TestClientErrors_WithoutASession(t *testing.T) {
	t.Parallel()
	srv, logs := newServer(t, nil)

	resp := send(t, srv, `{"reports":[`+report("first")+`,`+report("second")+`]}`)
	testkit.AssertStatus(t, resp, http.StatusAccepted)
	if len(resp.Body) != 0 {
		t.Errorf("body: got %q, want none", resp.Body)
	}

	recs := logs.clientErrors(t)
	if len(recs) != 2 {
		t.Fatalf("client error records: got %d, want 2", len(recs))
	}
	for i, msg := range []string{"first", "second"} {
		rec := recs[i]
		if client, _ := rec["client"].(map[string]any); client["message"] != msg {
			t.Errorf("record %d message: got %v, want %s", i, client["message"], msg)
		}
		if rec["level"] != "ERROR" || rec["request_id"] != resp.Header.Get("X-Request-Id") {
			t.Errorf("record %d: got level %v, request_id %v; want ERROR, %s",
				i, rec["level"], rec["request_id"], resp.Header.Get("X-Request-Id"))
		}
		for _, key := range []string{"user_id", "session_id"} {
			if v, ok := rec[key]; ok {
				t.Errorf("record %d %s: got %v, want none", i, key, v)
			}
		}
	}
}

// Every kind the spec lists is accepted, and logged as sent.
func TestClientErrors_EveryKind(t *testing.T) {
	t.Parallel()
	srv, logs := newServer(t, nil)
	kinds := []string{"uncaught", "rejection", "route", "server", "contract", "query", "mutation"}
	reports := make([]string, len(kinds))
	for i, kind := range kinds {
		reports[i] = reportOf(kind, kind+" failure")
	}

	resp := send(t, srv, `{"reports":[`+strings.Join(reports, ",")+`]}`)
	testkit.AssertStatus(t, resp, http.StatusAccepted)

	recs := logs.clientErrors(t)
	if len(recs) != len(kinds) {
		t.Fatalf("client error records: got %d, want %d", len(recs), len(kinds))
	}
	for i, kind := range kinds {
		if client, _ := recs[i]["client"].(map[string]any); client["kind"] != kind {
			t.Errorf("record %d kind: got %v, want %s", i, client["kind"], kind)
		}
	}
}

// A request with a session is accepted, and its reports are logged with
// the session's user and ID.
func TestClientErrors_WithASession(t *testing.T) {
	t.Parallel()
	srv, logs := newServer(t, nil)
	user := apitest.NewUser(t, srv)
	current := testkit.Do(t, srv, testkit.DoOpts{
		Method: http.MethodGet, Path: "/api/sessions/current", Cookies: []*http.Cookie{user.Cookie},
	})
	testkit.AssertStatus(t, current, http.StatusOK)
	var session struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(current.Body, &session); err != nil {
		t.Fatal(err)
	}

	resp := send(t, srv, `{"reports":[`+report("boom")+`]}`, withCookie(user.Cookie))
	testkit.AssertStatus(t, resp, http.StatusAccepted)

	recs := logs.clientErrors(t)
	if len(recs) != 1 {
		t.Fatalf("client error records: got %d, want 1", len(recs))
	}
	if recs[0]["user_id"] != user.ID || recs[0]["session_id"] != session.ID {
		t.Errorf("record: got user_id %v, session_id %v; want %s, %s",
			recs[0]["user_id"], recs[0]["session_id"], user.ID, session.ID)
	}
}

// A report resolves its session without recording its use, so a tab
// reporting failures on its own doesn't keep an idle session alive (ADR
// 0060). A route that requires the session records it, which shows the use
// was due.
func TestClientErrors_KeepsSessionIdle(t *testing.T) {
	t.Parallel()
	db := testkit.NewDB(t)
	srv, logs := newServerOn(t, db, nil)
	user := apitest.NewUser(t, srv)
	// The identity service owns the table; the test reads it directly
	// because the API doesn't expose last_seen_at.
	lastSeenAt := func() time.Time {
		t.Helper()
		var at time.Time
		if err := db.QueryRowContext(t.Context(),
			`SELECT last_seen_at FROM sessions WHERE user_id = $1`, user.ID,
		).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	// Last used two minutes ago, so a use would be recorded.
	if _, err := db.ExecContext(t.Context(), `
		UPDATE sessions
		SET last_seen_at = last_seen_at - interval '2 minutes', created_at = created_at - interval '2 minutes'
		WHERE user_id = $1`, user.ID,
	); err != nil {
		t.Fatal(err)
	}
	before := lastSeenAt()

	testkit.AssertStatus(t, send(t, srv, `{"reports":[`+report("boom")+`]}`, withCookie(user.Cookie)), http.StatusAccepted)
	if recs := logs.clientErrors(t); len(recs) != 1 || recs[0]["user_id"] != user.ID {
		t.Fatalf("client error records: got %v, want one with user_id %s", recs, user.ID)
	}
	if got := lastSeenAt(); !got.Equal(before) {
		t.Errorf("last_seen_at after a report: got %v, want it unchanged at %v", got, before)
	}

	testkit.AssertStatus(t, testkit.Do(t, srv, testkit.DoOpts{
		Method: http.MethodGet, Path: "/api/sessions/current", Cookies: []*http.Cookie{user.Cookie},
	}), http.StatusOK)
	if got := lastSeenAt(); !got.After(before) {
		t.Errorf("last_seen_at after a protected request: got %v, want it after %v", got, before)
	}
}

// The route's body limit is 64 KiB, below the server-wide 1 MiB, whether
// the length is declared or found while reading, and a body of exactly the
// limit is read.
func TestClientErrors_BodyLimit(t *testing.T) {
	t.Parallel()
	srv, logs := newServer(t, nil)
	over := `{"reports":[` + report(strings.Repeat("a", 64<<10)) + `]}`
	// White space after the JSON value pads the body to the limit.
	at := `{"reports":[` + report("boom") + `]}`
	at += strings.Repeat(" ", 64<<10-len(at))

	for _, chunked := range []bool{false, true} {
		chunk := func(o *testkit.DoOpts) { o.Chunked = chunked }
		resp := send(t, srv, over, chunk)
		testkit.AssertStatus(t, resp, http.StatusRequestEntityTooLarge)
		testkit.AssertJSON(t, resp.Body, `{"code":"payload_too_large"}`)
		testkit.AssertStatus(t, send(t, srv, at, chunk), http.StatusAccepted)
	}
	if recs := logs.clientErrors(t); len(recs) != 2 {
		t.Errorf("client error records: got %d, want 2, one per body at the limit", len(recs))
	}
}

// Like every unsafe request, a report from another origin is refused.
func TestClientErrors_CrossOrigin(t *testing.T) {
	t.Parallel()
	srv, logs := newServer(t, nil)

	resp := send(t, srv, `{"reports":[`+report("boom")+`]}`, func(o *testkit.DoOpts) {
		o.Headers = http.Header{"Sec-Fetch-Site": {"cross-site"}}
	})
	testkit.AssertStatus(t, resp, http.StatusForbidden)
	testkit.AssertJSON(t, resp.Body, `{"code":"cross_origin_request"}`)
	if recs := logs.clientErrors(t); len(recs) != 0 {
		t.Errorf("client error records: got %d, want none", len(recs))
	}
}

// Past its limit, a client gets 429 with Retry-After, and its reports
// aren't logged; a logged-in user from the same address has a budget of
// their own.
func TestClientErrors_RateLimited(t *testing.T) {
	t.Parallel()
	srv, logs := newServer(t, func(cfg *telemetry.Config) {
		cfg.ClientErrorsIPLimit = ratelimit.Limit{Count: 1, Per: time.Hour}
		cfg.ClientErrorsUserLimit = ratelimit.Limit{Count: 1, Per: time.Hour}
	})
	user := apitest.NewUser(t, srv)
	body := `{"reports":[` + report("boom") + `]}`

	testkit.AssertStatus(t, send(t, srv, body), http.StatusAccepted)
	resp := send(t, srv, body)
	testkit.AssertStatus(t, resp, http.StatusTooManyRequests)
	testkit.AssertJSON(t, resp.Body, `{"code":"too_many_requests"}`)
	assertRetryAfter(t, resp, 3600)

	testkit.AssertStatus(t, send(t, srv, body, withCookie(user.Cookie)), http.StatusAccepted)
	testkit.AssertStatus(t, send(t, srv, body, withCookie(user.Cookie)), http.StatusTooManyRequests)

	if recs := logs.clientErrors(t); len(recs) != 2 {
		t.Errorf("client error records: got %d, want 2", len(recs))
	}
}

// Past the server-wide limit, any client gets 429 with Retry-After, and the
// limit logs one warning as it starts refusing, about the server rather
// than the request that tripped it, so without its request ID.
func TestClientErrors_ServerWideLimit(t *testing.T) {
	t.Parallel()
	srv, logs := newServer(t, func(cfg *telemetry.Config) {
		cfg.ClientErrorsServerLimit = ratelimit.Limit{Count: 2, Per: time.Hour}
	})
	user := apitest.NewUser(t, srv)
	body := `{"reports":[` + report("boom") + `]}`

	testkit.AssertStatus(t, send(t, srv, body), http.StatusAccepted)
	testkit.AssertStatus(t, send(t, srv, body, withCookie(user.Cookie)), http.StatusAccepted)
	for _, opts := range [][]func(*testkit.DoOpts){nil, {withCookie(user.Cookie)}} {
		resp := send(t, srv, body, opts...)
		testkit.AssertStatus(t, resp, http.StatusTooManyRequests)
		testkit.AssertJSON(t, resp.Body, `{"code":"too_many_requests"}`)
		assertRetryAfter(t, resp, 1800)
	}

	var warnings []map[string]any
	for _, rec := range logs.records(t) {
		if rec["msg"] == "Client error reports refused by the server-wide limit" {
			warnings = append(warnings, rec)
		}
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings: got %d, want 1", len(warnings))
	}
	if warnings[0]["level"] != "WARN" || warnings[0]["request_id"] != nil {
		t.Errorf("warning: got %v, want WARN without a request_id", warnings[0])
	}
	if recs := logs.clientErrors(t); len(recs) != 2 {
		t.Errorf("client error records: got %d, want 2", len(recs))
	}
}

// assertRetryAfter checks that resp's Retry-After is want seconds, or up to
// a minute less: the limits run on the real clock, so on a slow run the
// wait has shrunk by the time the request is refused. The window still
// tells the limits in these tests apart.
func assertRetryAfter(t *testing.T, resp testkit.Response, want int) {
	t.Helper()
	got, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil || got > want || got <= want-60 {
		t.Errorf("Retry-After: got %q, want %d to %d seconds", resp.Header.Get("Retry-After"), want-59, want)
	}
}
