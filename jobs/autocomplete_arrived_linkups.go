package jobs

import (
	"context"

	"app/actions"
)

type AutoCompleteArrivedLinkUps struct{}

func (AutoCompleteArrivedLinkUps) JobName() string {
	return "link_ups.autocomplete_arrived"
}

func (AutoCompleteArrivedLinkUps) Handle(ctx context.Context) error {
	_, err := actions.AutoCompleteArrivedLinkUps(ctx)

	return err
}
