//go:build unit

package env

import (
	"strings"
	"testing"
)

var eventsNames = []string{EnvEventsStreamLimit, EnvEventsStreamLimitPerUser}

// clearEvents unsets the EVENTS_ variables, in case the environment sets
// them.
func clearEvents(t *testing.T) {
	t.Helper()
	for _, name := range eventsNames {
		t.Setenv(name, "")
	}
}

// streamLimits holds the stream limits of Vars, so they compare as one
// value.
type streamLimits struct {
	Server, PerUser int
}

func assertStreamLimits(t *testing.T, v *Vars, want streamLimits) {
	t.Helper()
	if got := (streamLimits{v.EventsStreamLimit, v.EventsStreamLimitPerUser}); got != want {
		t.Errorf("stream limits: got %+v, want %+v", got, want)
	}
}

func TestLoad_EventsDefaults(t *testing.T) {
	setRequired(t)
	clearEvents(t)

	v, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertStreamLimits(t, v, streamLimits{Server: 2000, PerUser: 8})
}

func TestLoad_Events(t *testing.T) {
	setRequired(t)
	clearEvents(t)
	for name, value := range map[string]string{
		EnvEventsStreamLimit:        "50",
		EnvEventsStreamLimitPerUser: "3",
	} {
		t.Setenv(name, value)
	}

	v, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertStreamLimits(t, v, streamLimits{Server: 50, PerUser: 3})

	attrs := map[string]string{}
	for _, a := range v.LogAttrs() {
		attrs[a.Key] = a.Value.String()
	}
	for name, want := range map[string]string{
		EnvEventsStreamLimit:        "50",
		EnvEventsStreamLimitPerUser: "3",
	} {
		if attrs[name] != want {
			t.Errorf("log attr %s: got %q, want %q", name, attrs[name], want)
		}
	}
}

func TestLoad_EventsErrors(t *testing.T) {
	for _, tt := range []struct{ name, value string }{
		{EnvEventsStreamLimit, "two thousand"},
		{EnvEventsStreamLimit, "2e3"},
		{EnvEventsStreamLimitPerUser, "eight"},
		{EnvEventsStreamLimitPerUser, "1.5"},
		{EnvEventsStreamLimitPerUser, "8/user"},
	} {
		t.Run(tt.name+"="+tt.value, func(t *testing.T) {
			setRequired(t)
			clearEvents(t)
			t.Setenv(tt.name, tt.value)
			t.Setenv(EnvAppAPIDocs, "invalid")

			v, err := Load()
			if err == nil {
				t.Fatalf("expected error, got vars %+v", v)
			}
			for _, want := range []string{tt.name, EnvAppAPIDocs} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
		})
	}
}

func TestLoad_EventsRanges(t *testing.T) {
	setRequired(t)
	clearEvents(t)
	testRanges(t, []rangeCase{
		{EnvEventsStreamLimit, "1", ""},
		{EnvEventsStreamLimit, "0", "must be at least 1, got 0"},
		{EnvEventsStreamLimit, "-1", "must be at least 1, got -1"},
		{EnvEventsStreamLimitPerUser, "1", ""},
		{EnvEventsStreamLimitPerUser, "0", "must be at least 1, got 0"},
		{EnvEventsStreamLimitPerUser, "-1", "must be at least 1, got -1"},
	})
}
