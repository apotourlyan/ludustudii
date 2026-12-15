//go:build unit

package sse

import (
	"errors"
	"strings"
	"testing"
	"time"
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

func TestWriteComment(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	if err := WriteComment(&b, "heartbeat"); err != nil {
		t.Fatal(err)
	}
	if want := ": heartbeat\n\n"; b.String() != want {
		t.Errorf("got %q, want %q", b.String(), want)
	}

	for _, text := range []string{"a\nb", "a\rb"} {
		var b strings.Builder
		if err := WriteComment(&b, text); !errors.Is(err, ErrLineBreak) {
			t.Errorf("%q: got %v, want ErrLineBreak", text, err)
		}
		if b.Len() != 0 {
			t.Errorf("%q: wrote %q, want nothing", text, b.String())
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
