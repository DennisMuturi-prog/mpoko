package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var ServiceBundle = factory.New(func(_ *factory.Faker) models.ServiceBundle {
	return models.ServiceBundle{
		ListedTotalKES: 3000,
	}
}).For(User.State(SexWorker), "worker")

var ServiceBundleItem = factory.New(func(_ *factory.Faker) models.ServiceBundleItem {
	return models.ServiceBundleItem{
		ListedRateKES: 3000,
	}
}).For(ServiceBundle).For(Service)

func ServiceBundleFor(worker models.User, items ...models.ServiceBundleItem) *factory.Factory[models.ServiceBundle] {
	total := 0
	for _, item := range items {
		total += item.ListedRateKES
	}

	itemFactory := ServiceBundleItem.Sequence(func(_ *factory.Faker, dst *models.ServiceBundleItem, i int) {
		dst.ServiceID = items[i].ServiceID
		dst.ListedRateKES = items[i].ListedRateKES
	})

	f := ServiceBundle.For(worker, "worker").State(func(_ *factory.Faker, sb *models.ServiceBundle) {
		sb.ListedTotalKES = total
	})
	if len(items) > 0 {
		f = f.Has(len(items), itemFactory, "items")
	}

	return f
}
