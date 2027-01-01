//go:build unit

package cardchanges

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
	"github.com/google/uuid"
)

const (
	cardID  = "019a0000-0000-7000-8000-000000000001"
	ownerID = "019a0000-0000-7000-8000-000000000002"
)

// published is an event the handler published, and the key it was for.
type published struct {
	key   string
	event []byte
}

// recordingBroker keeps what the handler publishes.
type recordingBroker struct {
	events []published
}

func (b *recordingBroker) Publish(key string, event []byte) {
	b.events = append(b.events, published{key, event})
}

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

// Each card event is published to its owner's streams alone, as a stream
// event with an ID of its own, named for the change, whose data is its
// schema's: the card as the GET returns it, the description's line break
// escaped in the JSON and the timestamps in UTC, and card.deleted with the
// card's ID and the deletion's number.
func TestHandler(t *testing.T) {
	t.Parallel()
	berlin := time.FixedZone("CET", 60*60)
	created := time.Date(2026, 11, 18, 10, 15, 30, 123456000, berlin)
	updated := time.Date(2026, 11, 18, 10, 20, 0, 0, berlin)
	card := `{"id":"019a0000-0000-7000-8000-000000000001","title":"OpenAPI","description":"A line\nand another",` +
		`"created_at":"2026-11-18T09:15:30.123456Z","updated_at":"2026-11-18T09:20:00Z","change_number":7}`

	for _, tc := range []struct {
		name   string
		handle func(ctx context.Context, h *Handler) error
		data   string
	}{
		{"card.created", func(ctx context.Context, h *Handler) error {
			return h.HandleCreated(ctx, contract.CardCreated{
				ID: cardID, OwnerID: ownerID, Title: "OpenAPI", Description: "A line\nand another",
				CreatedAt: created, UpdatedAt: updated, ChangeNumber: 7,
			})
		}, card},
		{"card.updated", func(ctx context.Context, h *Handler) error {
			return h.HandleUpdated(ctx, contract.CardUpdated{
				ID: cardID, OwnerID: ownerID, Title: "OpenAPI", Description: "A line\nand another",
				CreatedAt: created, UpdatedAt: updated, ChangeNumber: 7,
			})
		}, card},
		{"card.deleted", func(ctx context.Context, h *Handler) error {
			return h.HandleDeleted(ctx, contract.CardDeleted{ID: cardID, OwnerID: ownerID, ChangeNumber: 7})
		}, `{"id":"019a0000-0000-7000-8000-000000000001","change_number":7}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := &recordingBroker{}
			h := NewHandler(b)

			if err := tc.handle(t.Context(), h); err != nil {
				t.Fatal(err)
			}

			if len(b.events) != 1 {
				t.Fatalf("published %d events, want 1", len(b.events))
			}
			if got := b.events[0].key; got != ownerID {
				t.Errorf("published for %q, want the owner %q", got, ownerID)
			}
			id, name, data := parseEvent(t, b.events[0].event)
			if u, err := uuid.Parse(id); err != nil || u.Version() != 7 || u.String() != id {
				t.Errorf("ID %q: want a canonical UUIDv7", id)
			}
			if name != tc.name {
				t.Errorf("name: got %q, want %q", name, tc.name)
			}
			if data != tc.data {
				t.Errorf("data:\n got %s\nwant %s", data, tc.data)
			}
		})
	}
}
