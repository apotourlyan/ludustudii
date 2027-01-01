//go:build unit

package testkit

import (
	"strings"
	"testing"
)

func TestParseStream(t *testing.T) {
	t.Parallel()

	body := "retry: 3000\n\n" +
		"event: heartbeat\ndata: {\"interval_ms\":25000}\n\n" + // No ID.
		": a comment\n\n" +
		"id: 1\nevent: card.created\ndata: {\"a\":1}\n\n" +
		"id: 2\nevent: card.deleted\ndata: {}\n\n" +
		"id: 3\nevent: unfinished\ndata: {}\n" // No blank line: never dispatched.
	var got []Event
	if err := parseStream(strings.NewReader(body), func(e Event) bool {
		got = append(got, e)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	want := []Event{
		{"", "heartbeat", []byte(`{"interval_ms":25000}`)},
		{"1", "card.created", []byte(`{"a":1}`)},
		{"2", "card.deleted", []byte("{}")},
	}
	if len(got) != len(want) {
		t.Fatalf("events: got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].ID != want[i].ID || got[i].Name != want[i].Name || string(got[i].Data) != string(want[i].Data) {
			t.Errorf("event %d: got %+v, want %+v", i, got[i], want[i])
		}
	}

	// Emit returning false stops the parse.
	n := 0
	if err := parseStream(strings.NewReader(body), func(Event) bool { n++; return false }); err != nil || n != 1 {
		t.Errorf("stopped parse: got %d events, %v; want 1, nil", n, err)
	}
}

func TestParseStream_Malformed(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"unknown field":      "name: x\n\n",
		"two data lines":     "data: {\ndata: }\n\n",
		"retry not a number": "retry: soon\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if err := parseStream(strings.NewReader(body), func(Event) bool { return true }); err == nil {
				t.Errorf("%q: got no error", body)
			}
			if _, err := eventStreamDecoder(strings.NewReader(body), nil, nil, nil); err == nil {
				t.Errorf("decoder, %q: got no error", body)
			}
		})
	}
}

func TestEventSchemaName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"card.created":       "CardCreatedEvent",
		"card.latest_change": "CardLatestChangeEvent",
		"session.ended":      "SessionEndedEvent",
		"card":               "CardEvent",
	} {
		if got := eventSchemaName(name); got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
	}
}

func TestValidateEvent(t *testing.T) {
	t.Parallel()

	const card = `{"id":"019a0000-0000-7000-8000-000000000001","title":"OpenAPI","description":"Contract test",` +
		`"created_at":"2026-11-18T09:30:00Z","updated_at":"2026-11-18T09:30:00Z","change_number":1}`
	if err := validateEvent(Event{ID: "1", Name: "card.created", Data: []byte(card)}); err != nil {
		t.Errorf("valid card.created: %v", err)
	}
	const heartbeat = `{"interval_ms":25000}`
	if err := validateEvent(Event{Name: "heartbeat", Data: []byte(heartbeat)}); err != nil {
		t.Errorf("valid heartbeat: %v", err)
	}

	for name, e := range map[string]Event{
		"no ID":             {Name: "card.created", Data: []byte(card)},
		"heartbeat with ID": {ID: "1", Name: "heartbeat", Data: []byte(heartbeat)},
		"no interval":       {Name: "heartbeat", Data: []byte(`{}`)},
		"no name":           {ID: "1", Data: []byte(card)},
		"no schema":         {ID: "1", Name: "card.archived", Data: []byte(card)},
		"not JSON":          {ID: "1", Name: "card.created", Data: []byte(`{"id":`)},
		"missing field":     {ID: "1", Name: "card.created", Data: []byte(`{"id":"019a0000-0000-7000-8000-000000000001"}`)},
		"unknown field":     {ID: "1", Name: "card.created", Data: []byte(strings.Replace(card, `{"id"`, `{"owner_id":"x","id"`, 1))},
	} {
		if err := validateEvent(e); err == nil {
			t.Errorf("%s: got no error", name)
		}
	}
}
