package telemetry

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/clienterrors"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/domain"
)

// RegisterRoutes registers the telemetry endpoints on router:
//
//	POST /api/client-errors  report client app errors (clienterrors), public
//
// Public routes are open to anonymous requests; this one uses the session
// when the request has one. Its body is limited to domain.MaxBodyBytes,
// below the server-wide limit: past it the route answers 413
// payload_too_large, before the handler runs for a declared length.
func (s *Service) RegisterRoutes(router *httpkit.Router) {
	ce := clienterrors.NewHandler(s.log, s.clientErrorsClient, s.clientErrorsServer)

	router.HandlePublicFunc("POST "+domain.ClientErrorsPath, ce.Handle, httpkit.BodyLimit(domain.MaxBodyBytes))
}
