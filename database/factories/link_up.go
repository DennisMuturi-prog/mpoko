package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var LinkUp = factory.New(func(_ *factory.Faker) models.LinkUp {
	return models.LinkUp{
		AgreedRateKES: 3500,
		MeetingNote:   "",
		Status:        models.LinkUpProposed,
	}
}).For(Conversation).For(User.State(SexEnjoyer), "proposer").For(User.State(SexWorker), "worker").For(User.State(SexEnjoyer), "enjoyer").For(ServiceBundle.Has(1, ServiceBundleItem, "items"))

func WithLinkUpServiceBundle(bundle models.ServiceBundle) func(*factory.Faker, *models.LinkUp) {
	return func(_ *factory.Faker, linkUp *models.LinkUp) {
		linkUp.ServiceBundleID = bundle.ID
	}
}

func ConfirmedLinkUp(fake *factory.Faker, linkUp *models.LinkUp) {
	now := fake.Now().UTC()
	linkUp.Status = models.LinkUpConfirmed
	linkUp.ConfirmedAt = &now
}

func EnRouteLinkUp(fake *factory.Faker, linkUp *models.LinkUp) {
	now := fake.Now().UTC()
	linkUp.Status = models.LinkUpEnRoute
	linkUp.ConfirmedAt = &now
	linkUp.EnRouteAt = &now
}

func ArrivedLinkUp(fake *factory.Faker, linkUp *models.LinkUp) {
	now := fake.Now().UTC()
	linkUp.Status = models.LinkUpArrived
	linkUp.ConfirmedAt = &now
	linkUp.EnRouteAt = &now
	linkUp.ArrivedAt = &now
}

func CompletedLinkUp(fake *factory.Faker, linkUp *models.LinkUp) {
	now := fake.Now().UTC()
	linkUp.Status = models.LinkUpCompleted
	linkUp.ConfirmedAt = &now
	linkUp.EnRouteAt = &now
	linkUp.ArrivedAt = &now
	linkUp.CompletedAt = &now
}

func CancelledLinkUp(fake *factory.Faker, linkUp *models.LinkUp) {
	now := fake.Now().UTC()
	linkUp.Status = models.LinkUpCancelled
	linkUp.ConfirmedAt = &now
	linkUp.CancelledAt = &now
}

func DeclinedLinkUp(_ *factory.Faker, linkUp *models.LinkUp) {
	linkUp.Status = models.LinkUpDeclined
}

func WithdrawnLinkUp(_ *factory.Faker, linkUp *models.LinkUp) {
	linkUp.Status = models.LinkUpWithdrawn
}
