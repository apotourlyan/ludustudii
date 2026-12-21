package identity

import (
	"github.com/apotourlyan/ludustudii/internal/kit/jobs"
	"github.com/apotourlyan/ludustudii/internal/services/identity/cleanup"
	"github.com/apotourlyan/ludustudii/internal/services/identity/domain"
)

// PeriodicJobs returns the identity jobs that run on a fixed interval:
//
//	identity.delete_expired_sessions  hourly  delete expired sessions (cleanup)
//
// The interval is domain.SessionCleanupInterval. app.Run passes the jobs to
// the jobs runner, which runs them for the server's lifetime.
func (s *Service) PeriodicJobs() []jobs.Periodic {
	c := cleanup.NewHandler(cleanup.NewStore(s.db), s.events)

	return []jobs.Periodic{
		{
			Name:     "identity.delete_expired_sessions",
			Interval: domain.SessionCleanupInterval,
			Handle:   c.Handle,
		},
	}
}
