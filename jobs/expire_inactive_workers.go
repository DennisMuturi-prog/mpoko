package jobs

import (
	"context"

	"app/actions"
	"app/services"
)

type ExpireInactiveWorkers struct{}

func (ExpireInactiveWorkers) JobName() string {
	return "workers.expire_inactive"
}

func (ExpireInactiveWorkers) Handle(ctx context.Context) error {
	timeout := services.From(ctx).OnlineHeartbeatTimeout
	_, err := actions.ExpireInactiveWorkers(ctx, timeout)

	return err
}
