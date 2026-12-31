package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Conversation = factory.New(func(_ *factory.Faker) models.Conversation {
	return models.Conversation{
		Status: models.ConversationOpen,
	}
}).For(Poke.State(AcceptedPoke)).For(User.State(SexWorker), "worker").For(User.State(SexEnjoyer), "enjoyer")

func ClosedConversation(fake *factory.Faker, conv *models.Conversation) {
	now := fake.Now().UTC()
	conv.Status = models.ConversationClosed
	conv.ClosedAt = &now
}

func BlockedConversation(fake *factory.Faker, conv *models.Conversation) {
	now := fake.Now().UTC()
	conv.Status = models.ConversationBlocked
	conv.ClosedAt = &now
}
