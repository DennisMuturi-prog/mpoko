package jobs

import (
	"context"

	"app/actions"
)

type CloseGraceConversations struct{}

func (CloseGraceConversations) JobName() string {
	return "conversations.close_grace"
}

func (CloseGraceConversations) Handle(ctx context.Context) error {
	_, err := actions.CloseGraceConversations(ctx)

	return err
}
