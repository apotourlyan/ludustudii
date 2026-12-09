package telemetry

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/clienterrors"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/domain"
)

// RegisterRoutes registers the telemetry endpoints on api:
//
//	POST /api/client-errors  report client app errors (clienterrors), public
//
// Public routes are open to anonymous requests; this one uses the session
// when the request has one.
func (s *Service) RegisterRoutes(api *httpkit.API) {
	ce := clienterrors.NewHandler(s.log, clienterrors.NewLimits(
		s.log, s.clientErrorsUser, s.clientErrorsIP, s.clientErrorsServer,
	))

	api.HandlePublicFunc("POST "+domain.ClientErrorsPath, ce.Handle)
}
