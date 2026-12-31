package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var Message = factory.New(func(fake *factory.Faker) models.Message {
	return models.Message{
		Body: fake.Sentence(),
	}
}).For(Conversation).For(User.State(SexEnjoyer), "sender")
