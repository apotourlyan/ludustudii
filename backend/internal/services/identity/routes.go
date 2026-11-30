// Package identity provides accounts (ADR 0046). Each endpoint lives in its
// own subpackage with a Handler and a Store; rules are in domain.
//
// Other services never import this package.
package identity

import (
	"database/sql"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/password"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity/register"
)

// passwordParams are the argon2id parameters of new hashes, OWASP's minimum
// recommendation.
var passwordParams = password.Params{Memory: 19456, Iterations: 2, Parallelism: 1, SaltLength: 16, KeyLength: 32}

// Service is the identity service's routes.
type Service struct {
	register *register.Handler
}

// New builds the identity service on db.
func New(db *sql.DB) *Service {
	return &Service{
		register: register.NewHandler(register.NewStore(db), password.NewHasher(passwordParams)),
	}
}

// RegisterRoutes registers the identity endpoints:
//
//	POST /api/users  register (register)
func (s *Service) RegisterRoutes(api *httpkit.API) {
	api.HandleFunc("POST "+domain.UsersPath, s.register.Handle)
}
