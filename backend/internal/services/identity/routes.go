// Package identity provides accounts and sessions (ADRs 0046 and 0047). Each
// endpoint lives in its own subpackage with a Handler and a Store; sessions
// holds the session machinery the endpoints share; shared rules are in
// domain.
//
// Other services never import this package.
package identity

import (
	"database/sql"

	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/password"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity/login"
	"github.com/apotourlyan/ludustudii/internal/services/identity/register"
	"github.com/apotourlyan/ludustudii/internal/services/identity/sessions"
)

// RegisterRoutes registers the identity endpoints, hashing and verifying
// passwords with hasher and keeping sessions in db under policy:
//
//	POST /api/users     register (register)
//	POST /api/sessions  log in (login)
func RegisterRoutes(api *httpkit.API, db *sql.DB, hasher *password.Hasher, policy sessions.Policy) {
	sm := sessions.NewManager(sessions.NewPostgres(db), policy)
	r := register.NewHandler(register.NewStore(db), hasher)
	l := login.NewHandler(login.NewStore(db), hasher, sm)

	api.HandleFunc("POST "+domain.UsersPath, r.Handle)
	api.HandleFunc("POST "+domain.SessionsPath, l.Handle)
}
