//go:build integration

package events

// SetBeforeAsk makes each stream the service serves call f once it has
// subscribed, just before it asks whether its session is active, so an
// API test can change the session between the two. Call it before the
// service registers its routes.
func (s *Service) SetBeforeAsk(f func()) {
	s.beforeAsk = f
}
