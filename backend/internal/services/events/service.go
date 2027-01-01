// Package events streams each user's changes to their browser as
// server-sent events (ADR 0065). app.Run builds the service with New from
// its Config, and New builds the broker the streams read from, since its
// buffer and limits are the stream's configuration, and app.Run registers
// Close to end every stream at shutdown. routes.go registers the service's
// endpoint, which lives in stream. The stream's constants, and the data of
// its events, are in domain.
//
// The service takes other services' events and answers from their
// contracts, through kit/dispatch (ADR 0066): subscribes.go declares the
// events it subscribes to, each handled in a subpackage, sessiondeleted or
// cardchanges, and asks.go the questions it asks, which stream asks. The
// service owns the stream's format: cardchanges maps each card event to a
// stream event, encodes it and feeds the broker.
package events

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/kit/sse"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
	identity "github.com/apotourlyan/ludustudii/internal/services/identity/contract"
	lcards "github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
)

// Config is what the service is configured with.
type Config struct {
	// StreamLimit is how many streams the server may have open at once, a
	// capacity limit.
	StreamLimit int
	// StreamLimitPerUser is how many streams a user may have open at once.
	StreamLimitPerUser int
}

// Service holds the dependencies of the event stream.
type Service struct {
	log    *slog.Logger
	broker *pubsub.Broker
	// endSession ends a session's streams with session.ended as their last
	// event, as a deletion and an expiry do.
	endSession      func(userID, sessionID string)
	isSessionActive func(ctx context.Context, q identity.IsSessionActive) (identity.IsSessionActiveAnswer, error)
	latestChange    func(ctx context.Context, q lcards.LatestChange) (lcards.LatestChangeAnswer, error)
}

// New builds the service, which logs to log what its streams can't return,
// from cfg, with a broker whose subscriptions, the streams, each buffer
// domain.StreamBuffer events, within cfg's stream limits, asking identity
// through asker whether a stream's session is active, and when it expires, and
// lcards for the number published when one opens, questions it binds once. It
// encodes session.ended once, since its data never varies, and keeps it to
// itself: the handlers that end a session's streams get endSession, which ends
// them with it as their last event. It reports a stream limit, the server's or
// a user's, that isn't positive, joined when both are, and a failure to encode
// session.ended, either of which fails the start. It panics when log or asker
// is nil: that's a wiring error, not configuration.
func New(log *slog.Logger, asker *dispatch.Asker, cfg Config) (*Service, error) {
	if log == nil {
		panic("events.New: log is nil")
	}
	if asker == nil {
		panic("events.New: asker is nil")
	}
	broker, err := pubsub.NewBroker(pubsub.Config{
		Buffer: domain.StreamBuffer,
		Total:  cfg.StreamLimit,
		PerKey: cfg.StreamLimitPerUser,
	})
	if err != nil {
		return nil, fmt.Errorf("events: build broker: %w", err)
	}
	sessionEndedEncoded, err := sse.EncodeJSON(domain.SessionEndedEventName, domain.SessionEndedEvent{})
	if err != nil {
		return nil, fmt.Errorf("events: encode session.ended: %w", err)
	}
	return &Service{
		log:    log,
		broker: broker,
		endSession: func(userID, sessionID string) {
			broker.EndGroup(userID, sessionID, sessionEndedEncoded)
		},
		isSessionActive: asker.Ask[identity.IsSessionActive, identity.IsSessionActiveAnswer],
		latestChange:    asker.Ask[lcards.LatestChange, lcards.LatestChangeAnswer],
	}, nil
}

// Close ends every stream and refuses new ones: app.Run registers it to run
// when the server shuts down, since a stream never goes idle and Shutdown
// would otherwise wait it out (ADR 0065). Closing again does nothing.
func (s *Service) Close() {
	s.broker.Close()
}
