package events

import "context"

// OnSessionDeleted ends the streams of userID's session sessionID, and no
// other session's: identity calls it once it has deleted the session, for
// a logout or a login or registration that replaced it (ADR 0065). A
// session without streams has none to end. It's idempotent: closing a
// session's streams twice closes nothing the second time.
func (s *Service) OnSessionDeleted(ctx context.Context, userID, sessionID string) {
	s.broker.CloseGroup(userID, sessionID)
}
