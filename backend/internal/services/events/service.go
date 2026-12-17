// Package events streams each user's changes to their browser as
// server-sent events (ADR 0065). app.Run builds the service with New from
// its Config, and New builds the broker the streams read from, since its
// buffer and limits are the stream's configuration. The other services
// publish to the broker that Publisher returns, and app.Run registers Close
// to end every stream at shutdown. routes.go registers the service's endpoint,
// which lives in stream. The stream knows no other service's events: it
// writes each one as the service that published it encoded it. The
// stream's constants are in domain.
//
// The service takes other services' facts from their contracts, through
// kit/dispatch (ADR 0066): subscribes.go declares the facts it subscribes
// to, each handled in a subpackage of its own, such as sessiondeleted.
package events

import (
	"fmt"

	"github.com/apotourlyan/ludustudii/internal/kit/pubsub"
	"github.com/apotourlyan/ludustudii/internal/services/events/domain"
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
	broker *pubsub.Broker
}

// New builds the service from cfg, with a broker whose subscriptions, the
// streams, each buffer domain.StreamBuffer events, within cfg's stream
// limits. It reports a stream limit, the server's or a user's, that isn't
// positive, joined when both are.
func New(cfg Config) (*Service, error) {
	broker, err := pubsub.NewBroker(pubsub.Options{
		Buffer: domain.StreamBuffer,
		Total:  cfg.StreamLimit,
		PerKey: cfg.StreamLimitPerUser,
	})
	if err != nil {
		return nil, fmt.Errorf("events: build broker: %w", err)
	}
	return &Service{broker: broker}, nil
}

// Publisher returns the broker the services that change a user's data
// publish their events to, which delivers each to the user's open streams.
// Each service takes it through an interface of its own, with only Publish.
func (s *Service) Publisher() *pubsub.Broker {
	return s.broker
}

// Close ends every stream and refuses new ones: app.Run registers it to run
// when the server shuts down, since a stream never goes idle and Shutdown
// would otherwise wait it out (ADR 0065). Closing again does nothing.
func (s *Service) Close() {
	s.broker.Close()
}
