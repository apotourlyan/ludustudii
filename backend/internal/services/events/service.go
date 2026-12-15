// Package events streams each user's changes to their browser as
// server-sent events (ADR 0065). app.Run builds the service with New from
// its Config, and New builds the broker the streams read from, since its
// buffer and limits are the stream's configuration. The other services
// publish to it through Publisher, and app.Run registers Close to end
// every stream at shutdown. routes.go registers the service's endpoint,
// which lives in stream. The stream knows no other service's events: it
// writes each one as the service that published it encoded it. Identity
// reports each session it deletes to SessionDeleted, which ends the
// session's streams. The stream's constants are in domain.
package events

import (
	"errors"
	"fmt"
	"time"

	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
)

// Config is what the service is configured with.
type Config struct {
	// WriteTimeout is how long each write to a stream may take, the
	// server's write timeout, which a stream clears for its own.
	WriteTimeout time.Duration
	// HeartbeatInterval is how long a stream stays silent before it sends
	// a comment: domain.HeartbeatInterval, outside tests.
	HeartbeatInterval time.Duration
	// RetryDelay is the reconnection delay a stream sends:
	// domain.RetryDelay, outside tests.
	RetryDelay time.Duration
	// StreamLimit is how many streams the server may have open at once, a
	// capacity limit.
	StreamLimit int
	// StreamLimitPerUser is how many streams a user may have open at once.
	StreamLimitPerUser int
}

// Publisher sends an event, encoded for an event stream, to the streams of
// a user.
type Publisher interface {
	Publish(userID string, event []byte)
}

// Service holds the dependencies of the event stream.
type Service struct {
	broker *pubsub.Broker
	cfg    Config
}

// New builds the service from cfg, with a broker whose subscriptions, the
// streams, each buffer domain.StreamBuffer events, within cfg's stream
// limits. It reports a write timeout, heartbeat interval or stream limit,
// the server's or a user's, that isn't positive, or a negative retry
// delay, joined when several are wrong.
func New(cfg Config) (*Service, error) {
	var errs []error
	if cfg.WriteTimeout <= 0 {
		errs = append(errs, errors.New("events: write timeout must be positive"))
	}
	if cfg.HeartbeatInterval <= 0 {
		errs = append(errs, errors.New("events: heartbeat interval must be positive"))
	}
	if cfg.RetryDelay < 0 {
		errs = append(errs, errors.New("events: retry delay must not be negative"))
	}
	broker, err := pubsub.NewBroker(pubsub.Options{
		Buffer: domain.StreamBuffer,
		Total:  cfg.StreamLimit,
		PerKey: cfg.StreamLimitPerUser,
	})
	if err != nil {
		errs = append(errs, fmt.Errorf("events: build broker: %w", err))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Service{broker: broker, cfg: cfg}, nil
}

// Publisher returns what the services that change a user's data publish
// their events to, which delivers each to the user's open streams.
func (s *Service) Publisher() Publisher {
	return s.broker
}

// Close ends every stream and refuses new ones: app.Run registers it to run
// when the server shuts down, since a stream never goes idle and Shutdown
// would otherwise wait it out (ADR 0065). Closing again does nothing.
func (s *Service) Close() {
	s.broker.Close()
}

// SessionDeleted ends the streams of userID's session sessionID, and no
// other session's: identity calls it once it has deleted the session, for
// a logout or a login or registration that replaced it (ADR 0065). A
// session without streams has none to end.
func (s *Service) SessionDeleted(userID, sessionID string) {
	s.broker.CloseGroup(userID, sessionID)
}
