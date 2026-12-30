// Package identitytest builds the identity service for tests. It is apart
// from testkit because the identity store tests import testkit, which would
// then import them back.
package identitytest

import (
	"database/sql"
	"runtime"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/infra/env"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/password"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
)

// Argon2 are the argon2id parameters of the service New builds, cheap enough
// to keep tests fast.
var Argon2 = password.Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}

// Config returns the configuration of the service New builds: the Argon2
// parameters, a hashing slot per CPU so a test never waits for one, the
// default session timeouts, a minute to answer a question or authenticate a
// request, and login and registration limits so generous that no test reaches
// them, since every test registers and logs in from the same address. Tests of
// a limit set a low one on the returned value.
func Config() identity.Config {
	generous := ratelimit.Limit{Count: 1_000_000, Per: time.Second}
	return identity.Config{
		Argon2:                 Argon2,
		HashConcurrency:        runtime.NumCPU(),
		SessionIdleTimeout:     env.DefaultAuthSessionIdleTimeout,
		SessionAbsoluteTimeout: env.DefaultAuthSessionAbsoluteTimeout,
		OperationTimeout:       time.Minute,
		LoginIPLimit:           generous,
		LoginAccountLimit:      generous,
		RegisterIPLimit:        generous,
	}
}

// New returns the identity service on db, built from Config, which
// publishes its events to the publisher events. It fails the test if the
// service can't be built.
func New(t *testing.T, db *sql.DB, events dispatch.Publisher) *identity.Service {
	t.Helper()
	return NewWith(t, db, events, Config())
}

// NewWith returns the identity service on db, built from cfg, such as
// Config's with a short session timeout, which publishes its events to the
// publisher events. It fails the test if the service can't be built.
func NewWith(t *testing.T, db *sql.DB, events dispatch.Publisher, cfg identity.Config) *identity.Service {
	t.Helper()
	s, err := identity.New(db, events, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
