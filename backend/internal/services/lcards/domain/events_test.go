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

// Each event's data encodes under its event's name, with its schema's
// fields: the card events as the GET returns the card, the description's
// line break escaped in the JSON and the timestamps in UTC, and
// card.deleted with the card's ID. Two events never share an ID.
func TestEncodeEvent(t *testing.T) {
	t.Parallel()
	berlin := time.FixedZone("CET", 60*60)
	const id = "019a0000-0000-7000-8000-000000000001"
	created := time.Date(2026, 11, 18, 10, 15, 30, 123456000, berlin)
	updated := time.Date(2026, 11, 18, 10, 20, 0, 0, berlin)
	card := `{"id":"019a0000-0000-7000-8000-000000000001","title":"OpenAPI","description":"A line\nand another",` +
		`"created_at":"2026-11-18T09:15:30.123456Z","updated_at":"2026-11-18T09:20:00Z"}`

	for _, tc := range []struct {
		event Event
		name  string
		data  string
	}{
		{
			CardCreatedEventData{ID: id, Title: "OpenAPI", Description: "A line\nand another", CreatedAt: created, UpdatedAt: updated},
			EventCardCreated, card,
		},
		{
			CardUpdatedEventData{ID: id, Title: "OpenAPI", Description: "A line\nand another", CreatedAt: created, UpdatedAt: updated},
			EventCardUpdated, card,
		},
		{CardDeletedEventData{ID: id}, EventCardDeleted, `{"id":"019a0000-0000-7000-8000-000000000001"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			first, err := EncodeEvent(tc.event)
			if err != nil {
				t.Fatal(err)
			}
			eventID, name, data := parseEvent(t, first)
			assertEventID(t, eventID)
			if name != tc.name {
				t.Errorf("name: got %q, want %q", name, tc.name)
			}
			if data != tc.data {
				t.Errorf("data:\n got %s\nwant %s", data, tc.data)
			}

			second, err := EncodeEvent(tc.event)
			if err != nil {
				t.Fatal(err)
			}
			if secondID, _, _ := parseEvent(t, second); secondID == eventID {
				t.Errorf("two events share the ID %s", eventID)
			}
		})
	}
}
