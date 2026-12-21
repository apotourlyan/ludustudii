package events

import (
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/events/cardchanges"
	"github.com/apotourlyan/ludustudii/internal/services/events/sessiondeleted"
)

// Subscribes returns the events the service subscribes to, which app.Run
// registers on the dispatcher (ADR 0066), each with whose it is:
//
//	identity  SessionDeleted  end the session's streams (sessiondeleted)
//	lcards    CardCreated     send card.created to the owner (cardchanges)
//	lcards    CardUpdated     send card.updated to the owner (cardchanges)
//	lcards    CardDeleted     send card.deleted to the owner (cardchanges)
func (s *Service) Subscribes() []dispatch.Subscription {
	sd := sessiondeleted.NewHandler(s.broker, s.sessionEndedEncoded)
	cc := cardchanges.NewHandler(s.broker)

	return []dispatch.Subscription{
		dispatch.On(sd.Handle),
		dispatch.On(cc.HandleCreated),
		dispatch.On(cc.HandleUpdated),
		dispatch.On(cc.HandleDeleted),
	}
}
