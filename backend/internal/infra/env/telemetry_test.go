//go:build unit

package env

import (
	"strings"
	"testing"
	"time"
)

var telemetryNames = []string{
	EnvTelemetryClientErrorsUserLimitCount, EnvTelemetryClientErrorsUserLimitPeriod,
	EnvTelemetryClientErrorsIPLimitCount, EnvTelemetryClientErrorsIPLimitPeriod,
	EnvTelemetryClientErrorsServerLimitCount, EnvTelemetryClientErrorsServerLimitPeriod,
}

// clearTelemetry unsets the TELEMETRY_ variables, in case the environment
// sets them.
func clearTelemetry(t *testing.T) {
	t.Helper()
	for _, name := range telemetryNames {
		t.Setenv(name, "")
	}
}

// limit holds a count and period of Vars, so they compare as one value.
type limit struct {
	Count int
	Per   time.Duration
}

func assertClientErrorsLimits(t *testing.T, v *Vars, user, ip, server limit) {
	t.Helper()
	for _, tc := range []struct {
		name      string
		got, want limit
	}{
		{"user", limit{v.TelemetryClientErrorsUserLimitCount, v.TelemetryClientErrorsUserLimitPeriod}, user},
		{"IP", limit{v.TelemetryClientErrorsIPLimitCount, v.TelemetryClientErrorsIPLimitPeriod}, ip},
		{"server", limit{v.TelemetryClientErrorsServerLimitCount, v.TelemetryClientErrorsServerLimitPeriod}, server},
	} {
		if tc.got != tc.want {
			t.Errorf("client errors %s limit: got %+v, want %+v", tc.name, tc.got, tc.want)
		}
	}
}

func TestLoad_TelemetryDefaults(t *testing.T) {
	setRequired(t)
	clearTelemetry(t)

	v, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertClientErrorsLimits(t, v,
		limit{10, time.Minute}, limit{10, time.Minute}, limit{300, time.Minute})
}

func TestLoad_Telemetry(t *testing.T) {
	setRequired(t)
	clearTelemetry(t)
	for name, value := range map[string]string{
		EnvTelemetryClientErrorsUserLimitCount:    "20",
		EnvTelemetryClientErrorsUserLimitPeriod:   "30s",
		EnvTelemetryClientErrorsIPLimitCount:      "5",
		EnvTelemetryClientErrorsIPLimitPeriod:     "1h",
		EnvTelemetryClientErrorsServerLimitCount:  "1000",
		EnvTelemetryClientErrorsServerLimitPeriod: "2m",
	} {
		t.Setenv(name, value)
	}

	v, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertClientErrorsLimits(t, v,
		limit{20, 30 * time.Second}, limit{5, time.Hour}, limit{1000, 2 * time.Minute})

	attrs := map[string]string{}
	for _, a := range v.LogAttrs() {
		attrs[a.Key] = a.Value.String()
	}
	for name, want := range map[string]string{
		EnvTelemetryClientErrorsUserLimitCount:    "20",
		EnvTelemetryClientErrorsUserLimitPeriod:   "30s",
		EnvTelemetryClientErrorsIPLimitCount:      "5",
		EnvTelemetryClientErrorsIPLimitPeriod:     "1h0m0s",
		EnvTelemetryClientErrorsServerLimitCount:  "1000",
		EnvTelemetryClientErrorsServerLimitPeriod: "2m0s",
	} {
		if attrs[name] != want {
			t.Errorf("log attr %s: got %q, want %q", name, attrs[name], want)
		}
	}
}

func TestLoad_TelemetryErrors(t *testing.T) {
	for _, tt := range []struct{ name, value string }{
		{EnvTelemetryClientErrorsUserLimitCount, "ten"},
		{EnvTelemetryClientErrorsUserLimitPeriod, "1"},
		{EnvTelemetryClientErrorsIPLimitCount, "1.5"},
		{EnvTelemetryClientErrorsIPLimitPeriod, "1 minute"},
		{EnvTelemetryClientErrorsServerLimitCount, "300/1m"},
		{EnvTelemetryClientErrorsServerLimitPeriod, "1d"},
	} {
		t.Run(tt.name+"="+tt.value, func(t *testing.T) {
			setRequired(t)
			clearTelemetry(t)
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

func TestLoad_TelemetryRanges(t *testing.T) {
	setRequired(t)
	clearTelemetry(t)
	testRanges(t, []rangeCase{
		{EnvTelemetryClientErrorsUserLimitCount, "1", ""},
		{EnvTelemetryClientErrorsUserLimitCount, "0", "must be at least 1, got 0"},
		{EnvTelemetryClientErrorsUserLimitCount, "-1", "must be at least 1, got -1"},
		{EnvTelemetryClientErrorsUserLimitPeriod, "1ns", ""},
		{EnvTelemetryClientErrorsUserLimitPeriod, "0", "must be positive, got 0s"},
		{EnvTelemetryClientErrorsUserLimitPeriod, "-1ns", "must be positive, got -1ns"},
		{EnvTelemetryClientErrorsIPLimitCount, "1", ""},
		{EnvTelemetryClientErrorsIPLimitCount, "0", "must be at least 1, got 0"},
		{EnvTelemetryClientErrorsIPLimitCount, "-1", "must be at least 1, got -1"},
		{EnvTelemetryClientErrorsIPLimitPeriod, "1ns", ""},
		{EnvTelemetryClientErrorsIPLimitPeriod, "0", "must be positive, got 0s"},
		{EnvTelemetryClientErrorsIPLimitPeriod, "-1ns", "must be positive, got -1ns"},
		{EnvTelemetryClientErrorsServerLimitCount, "1", ""},
		{EnvTelemetryClientErrorsServerLimitCount, "0", "must be at least 1, got 0"},
		{EnvTelemetryClientErrorsServerLimitCount, "-1", "must be at least 1, got -1"},
		{EnvTelemetryClientErrorsServerLimitPeriod, "1ns", ""},
		{EnvTelemetryClientErrorsServerLimitPeriod, "0", "must be positive, got 0s"},
		{EnvTelemetryClientErrorsServerLimitPeriod, "-1ns", "must be positive, got -1ns"},
	})
}
