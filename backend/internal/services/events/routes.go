package events

import (
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
	"github.com/apotourlyan/ludustudii/internal/services/events/stream"
)

// RegisterRoutes registers the events endpoint on router:
//
//	GET /api/events  stream the current user's changes (stream)
//
// GET also serves HEAD. The route requires a session without extending it
// (ADR 0065). A stream stays open while its tab does, unused, and
// reconnects on its own, so if it extended its session, an idle session
// would never expire while a tab is open. It's therefore registered as a
// background route, whose middleware answers a request without a session with
// 401 unauthenticated, and has no step that extends the session.
func (s *Service) RegisterRoutes(router *httpkit.Router) {
	h := stream.NewHandler(s.log, s.broker, s.isSessionActive, s.latestChange, s.endSession, sse.Config{
		Retry:        domain.RetryDelay,
		Heartbeat:    domain.HeartbeatInterval,
		WriteTimeout: domain.WriteTimeout,
	})

	router.HandleBackgroundFunc("GET "+domain.EventsPath, h.Handle)
}
