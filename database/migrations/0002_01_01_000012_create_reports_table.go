package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createReportsTable(ctx context.Context) error {
	return schema.Create(ctx, "reports", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("reporter_id").References("users").CascadeOnDelete()
		table.ForeignID("reported_id").References("users").CascadeOnDelete()
		table.ForeignID("conversation_id").Nullable().References("conversations").NullOnDelete()
		table.ForeignID("link_up_id").Nullable().References("link_ups").NullOnDelete()
		table.String("reason")
		table.Text("details").Default("")
		table.String("status").Default("open")
		table.ForeignID("reviewed_by_id").Nullable().References("users").NullOnDelete()
		table.Timestamp("reviewed_at").Nullable()
		table.Text("resolution_note").Default("")
		table.Timestamps()

		table.Index("status", "created_at")
	})
}
