package identity

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/authenticate"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity/login"
	"github.com/apotourlyan/ludustudii/internal/services/identity/register"
)

// RegisterRoutes registers the identity endpoints on api:
//
//	POST /api/users     register and log in (register)
//	POST /api/sessions  log in (login)
func (s *Service) RegisterRoutes(api *httpkit.API) {
	r := register.NewHandler(register.NewStore(s.db), s.hasher, s.policy)
	l := login.NewHandler(login.NewStore(s.db), s.hasher, s.policy)

	api.HandleFunc("POST "+domain.UsersPath, r.Handle)
	api.HandleFunc("POST "+domain.SessionsPath, l.Handle)
}

// Authenticate returns the middleware that resolves every API request's
// session cookie into the user for authn.UserID, extending the session while
// it's used and reporting store errors to onError (see authenticate).
func (s *Service) Authenticate(onError httpkit.ErrorHandler) httpkit.Middleware {
	return authenticate.NewMiddleware(authenticate.NewStore(s.db), s.policy, onError).Wrap
}
