package factories

import (
	"fmt"

	"go.laravel.com/factory"

	"app/models"
)

var GalleryPhoto = factory.New(func(fake *factory.Faker) models.GalleryPhoto {
	return models.GalleryPhoto{
		StoragePath: fmt.Sprintf("gallery/test/%s.jpg", fake.UUID()),
		MimeType:    "image/jpeg",
		IsCover:     false,
		SortOrder:   0,
	}
}).For(SexWorkerProfile)

func CoverPhoto(_ *factory.Faker, photo *models.GalleryPhoto) {
	photo.IsCover = true
}
