// Package identity provides accounts (ADR 0046). Each endpoint lives in its
// own subpackage with a Handler and a Store; shared rules are in domain.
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

// RegisterRoutes registers the identity endpoints, hashing new passwords with
// hasher:
//
//	POST /api/users  register (register)
func RegisterRoutes(api *httpkit.API, db *sql.DB, hasher *password.Hasher) {
	r := register.NewHandler(register.NewStore(db), hasher)

	api.HandleFunc("POST "+domain.UsersPath, r.Handle)
}
