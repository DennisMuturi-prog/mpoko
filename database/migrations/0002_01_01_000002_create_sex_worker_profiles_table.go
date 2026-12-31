package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSexWorkerProfilesTable(ctx context.Context) error {
	return schema.Create(ctx, "sex_worker_profiles", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Unique().Constrained().CascadeOnDelete()
		table.Text("bio").Default("")
		table.String("verification_status").Default("unverified")
		table.String("verification_provider_ref").Nullable()
		table.Boolean("verification_locked_underage").Default(false)
		table.Timestamp("verified_at").Nullable()
		table.Integer("verified_birth_year").Nullable()
		table.String("availability").Default("offline")
		table.Double("presence_lat").Nullable()
		table.Double("presence_lng").Nullable()
		table.Timestamp("last_seen_at").Nullable()
		table.Timestamps()

		table.Index("availability", "presence_lat", "presence_lng")
	})
}
