//go:build unit

package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// parseEvent splits an encoded event into its fields, failing the test
// unless it's one id:, one event: and one data: line, ended by a blank
// line.
func parseEvent(t *testing.T, encoded []byte) (id, name, data string) {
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

func assertEventID(t *testing.T, id string) {
	t.Helper()
	u, err := uuid.Parse(id)
	if err != nil || u.Version() != 7 || u.String() != id {
		t.Errorf("ID %q: want a canonical UUIDv7", id)
	}
}

// The events that carry a card carry it as the GET returns it.
func TestCardEvents(t *testing.T) {
	t.Parallel()
	berlin := time.FixedZone("CET", 60*60)
	card := Card{
		ID:          "019a0000-0000-7000-8000-000000000001",
		Title:       "OpenAPI",
		Description: "A line\nand another",
		CreatedAt:   time.Date(2026, 11, 18, 10, 15, 30, 123456000, berlin),
		UpdatedAt:   time.Date(2026, 11, 18, 10, 20, 0, 0, berlin),
	}
	// The description's line break is escaped in the JSON, and the
	// timestamps are in UTC.
	want := `{"id":"019a0000-0000-7000-8000-000000000001","title":"OpenAPI","description":"A line\nand another",` +
		`"created_at":"2026-11-18T09:15:30.123456Z","updated_at":"2026-11-18T09:20:00Z"}`

	for wantName, encode := range map[string]func(Card) ([]byte, error){
		EventCardCreated: CardCreated,
		EventCardUpdated: CardUpdated,
	} {
		t.Run(wantName, func(t *testing.T) {
			t.Parallel()
			first, err := encode(card)
			if err != nil {
				t.Fatal(err)
			}
			id, name, data := parseEvent(t, first)
			assertEventID(t, id)
			if name != wantName {
				t.Errorf("name: got %q, want %q", name, wantName)
			}
			if data != want {
				t.Errorf("data:\n got %s\nwant %s", data, want)
			}

			second, err := encode(card)
			if err != nil {
				t.Fatal(err)
			}
			if secondID, _, _ := parseEvent(t, second); secondID == id {
				t.Errorf("two events share the ID %s", id)
			}
		})
	}
}

func TestCardDeleted(t *testing.T) {
	t.Parallel()
	encoded, err := CardDeleted("019a0000-0000-7000-8000-000000000001")
	if err != nil {
		t.Fatal(err)
	}
	id, name, data := parseEvent(t, encoded)
	assertEventID(t, id)
	if name != EventCardDeleted {
		t.Errorf("name: got %q, want %q", name, EventCardDeleted)
	}
	if want := `{"id":"019a0000-0000-7000-8000-000000000001"}`; data != want {
		t.Errorf("data: got %s, want %s", data, want)
	}
}
