package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/jobs"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Job(jobs.DiscoverPackages{}).Hourly()
	s.Job(jobs.SyncPackages{}).DailyAt("03:17")
}
