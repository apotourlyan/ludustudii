package identity

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/authenticate"
	"github.com/apotourlyan/ludustudii/internal/services/identity/currentsession"
	"github.com/apotourlyan/ludustudii/internal/services/identity/currentuser"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity/extendsession"
	"github.com/apotourlyan/ludustudii/internal/services/identity/login"
	"github.com/apotourlyan/ludustudii/internal/services/identity/logout"
	"github.com/apotourlyan/ludustudii/internal/services/identity/register"
)

// RegisterRoutes registers the identity endpoints on router:
//
//	POST   /api/users             register (register), public, logged out only
//	GET    /api/users/current     the current user (currentuser)
//	POST   /api/sessions          log in (login), public
//	GET    /api/sessions/current  the current session (currentsession)
//	DELETE /api/sessions/current  log out (logout), public
//
// GET also serves HEAD. Public routes are open to anonymous requests; the
// others require a session.
func (s *Service) RegisterRoutes(router *httpkit.Router) {
	r := register.NewHandler(register.NewStore(s.db), s.hasher, s.registerIPLimit)
	l := login.NewHandler(login.NewStore(s.db), s.hasher, s.policy, login.Limits{
		PerIP:      s.loginIPLimit,
		PerAccount: s.loginAccountLimit,
	}, s.events)
	lo := logout.NewHandler(logout.NewStore(s.db), s.events)
	cu := currentuser.NewHandler(currentuser.NewStore(s.db))
	cs := currentsession.NewHandler(currentsession.NewStore(s.db), s.policy)

	router.HandlePublicFunc("POST "+domain.UsersPath, r.Handle)
	router.HandleFunc("GET "+domain.CurrentUserPath, cu.Handle)
	router.HandlePublicFunc("POST "+domain.SessionsPath, l.Handle)
	router.HandleFunc("GET "+domain.CurrentSessionPath, cs.Handle)
	router.HandlePublicFunc("DELETE "+domain.CurrentSessionPath, lo.Handle)
}

// Authenticate returns the route middleware that resolves every API
// request's session cookie into the user for authn.UserID, without
// recording its use: ExtendSession does, on the routes that require a
// session (ADR 0079). It is authenticate.Handler's Handle adapted with
// httpkit.BeforeWithin, so a store error is returned and the route doesn't
// run. It has the service's operation timeout for itself, which ends with
// it: an event stream's request has no limit of its own, and must not get
// this one (ADR 0077).
func (s *Service) Authenticate() httpkit.RouteMiddleware {
	h := authenticate.NewHandler(authenticate.NewStore(s.db), s.policy)
	return httpkit.BeforeWithin(s.operationTimeout, h.Handle)
}

// ExtendSession returns the route middleware that records the use of the
// session Authenticate resolved, at most once per
// domain.SessionTouchInterval, which extends its idle expiry. It runs after
// Authenticate, on the routes whose requests are the user's activity, so
// public routes, such as client error reports, and background ones, such
// as the event stream, don't keep an idle session alive. It is
// extendsession.Handler's Handle adapted with httpkit.Before, so a store
// error is returned and the route doesn't run.
func (s *Service) ExtendSession() httpkit.RouteMiddleware {
	h := extendsession.NewHandler(extendsession.NewStore(s.db))
	return httpkit.Before(h.Handle)
}
