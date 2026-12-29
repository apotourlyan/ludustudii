// Package identity provides accounts and sessions (ADRs 0046 and 0047).
// app.Run builds the service with New from its Config, routes.go registers
// its endpoints and builds the middleware that authenticates API requests
// and extends their sessions, and jobs.go declares its periodic jobs (ADR
// 0051). Each endpoint lives in its own subpackage with a Handler and a
// Store, which holds the endpoint's SQL. So do the session lookup in
// authenticate and the recording of its use in extendsession, whose
// Handlers Authenticate and ExtendSession adapt into route middleware, and
// the deletion of expired sessions in cleanup, whose Handler runs as a job.
// The rules they share, such as the session policy and cookie, are in
// domain.
//
// Other services never import this package: they read the authenticated user
// through kit/authn, which the authenticate handler fills in, and take what
// else identity offers from its contract, through kit/dispatch (ADR 0066).
// publishes.go declares the events it publishes, and answers.go the
// questions it answers, each answered in a subpackage, such as
// sessionactive.
package identity

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/check"
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/password"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

// Config is what the service is configured with.
type Config struct {
	Argon2                 password.Params
	HashConcurrency        int
	SessionIdleTimeout     time.Duration
	SessionAbsoluteTimeout time.Duration
	// SessionLookupTimeout is how long the service may look up a session,
	// to authenticate a request or to answer whether it's active (ADR 0077).
	SessionLookupTimeout time.Duration
	LoginIPLimit         ratelimit.Limit
	LoginAccountLimit    ratelimit.Limit
	RegisterIPLimit      ratelimit.Limit
}

// Service holds the dependencies the identity endpoints share.
type Service struct {
	db                   *sql.DB
	hasher               *password.Hasher
	policy               domain.SessionPolicy
	sessionLookupTimeout time.Duration
	loginIPLimit         *ratelimit.Keyed
	loginAccountLimit    *ratelimit.Keyed
	registerIPLimit      *ratelimit.Keyed
	events               dispatch.Publisher
}

// New builds the service on db from cfg: the password hasher, which hashes
// with cfg.Argon2 and at most cfg.HashConcurrency at a time, the session
// policy, and the limiters (ADR 0048): of login attempts per client IP,
// which applies cfg.LoginIPLimit, of failed logins per account, which
// applies cfg.LoginAccountLimit, and of registrations per client IP, which
// applies cfg.RegisterIPLimit. Each lookup of a session may take
// cfg.SessionLookupTimeout, which must be positive. The endpoints and the
// cleanup job publish each session they delete to events, as a
// contract.SessionDeleted. It reports each part that can't be built, joined
// when several fail. It panics when events is nil: that's a wiring error,
// not configuration.
func New(db *sql.DB, events dispatch.Publisher, cfg Config) (*Service, error) {
	if events == nil {
		panic("identity.New: events is nil")
	}
	var errs []error
	hasher, err := password.NewHasher(cfg.Argon2, cfg.HashConcurrency)
	if err != nil {
		errs = append(errs, fmt.Errorf("create password hasher: %w", err))
	}
	policy, err := domain.NewSessionPolicy(cfg.SessionIdleTimeout, cfg.SessionAbsoluteTimeout)
	if err != nil {
		errs = append(errs, fmt.Errorf("create session policy: %w", err))
	}
	if err := check.Value("session lookup timeout", cfg.SessionLookupTimeout, check.Positive); err != nil {
		errs = append(errs, err)
	}
	loginIPLimit, err := ratelimit.NewKeyed(cfg.LoginIPLimit)
	if err != nil {
		errs = append(errs, fmt.Errorf("create login IP limiter: %w", err))
	}
	loginAccountLimit, err := ratelimit.NewKeyed(cfg.LoginAccountLimit)
	if err != nil {
		errs = append(errs, fmt.Errorf("create login account limiter: %w", err))
	}
	registerIPLimit, err := ratelimit.NewKeyed(cfg.RegisterIPLimit)
	if err != nil {
		errs = append(errs, fmt.Errorf("create register IP limiter: %w", err))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Service{
		db:                   db,
		hasher:               hasher,
		policy:               policy,
		sessionLookupTimeout: cfg.SessionLookupTimeout,
		loginIPLimit:         loginIPLimit,
		loginAccountLimit:    loginAccountLimit,
		registerIPLimit:      registerIPLimit,
		events:               events,
	}, nil
}
