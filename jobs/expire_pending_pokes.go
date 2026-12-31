package jobs

import (
	"context"

	"app/actions"
)

type ExpirePendingPokes struct{}

func (ExpirePendingPokes) JobName() string {
	return "pokes.expire_pending"
}

func (ExpirePendingPokes) Handle(ctx context.Context) error {
	_, err := actions.ExpirePendingPokes(ctx)

	return err
}
