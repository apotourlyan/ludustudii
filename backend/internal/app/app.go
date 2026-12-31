// Package app is the composition root of the server binary. It loads the
// configuration, builds each part the binary serves and runs them as one
// process. It is the only package that knows every part. Each surface is
// built on its own and mounted on the request pipeline, and the process
// lifecycle lives in package server, so a part can move to its own binary with
// a new composition root rather than a rewrite.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"slices"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/server"
	"github.com/apotourlyan/ludustudii/internal/infra/apidocs"
	"github.com/apotourlyan/ludustudii/internal/infra/env"
	"github.com/apotourlyan/ludustudii/internal/infra/health"
	"github.com/apotourlyan/ludustudii/internal/infra/logging"
	"github.com/apotourlyan/ludustudii/internal/infra/rdb"
	"github.com/apotourlyan/ludustudii/internal/infra/spa"
	"github.com/apotourlyan/ludustudii/internal/jobs"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/password"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/events"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
	"github.com/apotourlyan/ludustudii/internal/services/lcards"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry"
)

// Run loads the environment and sets the default logger, loads the client app
// and, when APP_API_DOCS is set, the API reference, connects to the database,
// builds the identity, telemetry and events services from the environment,
// and the learning cards service, registers the services' events,
// subscriptions, answers and questions on one dispatcher and checks them,
// which stops the start when it fails (ADR 0066), and serves HTTP until the
// server fails or the process receives SIGINT or SIGTERM (see server.Run),
// running the services' periodic jobs meanwhile. The database is closed
// before Run returns.
func Run() (err error) {
	ev, err := env.Load()
	if err != nil {
		return fmt.Errorf("load environment: %w", err)
	}
	log, err := logging.New(logging.Config{
		Level:  ev.LogLevel,
		Format: ev.LogFormat,
		Output: os.Stdout,
	})
	if err != nil {
		return fmt.Errorf("create logger: %w", err)
	}
	slog.SetDefault(log)
	slog.LogAttrs(context.Background(), slog.LevelInfo, "Environment variables loaded", ev.LogAttrs()...)

	clientApp, err := spa.Load()
	if err != nil {
		return fmt.Errorf("load client app: %w", err)
	}
	var docs *apidocs.Docs
	if ev.AppAPIDocs {
		// The API keeps running without its reference when only the Scalar
		// bundle is missing, as in a checkout without frontend dependencies.
		// A binary built without the apidocs tag fails to start instead, since
		// enabling the reference for it is a deployment mistake.
		d, err := apidocs.Load()
		switch {
		case errors.Is(err, apidocs.ErrScriptNotEmbedded):
			slog.Warn("API reference disabled", "error", err)
		case err != nil:
			return fmt.Errorf("load api docs: %w", err)
		default:
			docs = d
			slog.Info("API reference enabled", "path", apidocs.Path)
		}
	}

	db, err := rdb.Connect(dbConfig(&ev.DBVars, ev.AppOperationTimeout))
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close database: %w", closeErr))
		}
	}()

	// Services talk only through the dispatcher (ADR 0066), which only this
	// package holds: each takes the role it sends with.
	dispatcher := dispatch.New(log)

	identity, err := identity.New(db, dispatcher, identityConfig(&ev.AuthVars, ev.AppOperationTimeout))
	if err != nil {
		return fmt.Errorf("create identity service: %w", err)
	}

	cards, err := lcards.New(db, dispatcher, lcards.Config{OperationTimeout: ev.AppOperationTimeout})
	if err != nil {
		return fmt.Errorf("create learning cards service: %w", err)
	}

	events, err := events.New(log, dispatcher.Asker(), eventsConfig(&ev.EventsVars))
	if err != nil {
		return fmt.Errorf("create events service: %w", err)
	}

	dispatcher.RegisterEvents(identity, cards)
	dispatcher.RegisterSubscriptions(events)
	dispatcher.RegisterAnswers(identity, cards)
	dispatcher.RegisterQuestions(events)
	if err := dispatcher.Check(); err != nil {
		return fmt.Errorf("check service interactions: %w", err)
	}

	telemetry, err := telemetry.New(log, telemetryConfig(&ev.TelemetryVars))
	if err != nil {
		return fmt.Errorf("create telemetry service: %w", err)
	}

	runner, err := jobs.NewRunner(log, slices.Concat(identity.PeriodicJobs(), cards.PeriodicJobs()), jobs.Config{RunTimeout: ev.AppOperationTimeout})
	if err != nil {
		return fmt.Errorf("create jobs runner: %w", err)
	}

	readiness := health.NewState(log, db)
	handler := newHandler(log, parts{
		identity:         identity,
		lcards:           cards,
		telemetry:        telemetry,
		events:           events,
		readiness:        readiness,
		clientApp:        clientApp,
		docs:             docs,
		operationTimeout: ev.AppOperationTimeout,
	})

	slog.Info("Starting HTTP server", "port", ev.AppPort)
	// server.Run returns only after its tasks have returned, so the jobs
	// runner stops before the deferred db.Close runs (ADR 0051).
	return server.Run(handler, serverConfig(&ev.AppVars, readiness, events, runner))
}

// serverConfig returns the server's configuration: its address, timeouts and
// drain delay from the APP_ variables in vars, and the parts it calls as it
// runs, which package server doesn't know. Readiness fails as draining
// begins, and runner's jobs run for the server's lifetime. Every event
// stream ends as shutdown begins: a stream never goes idle, so shutdown
// would otherwise wait it out until its timeout (ADR 0065).
func serverConfig(
	vars *env.AppVars, readiness *health.State, streams *events.Service, runner *jobs.Runner,
) server.Config {
	return server.Config{
		Address:         net.JoinHostPort("", vars.AppPort),
		ReadTimeout:     vars.AppReadTimeout,
		WriteTimeout:    vars.AppWriteTimeout,
		IdleTimeout:     vars.AppIdleTimeout,
		OnDrain:         readiness.MarkStopping,
		DrainDelay:      vars.AppShutdownDrainDelay,
		OnShutdown:      []func(){streams.Close},
		ShutdownTimeout: vars.AppShutdownTimeout,
		Tasks:           []func(context.Context){runner.Run},
	}
}

// dbConfig returns the database's configuration from the DB_ variables in
// vars, with operationTimeout as its ConnectTimeout (ADR 0077).
func dbConfig(vars *env.DBVars, operationTimeout time.Duration) rdb.Config {
	return rdb.Config{
		ConnectionString: vars.DBConnectionString,
		MaxOpenConns:     vars.DBMaxOpenConns,
		MaxIdleConns:     vars.DBMaxIdleConns,
		ConnMaxLifetime:  vars.DBConnMaxLifetime,
		ConnMaxIdleTime:  vars.DBConnMaxIdleTime,
		StatementTimeout: vars.DBStatementTimeout,
		ConnectTimeout:   operationTimeout,
	}
}

// identityConfig returns the identity service's configuration from the AUTH_
// variables in vars, with operationTimeout as its OperationTimeout (ADR 0077).
func identityConfig(vars *env.AuthVars, operationTimeout time.Duration) identity.Config {
	return identity.Config{
		Argon2: password.Params{
			Memory:      vars.AuthArgon2Memory,
			Iterations:  vars.AuthArgon2Iterations,
			Parallelism: vars.AuthArgon2Parallelism,
			SaltLength:  vars.AuthArgon2SaltLength,
			KeyLength:   vars.AuthArgon2KeyLength,
		},
		HashConcurrency:        vars.AuthHashConcurrency,
		SessionIdleTimeout:     vars.AuthSessionIdleTimeout,
		SessionAbsoluteTimeout: vars.AuthSessionAbsoluteTimeout,
		OperationTimeout:       operationTimeout,
		LoginIPLimit: ratelimit.Limit{
			Count: vars.AuthLoginIPLimitCount,
			Per:   vars.AuthLoginIPLimitPeriod,
		},
		LoginAccountLimit: ratelimit.Limit{
			Count: vars.AuthLoginAccountLimitCount,
			Per:   vars.AuthLoginAccountLimitPeriod,
		},
		RegisterIPLimit: ratelimit.Limit{
			Count: vars.AuthRegisterIPLimitCount,
			Per:   vars.AuthRegisterIPLimitPeriod,
		},
	}
}

// telemetryConfig returns the telemetry service's configuration from the
// TELEMETRY_ variables in vars.
func telemetryConfig(vars *env.TelemetryVars) telemetry.Config {
	return telemetry.Config{
		ClientErrorsUserLimit: ratelimit.Limit{
			Count: vars.TelemetryClientErrorsUserLimitCount,
			Per:   vars.TelemetryClientErrorsUserLimitPeriod,
		},
		ClientErrorsIPLimit: ratelimit.Limit{
			Count: vars.TelemetryClientErrorsIPLimitCount,
			Per:   vars.TelemetryClientErrorsIPLimitPeriod,
		},
		ClientErrorsServerLimit: ratelimit.Limit{
			Count: vars.TelemetryClientErrorsServerLimitCount,
			Per:   vars.TelemetryClientErrorsServerLimitPeriod,
		},
	}
}

// eventsConfig returns the events service's configuration from the EVENTS_
// variables in vars.
func eventsConfig(vars *env.EventsVars) events.Config {
	return events.Config{
		StreamLimit:        vars.EventsStreamLimit,
		StreamLimitPerUser: vars.EventsStreamLimitPerUser,
	}
}
