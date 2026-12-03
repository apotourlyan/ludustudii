// Package identity provides accounts and sessions (ADRs 0046 and 0047).
// app.Run builds the service with New from its Config, and routes.go
// registers its endpoints and builds the middleware that authenticates API
// requests. Each endpoint lives in its own subpackage with a Handler and a
// Store, which holds the endpoint's SQL. So does the session lookup in
// authenticate, whose Handler Authenticate adapts into route middleware. The
// rules they share, such as the session policy and cookie, are in domain.
//
// Other services never import this package: they read the authenticated user
// through kit/authn, which the authenticate handler fills in.
package identity

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/password"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

// Config is what the service is configured with.
type Config struct {
	Argon2                 password.Params
	HashConcurrency        int
	SessionIdleTimeout     time.Duration
	SessionAbsoluteTimeout time.Duration
}

// Service holds the dependencies the identity endpoints share.
type Service struct {
	db     *sql.DB
	hasher *password.Hasher
	policy domain.SessionPolicy
}

// New builds the service on db from cfg: the password hasher, which hashes
// with cfg.Argon2 and at most cfg.HashConcurrency at a time, and the session
// policy. It reports each part that can't be built, joined when both fail.
func New(db *sql.DB, cfg Config) (*Service, error) {
	var errs []error
	hasher, err := password.NewHasher(cfg.Argon2, cfg.HashConcurrency)
	if err != nil {
		errs = append(errs, fmt.Errorf("create password hasher: %w", err))
	}
	policy, err := domain.NewSessionPolicy(cfg.SessionIdleTimeout, cfg.SessionAbsoluteTimeout)
	if err != nil {
		errs = append(errs, fmt.Errorf("create session policy: %w", err))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Service{db: db, hasher: hasher, policy: policy}, nil
}
