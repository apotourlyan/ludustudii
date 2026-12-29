package identity

import (
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/identity/sessionactive"
)

// Answers returns the questions the service answers, all from its own
// contract, which app.Run registers on the dispatcher (ADR 0066):
//
//	IsSessionActive  whether a session is active, and its expiry (sessionactive)
func (s *Service) Answers() []dispatch.Answer {
	sa := sessionactive.NewHandler(sessionactive.NewStore(s.db), s.sessionLookupTimeout)

	return []dispatch.Answer{
		dispatch.Answering(sa.Handle),
	}
}
