//go:build unit

package app

import (
	"log/slog"
	"maps"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/infra/env"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/events"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry"
)

// The services build from the lowest and the highest values Load accepts, and
// Load rejects the value just past each, so env's checks can't become looser
// than the constructors' unnoticed.
func TestServicesBuildFromBoundsOfSettings(t *testing.T) {
	// highest and above are empty for a setting without a highest value.
	settings := []struct{ name, below, lowest, highest, above string }{
		{name: env.EnvDBMaxOpenConns, below: "0", lowest: "1"},
		{name: env.EnvDBMaxIdleConns, below: "0", lowest: "1"},
		{name: env.EnvDBConnMaxLifetime, below: "0", lowest: "1ns"},
		{name: env.EnvDBConnMaxIdleTime, below: "0", lowest: "1ns"},
		{name: env.EnvDBStatementTimeout, below: "-1ns", lowest: "0"},

		{name: env.EnvAppPort, below: "0", lowest: "1", highest: "65535", above: "65536"},
		{name: env.EnvAppReadTimeout, below: "0", lowest: "1ns"},
		{name: env.EnvAppWriteTimeout, below: "0", lowest: "1ns"},
		{name: env.EnvAppIdleTimeout, below: "0", lowest: "1ns"},
		{name: env.EnvAppShutdownTimeout, below: "0", lowest: "1ns"},
		{name: env.EnvAppShutdownDrainDelay, below: "-1ns", lowest: "0"},

		// The highest memory built with is the least that the most lanes take:
		// its own highest, 4 GiB, would really be allocated.
		{name: env.EnvAuthArgon2Memory, below: "7", lowest: "8", highest: "2040", above: "4194305"},
		{name: env.EnvAuthArgon2Iterations, below: "0", lowest: "1", highest: "1024", above: "1025"},
		{name: env.EnvAuthArgon2Parallelism, below: "0", lowest: "1", highest: "255", above: "256"},
		{name: env.EnvAuthArgon2SaltLength, below: "7", lowest: "8", highest: "64", above: "65"},
		{name: env.EnvAuthArgon2KeyLength, below: "15", lowest: "16", highest: "64", above: "65"},
		{name: env.EnvAuthHashConcurrency, below: "0", lowest: "1"},
		{name: env.EnvAuthSessionIdleTimeout, below: "0", lowest: "1ns"},
		{name: env.EnvAuthSessionAbsoluteTimeout, below: "999ms", lowest: "1s"},
		{name: env.EnvAuthLoginIPLimitCount, below: "0", lowest: "1"},
		{name: env.EnvAuthLoginIPLimitPeriod, below: "0", lowest: "1ns"},
		{name: env.EnvAuthLoginAccountLimitCount, below: "0", lowest: "1"},
		{name: env.EnvAuthLoginAccountLimitPeriod, below: "0", lowest: "1ns"},
		{name: env.EnvAuthRegisterIPLimitCount, below: "0", lowest: "1"},
		{name: env.EnvAuthRegisterIPLimitPeriod, below: "0", lowest: "1ns"},

		{name: env.EnvTelemetryClientErrorsUserLimitCount, below: "0", lowest: "1"},
		{name: env.EnvTelemetryClientErrorsUserLimitPeriod, below: "0", lowest: "1ns"},
		{name: env.EnvTelemetryClientErrorsIPLimitCount, below: "0", lowest: "1"},
		{name: env.EnvTelemetryClientErrorsIPLimitPeriod, below: "0", lowest: "1ns"},
		{name: env.EnvTelemetryClientErrorsServerLimitCount, below: "0", lowest: "1"},
		{name: env.EnvTelemetryClientErrorsServerLimitPeriod, below: "0", lowest: "1ns"},

		{name: env.EnvEventsStreamLimit, below: "0", lowest: "1"},
		{name: env.EnvEventsStreamLimitPerUser, below: "0", lowest: "1"},
	}
	lowest := map[string]string{env.EnvDBConnectionString: "postgres://localhost:5432/db"}
	for _, s := range settings {
		lowest[s.name] = s.lowest
	}
	// A setting without a highest value stays at its lowest.
	highest := maps.Clone(lowest)
	for _, s := range settings {
		if s.highest != "" {
			highest[s.name] = s.highest
		}
	}

	for _, tt := range []struct {
		name string
		vars map[string]string
	}{
		{name: "lowest", vars: lowest},
		{name: "highest", vars: highest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setEnv(t, tt.vars)
			ev, err := env.Load()
			if err != nil {
				t.Fatalf("load environment: %v", err)
			}

			log := slog.New(slog.DiscardHandler)
			dispatcher := dispatch.New(log)
			if _, err := identity.New(nil, dispatcher, identityConfig(&ev.AuthVars)); err != nil {
				t.Errorf("create identity service: %v", err)
			}
			if _, err := telemetry.New(log, telemetryConfig(&ev.TelemetryVars)); err != nil {
				t.Errorf("create telemetry service: %v", err)
			}
			s, err := events.New(log, dispatcher.Asker(), eventsConfig(&ev.EventsVars))
			if err != nil {
				t.Fatalf("create events service: %v", err)
			}
			s.Close()
		})
	}

	for _, s := range settings {
		for _, value := range []string{s.below, s.above} {
			if value == "" {
				continue
			}
			t.Run(s.name+"="+value, func(t *testing.T) {
				setEnv(t, lowest)
				t.Setenv(s.name, value)
				_, err := env.Load()
				if err == nil || !strings.HasPrefix(err.Error(), "parse env "+s.name+": ") {
					t.Errorf("load environment: got error %v, want %s rejected", err, s.name)
				}
			})
		}
	}
}

// setEnv sets each environment variable in vars for the test.
func setEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	for name, value := range vars {
		t.Setenv(name, value)
	}
}
