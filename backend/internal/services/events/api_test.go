//go:build integration

package events_test

import (
	"database/sql"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/pipeline"
	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/apitest"
	"github.com/apotourlyan/ludustudii/internal/testkit/identitytest"
)

const path = "/api/events"

// newServer serves the API surface alone on a new database, and returns it
// and the database.
func newServer(t *testing.T) (*httptest.Server, *sql.DB) {
	t.Helper()
	return newServerWith(t, apitest.Services{})
}

// newDispatcher returns a dispatcher for a test that builds the events
// service itself, which apitest.Services then carries.
func newDispatcher() *dispatch.Dispatcher {
	return dispatch.New(slog.New(slog.DiscardHandler))
}

// newServerWith serves the API surface alone, with the services of s, on a
// new database, and returns it and the database.
func newServerWith(t *testing.T, s apitest.Services) (*httptest.Server, *sql.DB) {
	t.Helper()
	db := testkit.NewDB(t)
	log := slog.New(slog.DiscardHandler)
	onError := pipeline.ErrorHandler(log)
	srv := httptest.NewServer(pipeline.New(log, onError, apitest.NewWith(t, db, onError, s)))
	t.Cleanup(srv.Close)
	return srv, db
}

// newLimitedServer serves the API surface alone with limits of server
// streams for the whole server and perUser per user.
func newLimitedServer(t *testing.T, server, perUser int) *httptest.Server {
	t.Helper()
	cfg := apitest.EventsConfig()
	cfg.StreamLimit = server
	cfg.StreamLimitPerUser = perUser
	d := newDispatcher()
	srv, _ := newServerWith(t, apitest.Services{Dispatcher: d, Events: apitest.Events(t, d.Asker(), cfg)})
	return srv
}

// head sends u's HEAD of the stream, which holds a place while it runs and
// ends at once, and returns its status.
func head(t *testing.T, srv *httptest.Server, u apitest.User) int {
	t.Helper()
	return testkit.Do(t, srv, testkit.DoOpts{
		Method: http.MethodHead, Path: path, Cookies: []*http.Cookie{u.Cookie},
	}).StatusCode
}

// openRaw opens u's event stream on srv, and returns it from its first
// event.
func openRaw(t *testing.T, srv *httptest.Server, u apitest.User) *testkit.Stream {
	t.Helper()
	return testkit.OpenStream(t, srv, testkit.DoOpts{
		Method: http.MethodGet, Path: path, Cookies: []*http.Cookie{u.Cookie},
	})
}

// open opens u's event stream on srv, and reads the heartbeat it starts with
// and the latest change's number, published as it opens. No change is made
// meanwhile, so that's the next event.
func open(t *testing.T, srv *httptest.Server, u apitest.User) *testkit.Stream {
	t.Helper()
	s := openRaw(t, srv, u)
	if e := s.Next(t); e.Name != "heartbeat" {
		t.Fatalf("first event: got %s %s, want the heartbeat", e.Name, e.Data)
	}
	if e := s.Next(t); e.Name != "card.latest_change" {
		t.Fatalf("second event: got %s %s, want card.latest_change", e.Name, e.Data)
	}
	return s
}

// next returns s's next event but for card.latest_change, which the user's
// streams get each time another one opens.
func next(t *testing.T, s *testkit.Stream) testkit.Event {
	t.Helper()
	for {
		if e := s.Next(t); e.Name != "card.latest_change" {
			return e
		}
	}
}

// createCard creates a card titled title as u, and returns its ID.
func createCard(t *testing.T, srv *httptest.Server, u apitest.User, title string) string {
	t.Helper()
	resp := testkit.Do(t, srv, testkit.DoOpts{
		Method: http.MethodPost, Path: "/api/library/cards", ContentType: "application/json",
		Body: `{"title":"` + title + `","description":"Description"}`, Cookies: []*http.Cookie{u.Cookie},
	})
	testkit.AssertStatus(t, resp, http.StatusCreated)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Body, &created); err != nil {
		t.Fatal(err)
	}
	return created.ID
}

// changeCard sends method, PUT or DELETE, to u's card id, and returns the
// response's status.
func changeCard(t *testing.T, srv *httptest.Server, u apitest.User, method, id string) int {
	t.Helper()
	o := testkit.DoOpts{Method: method, Path: "/api/library/cards/" + id, Cookies: []*http.Cookie{u.Cookie}}
	if method == http.MethodPut {
		o.ContentType = "application/json"
		o.Body = `{"title":"Updated","description":"Updated description"}`
	}
	return testkit.Do(t, srv, o).StatusCode
}

// getCard returns u's card id as its GET returns it.
func getCard(t *testing.T, srv *httptest.Server, u apitest.User, id string) []byte {
	t.Helper()
	resp := testkit.Do(t, srv, testkit.DoOpts{
		Method: http.MethodGet, Path: "/api/library/cards/" + id, Cookies: []*http.Cookie{u.Cookie},
	})
	testkit.AssertStatus(t, resp, http.StatusOK)
	return resp.Body
}

// assertEvent fails the test unless e is named name and its data is want,
// as JSON.
func assertEvent(t *testing.T, e testkit.Event, name string, want []byte) {
	t.Helper()
	if e.Name != name {
		t.Fatalf("event: got %s %s, want %s", e.Name, e.Data, name)
	}
	testkit.AssertJSON(t, e.Data, string(want))
}

// The stream answers as the spec says, with headers that keep it open
// through proxies, and a HEAD answers as the stream does and ends.
func TestStream_Headers(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u := apitest.NewUser(t, srv)

	s := open(t, srv, u)
	for name, want := range map[string]string{
		"Content-Type": "text/event-stream", "X-Accel-Buffering": "no", "Cache-Control": "no-store",
	} {
		if got := s.Header.Get(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}

	resp := testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodHead, Path: path, Cookies: []*http.Cookie{u.Cookie}})
	testkit.AssertStatus(t, resp, http.StatusOK)
	if got := resp.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("HEAD Content-Type: got %q, want text/event-stream", got)
	}
}

// A stream starts with a heartbeat, without an ID, which carries the
// server's interval, so the client keeps no copy of it.
func TestStream_StartsWithAHeartbeat(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u := apitest.NewUser(t, srv)

	e := openRaw(t, srv, u).Next(t)

	if e.ID != "" {
		t.Errorf("heartbeat ID: got %q, want none", e.ID)
	}
	want := `{"interval_ms":` + strconv.FormatInt(domain.HeartbeatInterval.Milliseconds(), 10) + `}`
	assertEvent(t, e, "heartbeat", []byte(want))
}

// Once it opens, a stream gets the number of the latest change to its user's
// cards, 0 before the first, and a deletion's included, so a client can tell
// whether it missed any (ADR 0080). Another user's changes don't count.
func TestStream_LatestChange(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u, other := apitest.NewUser(t, srv), apitest.NewUser(t, srv)
	opening := func(want string) {
		t.Helper()
		s := openRaw(t, srv, u)
		defer s.Close()
		s.Next(t) // The heartbeat.
		assertEvent(t, s.Next(t), "card.latest_change", []byte(`{"change_number":`+want+`}`))
	}

	createCard(t, srv, other, "Other's")
	opening("0")
	id := createCard(t, srv, u, "Owner's")
	opening("1")
	if got := changeCard(t, srv, u, http.MethodDelete, id); got != http.StatusOK {
		t.Fatalf("delete: got %d, want 200", got)
	}
	opening("2")
}

func TestStream_Unauthenticated(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		resp := testkit.Do(t, srv, testkit.DoOpts{Method: method, Path: path})
		testkit.AssertStatus(t, resp, http.StatusUnauthorized)
		if method == http.MethodGet {
			testkit.AssertJSON(t, resp.Body, `{"code":"unauthenticated"}`)
		}
	}
}

// A card reaches its owner's open streams, carrying the card as its GET
// returns it, and no other user's (ADR 0055).
func TestStream_CardCreated(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	owner, other := apitest.NewUser(t, srv), apitest.NewUser(t, srv)
	first, second, others := open(t, srv, owner), open(t, srv, owner), open(t, srv, other)

	id := createCard(t, srv, owner, "Owner's")
	want := getCard(t, srv, owner, id)
	assertEvent(t, next(t, first), "card.created", want)
	assertEvent(t, next(t, second), "card.created", want)

	// The owner's card was published before the other user's was created,
	// so if it had reached the other user's stream, it would come first.
	otherID := createCard(t, srv, other, "Other's")
	assertEvent(t, next(t, others), "card.created", getCard(t, srv, other, otherID))
}

// An update reaches its owner's streams with the card as the update left
// it, and a deletion with the card's ID and its own number, the owner's third
// change; neither reaches another user's.
func TestStream_CardUpdatedAndDeleted(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	owner, other := apitest.NewUser(t, srv), apitest.NewUser(t, srv)
	id := createCard(t, srv, owner, "Owner's")
	s, others := open(t, srv, owner), open(t, srv, other)

	if got := changeCard(t, srv, owner, http.MethodPut, id); got != http.StatusOK {
		t.Fatalf("update: got %d, want 200", got)
	}
	assertEvent(t, next(t, s), "card.updated", getCard(t, srv, owner, id))

	if got := changeCard(t, srv, owner, http.MethodDelete, id); got != http.StatusOK {
		t.Fatalf("delete: got %d, want 200", got)
	}
	assertEvent(t, next(t, s), "card.deleted", []byte(`{"id":"`+id+`","change_number":3}`))

	// Had either reached the other user's stream, it would come first.
	otherID := createCard(t, srv, other, "Other's")
	assertEvent(t, next(t, others), "card.created", getCard(t, srv, other, otherID))
}

// A request that changes no card publishes nothing: an update or a
// deletion of a card that doesn't exist, or of another user's, which is
// not found either (ADR 0055).
func TestStream_NoChangeNoEvent(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	owner, other := apitest.NewUser(t, srv), apitest.NewUser(t, srv)
	ownersCard := createCard(t, srv, owner, "Owner's")
	s, others := open(t, srv, owner), open(t, srv, other)

	const missing = "019a0000-0000-7000-8000-000000000099"
	for _, change := range []struct {
		u  apitest.User
		id string
	}{{other, ownersCard}, {other, missing}, {owner, missing}} {
		for _, method := range []string{http.MethodPut, http.MethodDelete} {
			if got := changeCard(t, srv, change.u, method, change.id); got != http.StatusNotFound {
				t.Fatalf("%s %s: got %d, want 404", method, change.id, got)
			}
		}
	}

	// Had any published an event, it would come before these.
	id := createCard(t, srv, owner, "Owner's second")
	assertEvent(t, next(t, s), "card.created", getCard(t, srv, owner, id))
	otherID := createCard(t, srv, other, "Other's")
	assertEvent(t, next(t, others), "card.created", getCard(t, srv, other, otherID))
}

// A user over the limit of open streams gets 429 too_many_streams, without
// Retry-After, a HEAD's included, while another user can still open
// theirs. A stream that ends frees its place.
func TestStream_Limit(t *testing.T) {
	t.Parallel()
	srv := newLimitedServer(t, 100, 2)
	u, other := apitest.NewUser(t, srv), apitest.NewUser(t, srv)
	first := open(t, srv, u)
	open(t, srv, u)

	resp := testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodGet, Path: path, Cookies: []*http.Cookie{u.Cookie}})
	testkit.AssertStatus(t, resp, http.StatusTooManyRequests)
	testkit.AssertJSON(t, resp.Body, `{"code":"too_many_streams"}`)
	if got := resp.Header.Get("Retry-After"); got != "" {
		t.Errorf("Retry-After: got %q, want none", got)
	}
	if got := head(t, srv, u); got != http.StatusTooManyRequests {
		t.Errorf("HEAD: got %d, want 429", got)
	}
	open(t, srv, other)

	// The server sees the client leave on its own time.
	first.Close()
	waitForPlace(t, srv, u, http.StatusOK)
	open(t, srv, u)
}

// assertOpen fails the test unless s, of u's stream, still receives u's
// changes: it gets the card that u creates next.
func assertOpen(t *testing.T, srv *httptest.Server, u apitest.User, s *testkit.Stream) {
	t.Helper()
	id := createCard(t, srv, u, "Still open")
	assertEvent(t, next(t, s), "card.created", getCard(t, srv, u, id))
}

// assertSessionEnded fails the test unless s's next event is
// session.ended, with empty data, and the stream ends after it.
func assertSessionEnded(t *testing.T, s *testkit.Stream) {
	t.Helper()
	assertEvent(t, next(t, s), "session.ended", []byte(`{}`))
	s.AssertEnds(t)
}

// A logout sends session.ended to its session's streams, then ends them,
// and not the streams of the user's other sessions, which keep running.
func TestStream_EndsWhenItsSessionLogsOut(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u := apitest.NewUser(t, srv)
	other := apitest.LogIn(t, srv, u)
	ended, alsoEnded, kept := open(t, srv, u), open(t, srv, u), open(t, srv, other)

	resp := testkit.Do(t, srv, testkit.DoOpts{
		Method: http.MethodDelete, Path: "/api/sessions/current", Cookies: []*http.Cookie{u.Cookie},
	})
	testkit.AssertStatus(t, resp, http.StatusNoContent)

	assertSessionEnded(t, ended)
	assertSessionEnded(t, alsoEnded)
	assertOpen(t, srv, other, kept)
}

// A login that carries a session replaces it, and ends its streams, without
// session.ended: the client holds the new session, and reconnects with it.
// The user's other sessions keep theirs.
func TestStream_EndsWhenItsSessionIsReplaced(t *testing.T) {
	t.Parallel()
	srv, _ := newServer(t)
	u := apitest.NewUser(t, srv)
	other := apitest.LogIn(t, srv, u)
	// The last to open gets no other stream's card.latest_change before it
	// ends.
	kept := open(t, srv, other)
	replaced := open(t, srv, u)

	apitest.LogIn(t, srv, u, u.Cookie)

	replaced.AssertEnds(t)
	assertOpen(t, srv, other, kept)
}

// waitForPlace waits until u's HEAD of the stream answers want, as it does
// once the server has seen a closed stream end.
func waitForPlace(t *testing.T, srv *httptest.Server, u apitest.User, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for head(t, srv, u) != want {
		if time.Now().After(deadline) {
			t.Fatalf("HEAD didn't answer %d: the closed stream's place wasn't freed", want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A stream over the server's limit gets 503 server_busy, without
// Retry-After, a HEAD's included, whoever asks. The server's limit is
// checked before the user's, and a stream that ends frees its place in
// both.
func TestStream_ServerLimit(t *testing.T) {
	t.Parallel()
	srv := newLimitedServer(t, 2, 1)
	u, other, third := apitest.NewUser(t, srv), apitest.NewUser(t, srv), apitest.NewUser(t, srv)
	open(t, srv, u)
	others := open(t, srv, other)

	for _, asker := range []apitest.User{third, u} { // u is at its own limit too.
		resp := testkit.Do(t, srv, testkit.DoOpts{Method: http.MethodGet, Path: path, Cookies: []*http.Cookie{asker.Cookie}})
		testkit.AssertStatus(t, resp, http.StatusServiceUnavailable)
		testkit.AssertJSON(t, resp.Body, `{"code":"server_busy"}`)
		if got := resp.Header.Get("Retry-After"); got != "" {
			t.Errorf("Retry-After: got %q, want none", got)
		}
		if got := head(t, srv, asker); got != http.StatusServiceUnavailable {
			t.Errorf("HEAD: got %d, want 503", got)
		}
	}

	// With a place free on the server, u meets its own limit.
	others.Close()
	waitForPlace(t, srv, third, http.StatusOK)
	if got := head(t, srv, u); got != http.StatusTooManyRequests {
		t.Errorf("u at its own limit: got %d, want 429", got)
	}
	open(t, srv, third)
}

// The stream requires a session but doesn't extend it: an open stream
// isn't use of the app (ADR 0065). A card request, which is, extends the
// same session.
func TestStream_DoesNotExtendTheSession(t *testing.T) {
	t.Parallel()
	srv, db := newServer(t)
	u := apitest.NewUser(t, srv)

	// Last used two minutes ago, so a route that extends the session would
	// record this use.
	var lastSeenAt time.Time
	if err := db.QueryRowContext(t.Context(), `
		UPDATE sessions
		SET last_seen_at = last_seen_at - interval '2 minutes', created_at = created_at - interval '2 minutes'
		WHERE user_id = $1
		RETURNING last_seen_at`, u.ID,
	).Scan(&lastSeenAt); err != nil {
		t.Fatal(err)
	}

	lastSeen := func() time.Time {
		t.Helper()
		var got time.Time
		if err := db.QueryRowContext(t.Context(),
			`SELECT last_seen_at FROM sessions WHERE user_id = $1`, u.ID,
		).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	open(t, srv, u).Close()

	if got := lastSeen(); !got.Equal(lastSeenAt) {
		t.Errorf("after the stream, last_seen_at: got %v, want it unchanged at %v", got, lastSeenAt)
	}

	// The same session, due the extension, is extended by a card request,
	// which is the user's activity.
	resp := testkit.Do(t, srv, testkit.DoOpts{
		Method: http.MethodGet, Path: "/api/library/cards", Cookies: []*http.Cookie{u.Cookie},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("card request: status %d, want 200", resp.StatusCode)
	}
	if got := lastSeen(); !got.After(lastSeenAt) {
		t.Errorf("after a card request, last_seen_at: got %v, want it after %v", got, lastSeenAt)
	}
}

// A stream whose session expires, unused, sends session.ended and ends,
// once its session's expiry has passed, which identity answers when the
// stream opens (ADR 0065): the stream doesn't extend the session, and
// nothing else uses it.
func TestStream_EndsWhenItsSessionExpires(t *testing.T) {
	t.Parallel()
	const idle = 2 * time.Second
	db := testkit.NewDB(t)
	d := newDispatcher()
	cfg := identitytest.Config()
	cfg.SessionIdleTimeout = idle
	log := slog.New(slog.DiscardHandler)
	onError := pipeline.ErrorHandler(log)
	srv := httptest.NewServer(pipeline.New(log, onError, apitest.NewWith(t, db, onError, apitest.Services{
		Dispatcher: d, Identity: identitytest.NewWith(t, db, d, cfg),
	})))
	t.Cleanup(srv.Close)
	// The session expires idle after the login that starts it.
	loggingIn := time.Now()
	u := apitest.NewUser(t, srv)
	s := open(t, srv, u)

	assertSessionEnded(t, s)

	if since := time.Since(loggingIn); since < idle {
		t.Errorf("ended %v after the login, before the session's expiry", since)
	}
	if got := head(t, srv, u); got != http.StatusUnauthorized {
		t.Errorf("HEAD after the session expired: got %d, want 401", got)
	}
}

// A stream opened once the service is closed, as the server shuts down,
// answers 200 and ends at once, so an EventSource reconnects, to the next
// instance, rather than give up on an error.
func TestStream_EndsAtOnceOnceClosed(t *testing.T) {
	t.Parallel()
	d := newDispatcher()
	ev := apitest.Events(t, d.Asker(), apitest.EventsConfig())
	srv, _ := newServerWith(t, apitest.Services{Dispatcher: d, Events: ev})
	u := apitest.NewUser(t, srv)

	ev.Close()

	s := openRaw(t, srv, u)
	if e := s.Next(t); e.Name != "heartbeat" {
		t.Fatalf("first event: got %s %s, want the heartbeat", e.Name, e.Data)
	}
	s.AssertEnds(t)
}

// A stream subscribes, then asks identity whether its session is active,
// and ends with 401 when it isn't (ADR 0065). The request reaches the
// stream's handler carrying a deleted session, as Authenticate set it
// before the deletion, and identity answers through the dispatcher. The
// handler closes its subscription: with a limit of one stream per user,
// the user's other session can then open one.
func TestStream_ChecksItsSessionOnceSubscribed(t *testing.T) {
	t.Parallel()
	d := newDispatcher()
	cfg := apitest.EventsConfig()
	cfg.StreamLimitPerUser = 1
	ev := apitest.Events(t, d.Asker(), cfg)
	srv, db := newServerWith(t, apitest.Services{Dispatcher: d, Events: ev})
	u := apitest.NewUser(t, srv)

	var sessionID string
	if err := db.QueryRowContext(t.Context(),
		`DELETE FROM sessions WHERE user_id = $1 RETURNING id`, u.ID,
	).Scan(&sessionID); err != nil {
		t.Fatal(err)
	}
	other := apitest.LogIn(t, srv, u)

	// The stream's routes alone, behind authn.Require, with the session
	// in the request's context instead of Authenticate.
	pass := func(next httpkit.HandlerFunc) httpkit.HandlerFunc { return next }
	router := httpkit.NewRouter(httpkit.RouterConfig{
		OnError:          pipeline.ErrorHandler(slog.New(slog.DiscardHandler)),
		Routes:           []httpkit.RouteMiddleware{pass},
		BackgroundRoutes: []httpkit.RouteMiddleware{httpkit.Before(authn.Require)},
	})
	ev.RegisterRoutes(router)
	r := httptest.NewRequestWithContext(
		authn.WithSession(t.Context(), authn.Session{ID: sessionID, UserID: u.ID}),
		http.MethodGet, path, nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, r)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status: got %d, want 401\n%s", w.Code, w.Body)
	}
	testkit.AssertJSON(t, w.Body.Bytes(), `{"code":"unauthenticated"}`)
	if got := head(t, srv, other); got != http.StatusOK {
		t.Errorf("the other session's HEAD: got %d, want 200: the subscription wasn't closed", got)
	}
}
