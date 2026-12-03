package identity

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/authenticate"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity/login"
	"github.com/apotourlyan/ludustudii/internal/services/identity/me"
	"github.com/apotourlyan/ludustudii/internal/services/identity/register"
)

// RegisterRoutes registers the identity endpoints on api:
//
//	POST /api/users     register and log in (register)
//	GET  /api/users/me  the current user (me)
//	POST /api/sessions  log in (login)
//
// GET also serves HEAD.
func (s *Service) RegisterRoutes(api *httpkit.API) {
	r := register.NewHandler(register.NewStore(s.db), s.hasher, s.policy)
	l := login.NewHandler(login.NewStore(s.db), s.hasher, s.policy)
	m := me.NewHandler(me.NewStore(s.db))

	api.HandleFunc("POST "+domain.UsersPath, r.Handle)
	api.HandleFunc("GET "+domain.CurrentUserPath, m.Handle)
	api.HandleFunc("POST "+domain.SessionsPath, l.Handle)
}

// Authenticate returns the route middleware that resolves every API
// request's session cookie into the user for authn.UserID, extending the
// session while it's used. It is authenticate.Handler adapted with
// httpkit.Before, so store errors go to onError and the route doesn't run.
func (s *Service) Authenticate(onError httpkit.ErrorHandler) httpkit.Middleware {
	h := authenticate.NewHandler(authenticate.NewStore(s.db), s.policy)
	return httpkit.Before(h.Handle, onError)
}
