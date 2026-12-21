package events

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
	"github.com/apotourlyan/ludustudii/internal/services/events/stream"
)

// RegisterRoutes registers the events endpoint on api:
//
//	GET /api/events  stream the current user's changes (stream)
//
// GET also serves HEAD. The route requires a session without extending it
// (ADR 0065). A stream stays open while its tab does, unused, and
// reconnects on its own, so if it extended its session, an idle session
// would never expire while a tab is open. It's therefore registered as a
// background route, which runs the API's Protected middleware, answering a
// request without a session with 401 unauthenticated, and skips its Active
// middleware, which would extend the session.
func (s *Service) RegisterRoutes(api *httpkit.API) {
	h := stream.NewHandler(s.log, s.broker, s.isSessionActive, s.sessionEndedEncoded, sse.Options{
		Retry:        domain.RetryDelay,
		Heartbeat:    domain.HeartbeatInterval,
		WriteTimeout: domain.WriteTimeout,
	})

	api.HandleBackgroundFunc("GET "+domain.EventsPath, h.Handle)
}
