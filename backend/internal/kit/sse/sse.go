// Package sse writes server-sent events, the text/event-stream format a
// browser's EventSource reads, and serves them over HTTP. Its writers write
// an event, the heartbeat and the reconnection delay to any io.Writer, so
// an event can be encoded once, with EncodeJSON, and sent to many streams.
// PublishJSON encodes one and hands it to a Publisher, such as a pubsub.Broker.
// Serve streams such events as an HTTP response, paced by its Config, with
// a heartbeat when it opens and after each silence, and Reconnect answers
// one that ends at once, so EventSource reconnects.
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

// Publisher delivers an encoded event to the streams of key, as pubsub.Broker
// does.
type Publisher interface {
	Publish(key string, event []byte)
}

// PublishJSON encodes the event named name whose data is data, as EncodeJSON
// does, and publishes it to key with p. When encoding fails, it returns
// EncodeJSON's error and publishes nothing.
func PublishJSON(p Publisher, key, name string, data any) error {
	event, err := EncodeJSON(name, data)
	if err != nil {
		return err
	}
	p.Publish(key, event)
	return nil
}

// HeartbeatEventName is the name of the heartbeat, the event that shows a
// stream is alive (WriteHeartbeat).
const HeartbeatEventName = "heartbeat"

// WriteHeartbeat writes the heartbeat to w: an event named HeartbeatEventName
// whose data is the interval it's sent at, in whole milliseconds, as
// {"interval_ms":N}. It has no ID, so it leaves the stream's last event ID
// alone. A client that hears nothing from a stream for longer than the
// interval may take it for dead, which a comment can't show: EventSource
// never passes one to the page.
func WriteHeartbeat(w io.Writer, interval time.Duration) error {
	data := `{"interval_ms":` + strconv.FormatInt(interval.Milliseconds(), 10) + `}`
	return WriteEvent(w, Event{Name: HeartbeatEventName, Data: []byte(data)})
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
