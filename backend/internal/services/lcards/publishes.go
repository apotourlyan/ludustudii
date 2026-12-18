package lcards

import (
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
)

// Publishes returns the events the service publishes, all from its own
// contract, which app.Run registers on the dispatcher (ADR 0066):
//
//	CardCreated  a card was created (create)
//	CardUpdated  a card's title and description were replaced (update)
//	CardDeleted  a card was deleted (remove)
func (s *Service) Publishes() []dispatch.Event {
	return []dispatch.Event{
		dispatch.EventOf[contract.CardCreated](),
		dispatch.EventOf[contract.CardUpdated](),
		dispatch.EventOf[contract.CardDeleted](),
	}
}
