package migrations

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createServicesTable(ctx context.Context) error {
	err := schema.Create(ctx, "services", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.String("slug").Unique()
		table.Boolean("active").Default(true)
		table.Integer("sort_order").Default(0)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	now := date.Now(ctx).UTC()
	_, err = db.Table("services").InsertOrIgnore(ctx,
		db.Values{"name": "Short Time", "slug": "short-time", "active": true, "sort_order": 1, "created_at": now, "updated_at": now},
		db.Values{"name": "1 Hour", "slug": "1-hour", "active": true, "sort_order": 2, "created_at": now, "updated_at": now},
		db.Values{"name": "2 Hours", "slug": "2-hours", "active": true, "sort_order": 3, "created_at": now, "updated_at": now},
		db.Values{"name": "Overnight", "slug": "overnight", "active": true, "sort_order": 4, "created_at": now, "updated_at": now},
		db.Values{"name": "Massage", "slug": "massage", "active": true, "sort_order": 5, "created_at": now, "updated_at": now},
		db.Values{"name": "Companionship", "slug": "companionship", "active": true, "sort_order": 6, "created_at": now, "updated_at": now},
	)

	return err
}
