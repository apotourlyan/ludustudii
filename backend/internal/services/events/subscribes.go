package events

import (
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/events/sessiondeleted"
)

// Subscribes returns the facts the service subscribes to, which app.Run
// registers on the dispatcher (ADR 0066), each with whose it is:
//
//	identity  SessionDeleted  end the session's streams (sessiondeleted)
func (s *Service) Subscribes() []dispatch.Subscription {
	sd := sessiondeleted.NewHandler(s.broker)

	return []dispatch.Subscription{
		dispatch.On(sd.Handle),
	}
}
