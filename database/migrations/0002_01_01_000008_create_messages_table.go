package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createMessagesTable(ctx context.Context) error {
	return schema.Create(ctx, "messages", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("conversation_id").Constrained().CascadeOnDelete()
		table.ForeignID("sender_id").References("users").CascadeOnDelete()
		table.Text("body")
		table.Timestamps()

		table.Index("conversation_id", "id")
	})
}
