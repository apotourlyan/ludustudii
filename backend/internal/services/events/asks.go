package events

import (
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/identity/contract"
)

// Asks returns the questions the service asks, which app.Run registers on
// the dispatcher (ADR 0066), each with whose it is:
//
//	identity  IsSessionActive  whether a stream's session is active (stream)
func (s *Service) Asks() []dispatch.Question {
	return []dispatch.Question{
		dispatch.QuestionOf[contract.IsSessionActive, contract.IsSessionActiveAnswer](),
	}
}
