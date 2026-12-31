package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createConversationsTable(ctx context.Context) error {
	return schema.Create(ctx, "conversations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("poke_id").Constrained().CascadeOnDelete()
		table.ForeignID("worker_id").References("users").CascadeOnDelete()
		table.ForeignID("enjoyer_id").References("users").CascadeOnDelete()
		table.String("status").Default("open")
		table.ForeignID("closed_by_id").Nullable().References("users").NullOnDelete()
		table.Timestamp("closed_at").Nullable()
		table.Timestamp("grace_closes_at").Nullable()
		table.Timestamps()

		table.Unique("poke_id")
		table.Index("worker_id", "status")
		table.Index("enjoyer_id", "status")
	})
}
