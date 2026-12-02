// Package identitytest builds the identity service for tests. It is apart
// from testkit because the identity store tests import testkit, which would
// then import them back.
package identitytest

import (
	"database/sql"
	"runtime"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/infra/env"
	"github.com/apotourlyan/ludustudii/internal/kit/password"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
)

// Argon2 are the argon2id parameters of the service New builds, cheap enough
// to keep tests fast.
var Argon2 = password.Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}

// New returns the identity service on db with the Argon2 parameters, a
// hashing slot per CPU so a test never waits for one, and the default
// session timeouts. It fails the test if the service can't be built.
func New(t *testing.T, db *sql.DB) *identity.Service {
	t.Helper()
	s, err := identity.New(db, identity.Config{
		Argon2:                 Argon2,
		HashConcurrency:        runtime.NumCPU(),
		SessionIdleTimeout:     env.DefaultAuthSessionIdleTimeout,
		SessionAbsoluteTimeout: env.DefaultAuthSessionAbsoluteTimeout,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
