package jobs

import (
	"context"

	"app/actions"
)

type ExpireLinkUpLocations struct{}

func (ExpireLinkUpLocations) JobName() string {
	return "link_ups.expire_locations"
}

func (ExpireLinkUpLocations) Handle(ctx context.Context) error {
	_, err := actions.ExpireLinkUpLocations(ctx, actions.DefaultLinkUpLocationTimeout)

	return err
}
