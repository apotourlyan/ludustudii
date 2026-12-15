//go:build unit

package env

import (
	"strings"
	"testing"
)

func TestLoad_EventsDefaults(t *testing.T) {
	setRequired(t)
	t.Setenv(EnvEventsStreamLimitPerUser, "")

	v, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v.EventsStreamLimitPerUser != 8 {
		t.Errorf("stream limit per user: got %d, want 8", v.EventsStreamLimitPerUser)
	}
}

func TestLoad_Events(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  int
	}{
		{"3", 3},
		// A zero limit loads: events.New rejects it at startup.
		{"0", 0},
	} {
		t.Run(tt.value, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvEventsStreamLimitPerUser, tt.value)

			v, err := Load()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if v.EventsStreamLimitPerUser != tt.want {
				t.Errorf("stream limit per user: got %d, want %d", v.EventsStreamLimitPerUser, tt.want)
			}
			attrs := map[string]string{}
			for _, a := range v.LogAttrs() {
				attrs[a.Key] = a.Value.String()
			}
			if got := attrs[EnvEventsStreamLimitPerUser]; got != tt.value {
				t.Errorf("log attr: got %q, want %q", got, tt.value)
			}
		})
	}
}

func TestLoad_EventsErrors(t *testing.T) {
	for _, value := range []string{"eight", "1.5", "8/user"} {
		t.Run(value, func(t *testing.T) {
			setRequired(t)
			t.Setenv(EnvEventsStreamLimitPerUser, value)
			t.Setenv(EnvAppAPIDocs, "invalid")

			v, err := Load()
			if err == nil {
				t.Fatalf("expected error, got vars %+v", v)
			}
			for _, want := range []string{EnvEventsStreamLimitPerUser, EnvAppAPIDocs} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
		})
	}
}
