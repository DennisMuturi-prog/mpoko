package seeders

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

func serviceSeeder(ctx context.Context) error {
	now := date.Now(ctx).UTC()
	_, err := db.Table("services").InsertOrIgnore(ctx,
		db.Values{"name": "Short Time", "slug": "short-time", "active": true, "sort_order": 1, "created_at": now, "updated_at": now},
		db.Values{"name": "1 Hour", "slug": "1-hour", "active": true, "sort_order": 2, "created_at": now, "updated_at": now},
		db.Values{"name": "2 Hours", "slug": "2-hours", "active": true, "sort_order": 3, "created_at": now, "updated_at": now},
		db.Values{"name": "Overnight", "slug": "overnight", "active": true, "sort_order": 4, "created_at": now, "updated_at": now},
		db.Values{"name": "Massage", "slug": "massage", "active": true, "sort_order": 5, "created_at": now, "updated_at": now},
		db.Values{"name": "Companionship", "slug": "companionship", "active": true, "sort_order": 6, "created_at": now, "updated_at": now},
	)

	return err
}
