package testkit

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
)

// streamWait bounds each wait for a stream, so a test that would hang
// fails instead.
const streamWait = 10 * time.Second

// Event is one event a stream sent: the values of its id:, event: and
// data: lines.
type Event struct {
	ID   string
	Name string
	Data []byte
}

// Stream is an event stream that OpenStream opened. Its events are read as
// they come.
type Stream struct {
	// Header holds the stream's response headers.
	Header http.Header

	items  chan streamItem
	cancel context.CancelFunc
	body   io.Closer
	done   chan struct{}
	once   sync.Once
}

// streamItem is an event the stream read, or why it stopped reading one.
type streamItem struct {
	event Event
	err   error
}

// OpenStream sends the request o describes to s, without a timeout, and
// returns its response as an event stream. It fails the test unless the
// response is a 200 text/event-stream whose status and headers conform to
// the OpenAPI specification. Close cancels the request; OpenStream
// registers it with tb.Cleanup, so a stream ends with its test. A test of a
// response other than the stream, such as a 401, uses Do.
func OpenStream(tb testing.TB, s *httptest.Server, o DoOpts) *Stream {
	tb.Helper()
	ctx, cancel := context.WithCancel(tb.Context())
	req, resp := send(ctx, tb, s, o)
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		cancel()
		tb.Fatalf("stream: status %d, want 200\n%s", resp.StatusCode, body)
	}
	// The body is the stream, still open: the status and headers are
	// checked without it.
	ValidateResponse(tb, req, resp, nil)

	st := &Stream{
		Header: resp.Header,
		items:  make(chan streamItem),
		cancel: cancel,
		body:   resp.Body,
		done:   make(chan struct{}),
	}
	go st.read(ctx, resp.Body)
	tb.Cleanup(st.Close)
	return st
}

// read sends each event of body to the stream's items, until the body
// ends, a line isn't one of a stream, or ctx is cancelled.
func (st *Stream) read(ctx context.Context, body io.Reader) {
	defer close(st.done)
	defer close(st.items)
	err := parseStream(body, func(e Event) bool {
		select {
		case st.items <- streamItem{event: e}:
			return true
		case <-ctx.Done():
			return false
		}
	})
	if err != nil && ctx.Err() == nil {
		select {
		case st.items <- streamItem{err: err}:
		case <-ctx.Done():
		}
	}
}

// AssertEnds fails the test unless the stream ends within 10 seconds,
// without another event.
func (st *Stream) AssertEnds(tb testing.TB) {
	tb.Helper()
	select {
	case it, ok := <-st.items:
		switch {
		case !ok:
			return
		case it.err != nil:
			// A connection the server closed as it shut down, rather than
			// ending the response, reads as an unexpected EOF.
			if errors.Is(it.err, io.ErrUnexpectedEOF) {
				return
			}
			tb.Fatalf("stream: %v", it.err)
		default:
			tb.Fatalf("stream: got the event %s %s, want the end", it.event.Name, it.event.Data)
		}
	case <-time.After(streamWait):
		tb.Fatalf("stream: didn't end within %v", streamWait)
	}
}

// Close cancels the stream's request and waits until its reading stops.
// Closing it again does nothing.
func (st *Stream) Close() {
	st.once.Do(func() {
		st.cancel()
		_ = st.body.Close()
		<-st.done
	})
}

// parseStream reads body as a text/event-stream and calls emit with each
// event, until emit returns false or the body ends. Comments and the
// retry: field are read and dropped. It returns an error for a line that
// isn't a comment or a field the server sends, or a retry: that isn't a
// number of milliseconds.
func parseStream(body io.Reader, emit func(Event) bool) error {
	sc := bufio.NewScanner(body)
	sc.Buffer(nil, 1<<20)
	var e Event
	hasData := false
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			if hasData && !emit(e) {
				return nil
			}
			e, hasData = Event{}, false
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "id":
			e.ID = value
		case "event":
			e.Name = value
		case "data":
			if hasData {
				return fmt.Errorf("event %s: more than one data: line", e.Name)
			}
			e.Data, hasData = []byte(value), true
		case "retry":
			if _, err := strconv.ParseUint(value, 10, 63); err != nil {
				return fmt.Errorf("retry: %q isn't a number of milliseconds", value)
			}
		default:
			return fmt.Errorf("unexpected line %q", line)
		}
	}
	return sc.Err()
}

// eventStreamDecoder decodes a text/event-stream body for openapi3filter,
// which has no decoder for it: it fails for a body that isn't one, and
// returns it as a string, the type its schema gives it.
func eventStreamDecoder(body io.Reader, _ http.Header, _ *openapi3.SchemaRef, _ openapi3filter.EncodingFn) (any, error) {
	var b strings.Builder
	if err := parseStream(io.TeeReader(body, &b), func(Event) bool { return true }); err != nil {
		return nil, &openapi3filter.ParseError{Kind: openapi3filter.KindInvalidFormat, Cause: err}
	}
	return b.String(), nil
}
