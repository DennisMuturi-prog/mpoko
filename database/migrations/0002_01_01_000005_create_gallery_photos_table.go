package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createGalleryPhotosTable(ctx context.Context) error {
	return schema.Create(ctx, "gallery_photos", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sex_worker_profile_id").Constrained().CascadeOnDelete()
		table.String("storage_path")
		table.String("mime_type")
		table.Boolean("is_cover").Default(false)
		table.Integer("sort_order").Default(0)
		table.Timestamps()

		table.Index("sex_worker_profile_id", "sort_order")
	})
}
