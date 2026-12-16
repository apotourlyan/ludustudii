// Package sse writes server-sent events, the text/event-stream format a
// browser's EventSource reads, and serves them over HTTP. Its writers write
// an event, a comment and the reconnection delay to any io.Writer, so an
// event can be encoded once, with EncodeJSON, and sent to many streams.
// Serve streams such events as an HTTP response, paced by its Options, and
// Reconnect answers one that ends at once, so EventSource reconnects.
package sse

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrLineBreak is returned for a field value that contains a line break,
// which would end the field there and start another.
var ErrLineBreak = errors.New("sse: line break in a field")

// Event is one server-sent event. Name and ID are optional: a stream
// without them dispatches a "message" and keeps the last ID it read. Data
// is sent on one data: line.
type Event struct {
	ID   string
	Name string
	Data []byte
}

// WriteEvent writes e to w: its id: and event: lines when set, its data:
// line and the blank line that ends it. It refuses, writing nothing, an ID,
// name or data that contains a line break.
func WriteEvent(w io.Writer, e Event) error {
	for _, f := range []struct{ name, val string }{{"id", e.ID}, {"event", e.Name}, {"data", string(e.Data)}} {
		if hasLineBreak(f.val) {
			return fmt.Errorf("event %s: %w", f.name, ErrLineBreak)
		}
	}
	var b strings.Builder
	if e.ID != "" {
		b.WriteString("id: ")
		b.WriteString(e.ID)
		b.WriteString("\n")
	}
	if e.Name != "" {
		b.WriteString("event: ")
		b.WriteString(e.Name)
		b.WriteString("\n")
	}
	b.WriteString("data: ")
	b.Write(e.Data)
	b.WriteString("\n\n")
	_, err := io.WriteString(w, b.String())
	return err
}

// EncodeJSON returns the event named name whose data is data as JSON,
// with a new UUIDv7 as its ID, written as one event (WriteEvent). The ID
// is opaque to clients: they may only hand it back. Invalid UTF-8 in a
// string is encoded as U+FFFD, as httpkit.JSON encodes responses. It
// refuses a name that contains a line break; JSON never has one.
func EncodeJSON(name string, data any) ([]byte, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("encode %q: event ID: %w", name, err)
	}
	payload, err := json.Marshal(data, jsontext.AllowInvalidUTF8(true))
	if err != nil {
		return nil, fmt.Errorf("encode %q: data: %w", name, err)
	}
	var b bytes.Buffer
	if err := WriteEvent(&b, Event{ID: id.String(), Name: name, Data: payload}); err != nil {
		return nil, fmt.Errorf("encode %q: %w", name, err)
	}
	return b.Bytes(), nil
}

// WriteComment writes text to w as a comment, which EventSource ignores,
// such as a heartbeat that keeps an idle stream from being dropped. It
// refuses, writing nothing, text that contains a line break.
func WriteComment(w io.Writer, text string) error {
	if hasLineBreak(text) {
		return fmt.Errorf("comment: %w", ErrLineBreak)
	}
	_, err := io.WriteString(w, ": "+text+"\n\n")
	return err
}

// WriteRetry writes the retry: field to w: how long EventSource waits
// before it reconnects, in whole milliseconds.
func WriteRetry(w io.Writer, delay time.Duration) error {
	_, err := io.WriteString(w, "retry: "+strconv.FormatInt(delay.Milliseconds(), 10)+"\n\n")
	return err
}

// hasLineBreak reports whether s contains a CR or an LF, either of which
// ends a line of the stream.
func hasLineBreak(s string) bool {
	return strings.ContainsAny(s, "\r\n")
}
