package identity

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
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
