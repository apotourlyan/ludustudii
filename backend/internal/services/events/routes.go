package events

import (
	"github.com/apotourlyan/ludustudii/internal/kit/authn"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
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
// would never expire while a tab is open. It's therefore registered as
// public, which skips the API's Protected middleware and ExtendSession with
// it, and given authn.Require as its own middleware, which still answers a
// request without a session with 401 unauthenticated.
func (s *Service) RegisterRoutes(api *httpkit.API) {
	h := stream.NewHandler(s.broker, pubsub.Limits{
		Total:  s.cfg.StreamLimit,
		PerKey: s.cfg.StreamLimitPerUser,
	}, stream.Timing{
		WriteTimeout:      s.cfg.WriteTimeout,
		HeartbeatInterval: s.cfg.HeartbeatInterval,
		RetryDelay:        s.cfg.RetryDelay,
	})

	api.HandlePublicFunc("GET "+domain.EventsPath, h.Handle, httpkit.Before(authn.Require))
}
