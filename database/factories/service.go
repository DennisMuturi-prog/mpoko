package factories

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/factory"
	"go.laravel.com/model"

	"app/models"
)

var Service = factory.New(func(fake *factory.Faker) models.Service {
	word := fake.Unique().Word()
	slug := strings.ToLower(word)

	return models.Service{
		Name:      strings.ToUpper(word[:1]) + word[1:],
		Slug:      slug,
		Active:    true,
		SortOrder: 100,
	}
})

func InactiveService(_ *factory.Faker, service *models.Service) {
	service.Active = false
}

func FindServiceBySlug(ctx context.Context, slug string) (models.Service, error) {
	svc, err := model.Query[models.Service]().WhereEq("slug", slug).First(ctx)
	if err != nil {
		return models.Service{}, fmt.Errorf("find service by slug %q: %w", slug, err)
	}

	return svc, nil
}

func FindServiceByName(ctx context.Context, name string) (models.Service, error) {
	svc, err := model.Query[models.Service]().WhereEq("name", name).First(ctx)
	if err != nil {
		return models.Service{}, fmt.Errorf("find service by name %q: %w", name, err)
	}

	return svc, nil
}
