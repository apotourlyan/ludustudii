// Package identity provides accounts and sessions (ADRs 0046 and 0047).
// app.Run builds the service with New from its Config, and routes.go
// registers its endpoints. Each endpoint lives in its own subpackage with a
// Handler and a Store, which holds the endpoint's SQL; the rules the
// endpoints share, such as the session policy and cookie, are in domain.
//
// Other services never import this package.
package identity

import (
	"context"
	"crypto/rand"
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
	db        *sql.DB
	hasher    *password.Hasher
	dummyHash string
	policy    domain.SessionPolicy
}

// New builds the service on db from cfg: the password hasher, which hashes
// with cfg.Argon2 and at most cfg.HashConcurrency at a time; the dummy hash,
// the hasher's hash of a random password nobody knows, which a login for an
// unknown email verifies so that it takes as long as a wrong password (ADR
// 0046); and the session policy. The dummy hash is made only once the hasher
// is built. New reports each part that can't be built, joined when several
// fail.
func New(db *sql.DB, cfg Config) (*Service, error) {
	var errs []error
	var dummyHash string
	hasher, err := password.NewHasher(cfg.Argon2, cfg.HashConcurrency)
	if err != nil {
		errs = append(errs, fmt.Errorf("create password hasher: %w", err))
	} else if dummyHash, err = hasher.Hash(context.Background(), rand.Text()); err != nil {
		errs = append(errs, fmt.Errorf("create dummy hash: %w", err))
	}
	policy, err := domain.NewSessionPolicy(cfg.SessionIdleTimeout, cfg.SessionAbsoluteTimeout)
	if err != nil {
		errs = append(errs, fmt.Errorf("create session policy: %w", err))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Service{db: db, hasher: hasher, dummyHash: dummyHash, policy: policy}, nil
}
