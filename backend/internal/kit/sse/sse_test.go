//go:build unit

package sse

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestWriteEvent(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		e    Event
		want string
	}{
		{"every field", Event{ID: "1", Name: "card.created", Data: []byte(`{"id":"a"}`)}, "id: 1\nevent: card.created\ndata: {\"id\":\"a\"}\n\n"},
		{"no ID", Event{Name: "card.created", Data: []byte(`{}`)}, "event: card.created\ndata: {}\n\n"},
		{"no name", Event{ID: "1", Data: []byte(`{}`)}, "id: 1\ndata: {}\n\n"},
		{"empty data", Event{}, "data: \n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var b strings.Builder
			if err := WriteEvent(&b, tc.e); err != nil {
				t.Fatal(err)
			}
			if b.String() != tc.want {
				t.Errorf("got %q, want %q", b.String(), tc.want)
			}
		})
	}
}

// A line break in any field would end that field and start another, so a
// value with one is refused, and nothing is written.
func TestWriteEvent_RefusesLineBreaks(t *testing.T) {
	t.Parallel()

	for _, brk := range []string{"\n", "\r", "\r\n"} {
		for name, e := range map[string]Event{
			"id":    {ID: "1" + brk + "2", Data: []byte("{}")},
			"event": {Name: "card" + brk + "created", Data: []byte("{}")},
			"data":  {Data: []byte("{" + brk + "}")},
		} {
			t.Run(name+" "+strings.ReplaceAll(strings.ReplaceAll(brk, "\r", "CR"), "\n", "LF"), func(t *testing.T) {
				t.Parallel()
				var b strings.Builder
				err := WriteEvent(&b, e)
				if !errors.Is(err, ErrLineBreak) {
					t.Fatalf("got %v, want ErrLineBreak", err)
				}
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error %q doesn't name the field %s", err, name)
				}
				if b.Len() != 0 {
					t.Errorf("wrote %q, want nothing", b.String())
				}
			})
		}
	}
}

// encodedFields splits an event EncodeJSON returned into its id:, event:
// and data: values, failing the test unless it has exactly those lines,
// ended by a blank line.
func encodedFields(t *testing.T, encoded []byte) (id, name, data string) {
	t.Helper()
	s, ok := strings.CutSuffix(string(encoded), "\n\n")
	if !ok {
		t.Fatalf("event %q doesn't end with a blank line", encoded)
	}
	lines := strings.Split(s, "\n")
	if len(lines) != 3 {
		t.Fatalf("event %q: got %d lines, want 3", encoded, len(lines))
	}
	fields := make([]string, 3)
	for i, prefix := range []string{"id: ", "event: ", "data: "} {
		v, ok := strings.CutPrefix(lines[i], prefix)
		if !ok {
			t.Fatalf("line %q: want the prefix %q", lines[i], prefix)
		}
		fields[i] = v
	}
	return fields[0], fields[1], fields[2]
}

// EncodeJSON writes the name, the data as one line of JSON, and a new
// UUIDv7 as the ID, a different one for each event.
func TestEncodeJSON(t *testing.T) {
	t.Parallel()
	data := map[string]string{"text": "a line\nand another"}
	first, err := EncodeJSON("card.created", data)
	if err != nil {
		t.Fatal(err)
	}
	id, name, got := encodedFields(t, first)
	if u, err := uuid.Parse(id); err != nil || u.Version() != 7 || u.String() != id {
		t.Errorf("ID %q: want a canonical UUIDv7", id)
	}
	if name != "card.created" {
		t.Errorf("name: got %q, want card.created", name)
	}
	if want := `{"text":"a line\nand another"}`; got != want {
		t.Errorf("data: got %s, want %s", got, want)
	}

	second, err := EncodeJSON("card.created", data)
	if err != nil {
		t.Fatal(err)
	}
	if secondID, _, _ := encodedFields(t, second); secondID == id {
		t.Errorf("two events share the ID %s", id)
	}
}

// Invalid UTF-8 in a string is encoded as U+FFFD rather than refused, as
// httpkit.JSON encodes responses.
func TestEncodeJSON_InvalidUTF8(t *testing.T) {
	t.Parallel()
	encoded, err := EncodeJSON("e", map[string]string{"text": "a\xffb"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, got := encodedFields(t, encoded); got != "{\"text\":\"a\uFFFDb\"}" {
		t.Errorf("data: got %s, want the invalid byte as U+FFFD", got)
	}
}

// A name with a line break is refused, as WriteEvent refuses it.
func TestEncodeJSON_RefusesALineBreakInTheName(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"card\ncreated", "card\rcreated"} {
		encoded, err := EncodeJSON(name, struct{}{})
		if !errors.Is(err, ErrLineBreak) {
			t.Errorf("%q: got %v, want ErrLineBreak", name, err)
		}
		if encoded != nil {
			t.Errorf("%q: got %q, want nothing", name, encoded)
		}
	}
}

// recordingPublisher keeps the events it's given, by key.
type recordingPublisher map[string][][]byte

func (p recordingPublisher) Publish(key string, event []byte) {
	p[key] = append(p[key], event)
}

// PublishJSON publishes the event, encoded as EncodeJSON encodes it, once, and
// to its key alone.
func TestPublishJSON(t *testing.T) {
	t.Parallel()
	p := recordingPublisher{}
	if err := PublishJSON(p, "user", "card.created", map[string]int{"change_number": 7}); err != nil {
		t.Fatal(err)
	}
	if len(p) != 1 || len(p["user"]) != 1 {
		t.Fatalf("published %q, want one event, to user", p)
	}
	id, name, data := encodedFields(t, p["user"][0])
	if u, err := uuid.Parse(id); err != nil || u.Version() != 7 {
		t.Errorf("ID %q: want a UUIDv7", id)
	}
	if name != "card.created" {
		t.Errorf("name: got %q, want card.created", name)
	}
	if want := `{"change_number":7}`; data != want {
		t.Errorf("data: got %s, want %s", data, want)
	}
}

// When the event can't be encoded, for its name or its data, the error is
// returned and nothing is published.
func TestPublishJSON_EncodingFails(t *testing.T) {
	t.Parallel()
	p := recordingPublisher{}
	if err := PublishJSON(p, "user", "card\ncreated", struct{}{}); !errors.Is(err, ErrLineBreak) {
		t.Errorf("a line break in the name: got %v, want ErrLineBreak", err)
	}
	if err := PublishJSON(p, "user", "card.created", func() {}); err == nil {
		t.Error("data that isn't JSON: got nil, want an error")
	}
	if len(p) != 0 {
		t.Errorf("published %q, want nothing", p)
	}
}

// The heartbeat is an event named heartbeat, without an ID, whose data is
// its interval in whole milliseconds.
func TestWriteHeartbeat(t *testing.T) {
	t.Parallel()

	for interval, want := range map[time.Duration]string{
		25 * time.Second:        "event: heartbeat\ndata: {\"interval_ms\":25000}\n\n",
		1500 * time.Microsecond: "event: heartbeat\ndata: {\"interval_ms\":1}\n\n",
	} {
		var b strings.Builder
		if err := WriteHeartbeat(&b, interval); err != nil {
			t.Fatal(err)
		}
		if b.String() != want {
			t.Errorf("%v: got %q, want %q", interval, b.String(), want)
		}
	}
}

func TestWriteRetry(t *testing.T) {
	t.Parallel()

	for delay, want := range map[time.Duration]string{
		3 * time.Second:         "retry: 3000\n\n",
		1500 * time.Microsecond: "retry: 1\n\n",
		0:                       "retry: 0\n\n",
	} {
		var b strings.Builder
		if err := WriteRetry(&b, delay); err != nil {
			t.Fatal(err)
		}
		if b.String() != want {
			t.Errorf("%v: got %q, want %q", delay, b.String(), want)
		}
	}
}
