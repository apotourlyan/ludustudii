package identity

import (
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

// Publishes returns the events the service publishes, all from its own
// contract, which app.Run registers on the dispatcher (ADR 0066):
//
//	SessionDeleted  a session was deleted, whatever the reason
func (s *Service) Publishes() []dispatch.Event {
	return []dispatch.Event{
		dispatch.EventOf[contract.SessionDeleted](),
	}
}
