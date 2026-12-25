//go:build unit

package app

import (
	"log/slog"
	"maps"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/infra/env"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/events"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry"
)

// Every value env accepts is one the services accept: they build from the
// lowest and the highest values Load takes, so env's checks can't become
// looser than the constructors' unnoticed.
func TestServicesBuildFromBoundsOfSettings(t *testing.T) {
	lowest := map[string]string{
		env.EnvDBConnectionString: "postgres://localhost:5432/db",
		env.EnvDBMaxOpenConns:     "1",
		env.EnvDBMaxIdleConns:     "1",
		env.EnvDBConnMaxLifetime:  "1ns",
		env.EnvDBConnMaxIdleTime:  "1ns",
		env.EnvDBStatementTimeout: "0",

		env.EnvAppPort:               "1",
		env.EnvAppReadTimeout:        "1ns",
		env.EnvAppWriteTimeout:       "1ns",
		env.EnvAppIdleTimeout:        "1ns",
		env.EnvAppShutdownTimeout:    "1ns",
		env.EnvAppShutdownDrainDelay: "0",

		env.EnvAuthArgon2Memory:            "8",
		env.EnvAuthArgon2Iterations:        "1",
		env.EnvAuthArgon2Parallelism:       "1",
		env.EnvAuthArgon2SaltLength:        "8",
		env.EnvAuthArgon2KeyLength:         "16",
		env.EnvAuthHashConcurrency:         "1",
		env.EnvAuthSessionIdleTimeout:      "1ns",
		env.EnvAuthSessionAbsoluteTimeout:  "1s",
		env.EnvAuthLoginIPLimitCount:       "1",
		env.EnvAuthLoginIPLimitPeriod:      "1ns",
		env.EnvAuthLoginAccountLimitCount:  "1",
		env.EnvAuthLoginAccountLimitPeriod: "1ns",
		env.EnvAuthRegisterIPLimitCount:    "1",
		env.EnvAuthRegisterIPLimitPeriod:   "1ns",

		env.EnvTelemetryClientErrorsUserLimitCount:    "1",
		env.EnvTelemetryClientErrorsUserLimitPeriod:   "1ns",
		env.EnvTelemetryClientErrorsIPLimitCount:      "1",
		env.EnvTelemetryClientErrorsIPLimitPeriod:     "1ns",
		env.EnvTelemetryClientErrorsServerLimitCount:  "1",
		env.EnvTelemetryClientErrorsServerLimitPeriod: "1ns",

		env.EnvEventsStreamLimit:        "1",
		env.EnvEventsStreamLimitPerUser: "1",
	}
	// Only these have a highest value; the others stay at their lowest. The
	// memory is the least that many lanes take: its own highest, 4 GiB, would
	// really be allocated.
	highest := maps.Clone(lowest)
	maps.Copy(highest, map[string]string{
		env.EnvAppPort:               "65535",
		env.EnvAuthArgon2Memory:      "2040",
		env.EnvAuthArgon2Iterations:  "1024",
		env.EnvAuthArgon2Parallelism: "255",
		env.EnvAuthArgon2SaltLength:  "64",
		env.EnvAuthArgon2KeyLength:   "64",
	})

	for _, tt := range []struct {
		name string
		vars map[string]string
	}{
		{name: "lowest", vars: lowest},
		{name: "highest", vars: highest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for name, value := range tt.vars {
				t.Setenv(name, value)
			}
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
}
