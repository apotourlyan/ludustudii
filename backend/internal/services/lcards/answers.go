package lcards

import (
	"github.com/apotourlyan/ludustudii/internal/kit/dispatch"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/latestchange"
)

// Answers returns the questions the service answers, all from its own
// contract, which app.Run registers on the dispatcher (ADR 0066):
//
//	LatestChange  the number of the last change to a user's cards (latestchange)
func (s *Service) Answers() []dispatch.Answer {
	lc := latestchange.NewHandler(latestchange.NewStore(s.db))

	return []dispatch.Answer{
		dispatch.Answering(lc.Handle, s.operationTimeout),
	}
}
