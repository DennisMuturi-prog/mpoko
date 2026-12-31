package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createLinkUpsTable(ctx context.Context) error {
	if err := schema.Create(ctx, "link_ups", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("conversation_id").Constrained().CascadeOnDelete()
		table.ForeignID("proposer_id").References("users").CascadeOnDelete()
		table.ForeignID("worker_id").References("users").CascadeOnDelete()
		table.ForeignID("enjoyer_id").References("users").CascadeOnDelete()
		table.ForeignID("service_id").Constrained().RestrictOnDelete()
		table.Integer("agreed_rate_kes")
		table.Text("meeting_note").Default("")
		table.String("status").Default("proposed")
		table.ForeignID("cancelled_by_id").Nullable().References("users").NullOnDelete()
		table.Boolean("cancelled_while_en_route").Default(false)
		table.Timestamp("confirmed_at").Nullable()
		table.Timestamp("en_route_at").Nullable()
		table.Timestamp("arrived_at").Nullable()
		table.Timestamp("completed_at").Nullable()
		table.Timestamp("cancelled_at").Nullable()
		table.Boolean("location_sharing_active").Default(false)
		table.Timestamp("location_sharing_started_at").Nullable()
		table.Double("live_lat").Nullable()
		table.Double("live_lng").Nullable()
		table.Timestamp("live_updated_at").Nullable()
		table.Double("fallback_pin_lat").Nullable()
		table.Double("fallback_pin_lng").Nullable()
		table.Timestamps()

		table.Index("status", "arrived_at")
		table.Index("enjoyer_id", "status")
	}); err != nil {
		return err
	}

	partialIndexes := []string{
		`CREATE UNIQUE INDEX link_ups_one_proposed_per_conversation ON link_ups (conversation_id) WHERE status = 'proposed'`,
		`CREATE UNIQUE INDEX link_ups_one_active_per_worker ON link_ups (worker_id) WHERE status IN ('confirmed', 'en_route', 'arrived')`,
		`CREATE UNIQUE INDEX link_ups_one_active_per_enjoyer ON link_ups (enjoyer_id) WHERE status IN ('confirmed', 'en_route', 'arrived')`,
	}

	for _, stmt := range partialIndexes {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("create partial unique index on link_ups: %w", err)
		}
	}

	return nil
}
