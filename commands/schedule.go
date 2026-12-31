package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/jobs"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("inspire").Hourly()
	s.Job(jobs.ExpireInactiveWorkers{}).EveryMinute()
	s.Job(jobs.ExpirePendingPokes{}).EveryMinute()
	s.Job(jobs.AutoCompleteArrivedLinkUps{}).EveryMinute()
	s.Job(jobs.CloseGraceConversations{}).EveryMinute()
	s.Job(jobs.ExpireLinkUpLocations{}).EveryMinute()
}
