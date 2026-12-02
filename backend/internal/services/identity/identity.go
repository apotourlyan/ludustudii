// Package identity provides accounts and sessions (ADRs 0046 and 0047).
// app.Run builds the service with New from its Config, and routes.go
// registers its endpoints. Each endpoint lives in its own subpackage with a
// Handler and a Store; sessions holds the session machinery the endpoints
// share; shared rules are in domain.
//
// Other services never import this package.
package identity

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/password"
	"github.com/apotourlyan/ludustudii/internal/services/identity/sessions"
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
	policy sessions.Policy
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
	policy, err := sessions.NewPolicy(cfg.SessionIdleTimeout, cfg.SessionAbsoluteTimeout)
	if err != nil {
		errs = append(errs, fmt.Errorf("create session policy: %w", err))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Service{db: db, hasher: hasher, policy: policy}, nil
}
