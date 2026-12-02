package identity

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
	"github.com/apotourlyan/ludustudii/internal/services/identity/login"
	"github.com/apotourlyan/ludustudii/internal/services/identity/register"
	"github.com/apotourlyan/ludustudii/internal/services/identity/sessions"
)

// RegisterRoutes registers the identity endpoints on api:
//
//	POST /api/users     register (register)
//	POST /api/sessions  log in (login)
func (s *Service) RegisterRoutes(api *httpkit.API) {
	sm := sessions.NewManager(sessions.NewPostgres(s.db), s.policy)
	r := register.NewHandler(register.NewStore(s.db), s.hasher)
	l := login.NewHandler(login.NewStore(s.db), s.hasher, sm)

	api.HandleFunc("POST "+domain.UsersPath, r.Handle)
	api.HandleFunc("POST "+domain.SessionsPath, l.Handle)
}
