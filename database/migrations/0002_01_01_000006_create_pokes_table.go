package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPokesTable(ctx context.Context) error {
	return schema.Create(ctx, "pokes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("enjoyer_id").References("users").CascadeOnDelete()
		table.ForeignID("worker_id").References("users").CascadeOnDelete()
		table.ForeignID("service_id").Nullable().Constrained().RestrictOnDelete()
		table.Text("note").Default("")
		table.String("status").Default("pending")
		table.Timestamp("expires_at")
		table.Timestamp("responded_at").Nullable()
		table.Timestamps()

		table.Index("worker_id", "status")
		table.Index("enjoyer_id", "worker_id", "status")
		table.Index("status", "expires_at")
	})
}
