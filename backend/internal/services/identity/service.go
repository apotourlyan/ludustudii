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
// domain. The service reports each session it deletes for a request to a
// SessionListener.
//
// Other services never import this package: they read the authenticated user
// through kit/authn, which the authenticate handler fills in.
package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/password"
	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

// SessionListener is told of each session the service deletes for a
// request: the one a logout ends, and the one a login or a registration
// replaces. The events service is one, which ends the session's streams
// (ADR 0065). It's told once the session is deleted, with a context the
// client's leaving doesn't cancel, and has no error to return, so it can't
// fail the request. The expired sessions the cleanup job deletes aren't
// reported.
type SessionListener interface {
	OnSessionDeleted(ctx context.Context, userID, sessionID string)
}

// Config is what the service is configured with.
type Config struct {
	Argon2                 password.Params
	HashConcurrency        int
	SessionIdleTimeout     time.Duration
	SessionAbsoluteTimeout time.Duration
	LoginIPLimit           ratelimit.Limit
	LoginAccountLimit      ratelimit.Limit
	RegisterIPLimit        ratelimit.Limit
}

// Service holds the dependencies the identity endpoints share.
type Service struct {
	db                *sql.DB
	hasher            *password.Hasher
	policy            domain.SessionPolicy
	loginIPLimit      *ratelimit.Keyed
	loginAccountLimit *ratelimit.Keyed
	registerIPLimit   *ratelimit.Keyed
	sessionListener   SessionListener
}

// New builds the service on db from cfg: the password hasher, which hashes
// with cfg.Argon2 and at most cfg.HashConcurrency at a time, the session
// policy, and the limiters (ADR 0048): of login attempts per client IP,
// which applies cfg.LoginIPLimit, of failed logins per account, which
// applies cfg.LoginAccountLimit, and of registrations per client IP, which
// applies cfg.RegisterIPLimit. The endpoints report each session they
// delete to sessionListener. It reports each part that can't be built,
// joined when several fail. It panics when sessionListener is nil: that's a
// wiring error, not configuration.
func New(db *sql.DB, sessionListener SessionListener, cfg Config) (*Service, error) {
	if sessionListener == nil {
		panic("identity.New: sessionListener is nil")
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
		db:                db,
		hasher:            hasher,
		policy:            policy,
		loginIPLimit:      loginIPLimit,
		loginAccountLimit: loginAccountLimit,
		registerIPLimit:   registerIPLimit,
		sessionListener:   sessionListener,
	}, nil
}
