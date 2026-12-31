package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createRatingsTable(ctx context.Context) error {
	return schema.Create(ctx, "ratings", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("link_up_id").References("link_ups").CascadeOnDelete()
		table.ForeignID("rater_id").References("users").CascadeOnDelete()
		table.ForeignID("ratee_id").References("users").CascadeOnDelete()
		table.Integer("score")
		table.Text("comment").Default("")
		table.Timestamps()

		table.Unique("link_up_id", "rater_id")
		table.Index("ratee_id", "created_at")
	})
}
