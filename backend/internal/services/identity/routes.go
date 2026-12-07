package identity

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/authenticate"
	"github.com/apotourlyan/ludustudii/internal/services/identity/currentsession"
	"github.com/apotourlyan/ludustudii/internal/services/identity/currentuser"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity/login"
	"github.com/apotourlyan/ludustudii/internal/services/identity/logout"
	"github.com/apotourlyan/ludustudii/internal/services/identity/register"
)

// RegisterRoutes registers the identity endpoints on api:
//
//	POST   /api/users             register and log in (register), public
//	GET    /api/users/current     the current user (currentuser)
//	POST   /api/sessions          log in (login), public
//	GET    /api/sessions/current  the current session (currentsession)
//	DELETE /api/sessions/current  log out (logout), public
//
// GET also serves HEAD. Public routes are open to anonymous requests; the
// others require a session.
func (s *Service) RegisterRoutes(api *httpkit.API) {
	r := register.NewHandler(register.NewStore(s.db), s.hasher, s.policy, s.registerIPLimit)
	l := login.NewHandler(login.NewStore(s.db), s.hasher, s.policy, login.Limits{
		PerIP:      s.loginIPLimit,
		PerAccount: s.loginAccountLimit,
	})
	lo := logout.NewHandler(logout.NewStore(s.db))
	cu := currentuser.NewHandler(currentuser.NewStore(s.db))
	cs := currentsession.NewHandler(currentsession.NewStore(s.db), s.policy)

	api.HandlePublicFunc("POST "+domain.UsersPath, r.Handle)
	api.HandleFunc("GET "+domain.CurrentUserPath, cu.Handle)
	api.HandlePublicFunc("POST "+domain.SessionsPath, l.Handle)
	api.HandleFunc("GET "+domain.CurrentSessionPath, cs.Handle)
	api.HandlePublicFunc("DELETE "+domain.CurrentSessionPath, lo.Handle)
}

// Authenticate returns the route middleware that resolves every API
// request's session cookie into the user for authn.UserID, extending the
// session while it's used. It is authenticate.Handler adapted with
// httpkit.Before, so store errors go to onError and the route doesn't run.
func (s *Service) Authenticate(onError httpkit.ErrorHandler) httpkit.Middleware {
	h := authenticate.NewHandler(authenticate.NewStore(s.db), s.policy)
	return httpkit.Before(h.Handle, onError)
}
