package events

import (
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	identity "github.com/apotourlyan/ludustudii/internal/services/identity/contract"
	lcards "github.com/apotourlyan/ludustudii/internal/services/lcards/contract"
)

// Asks returns the questions the service asks, which app.Run registers on
// the dispatcher (ADR 0066), each with whose it is:
//
//	identity  IsSessionActive  a stream's session's activity and expiry (stream)
//	lcards    LatestChange     the number published when a stream opens (stream)
func (s *Service) Asks() []dispatch.Question {
	return []dispatch.Question{
		dispatch.QuestionOf[identity.IsSessionActive, identity.IsSessionActiveAnswer](),
		dispatch.QuestionOf[lcards.LatestChange, lcards.LatestChangeAnswer](),
	}
}
