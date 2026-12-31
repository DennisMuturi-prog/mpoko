package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createBlocksTable(ctx context.Context) error {
	return schema.Create(ctx, "blocks", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("blocker_id").References("users").CascadeOnDelete()
		table.ForeignID("blocked_id").References("users").CascadeOnDelete()
		table.Timestamps()

		table.Unique("blocker_id", "blocked_id")
		table.Index("blocked_id", "blocker_id")
	})
}
