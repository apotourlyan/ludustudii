package lcards

import (
	"github.com/apotourlyan/ludustudii/internal/kit/jobs"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/cleanup"
	"github.com/apotourlyan/ludustudii/internal/services/lcards/domain"
)

// PeriodicJobs returns the learning card jobs that run on a fixed interval:
//
//	lcards.remove_deleted_cards  hourly  remove cards deleted long ago (cleanup)
//
// The interval is domain.DeletedCardCleanupInterval. app.Run passes the jobs
// to the jobs runner, which runs them for the server's lifetime.
func (s *Service) PeriodicJobs() []jobs.Periodic {
	c := cleanup.NewHandler(cleanup.NewStore(s.db))

	return []jobs.Periodic{
		{
			Name:     "lcards.remove_deleted_cards",
			Interval: domain.DeletedCardCleanupInterval,
			Handle:   c.Handle,
		},
	}
}
