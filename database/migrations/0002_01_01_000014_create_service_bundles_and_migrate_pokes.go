package migrations

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

type legacyPokeServiceRow struct {
	ID            int64      `db:"id"`
	WorkerID      int64      `db:"worker_id"`
	ServiceID     int64      `db:"service_id"`
	ListedRateKES int        `db:"listed_rate_kes"`
	CreatedAt     *time.Time `db:"created_at"`
	UpdatedAt     *time.Time `db:"updated_at"`
}

func createServiceBundlesAndMigratePokes(ctx context.Context) error {
	if err := schema.Create(ctx, "service_bundles", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("worker_id").References("users").CascadeOnDelete()
		table.Integer("listed_total_kes").Default(0)
		table.Timestamps()

		table.Index("worker_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "service_bundle_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("service_bundle_id").Constrained().CascadeOnDelete()
		table.ForeignID("service_id").Constrained().RestrictOnDelete()
		table.Integer("listed_rate_kes").Default(0)
		table.Timestamps()

		table.Unique("service_bundle_id", "service_id")
	}); err != nil {
		return err
	}

	if err := schema.Alter(ctx, "pokes", func(table *schema.Blueprint) {
		table.ForeignID("service_bundle_id").Nullable().References("service_bundles").RestrictOnDelete()
		table.Index("service_bundle_id")
	}); err != nil {
		return err
	}

	if err := backfillLegacyPokeServiceBundles(ctx); err != nil {
		return err
	}

	return schema.Alter(ctx, "pokes", func(table *schema.Blueprint) {
		table.DropConstrainedForeignID("service_id")
	})
}

func backfillLegacyPokeServiceBundles(ctx context.Context) error {
	rows, err := db.Select[legacyPokeServiceRow](ctx, `
		select
			p.id as id,
			p.worker_id as worker_id,
			p.service_id as service_id,
			coalesce(ws.rate_kes, 0) as listed_rate_kes,
			p.created_at as created_at,
			p.updated_at as updated_at
		from pokes as p
		left join sex_worker_profiles as swp on swp.user_id = p.worker_id
		left join services as s on s.id = p.service_id and s.active = true
		left join worker_services as ws
			on ws.sex_worker_profile_id = swp.id
			and ws.service_id = s.id
			and ws.active = true
			and ws.rate_kes > 0
		where p.service_id is not null
		order by p.id asc
	`)
	if err != nil {
		return fmt.Errorf("select legacy pokes for service bundle backfill: %w", err)
	}

	for _, row := range rows {
		bundleID, err := db.Table("service_bundles").InsertGetID(ctx, db.Values{
			"worker_id":        row.WorkerID,
			"listed_total_kes": row.ListedRateKES,
			"created_at":       row.CreatedAt,
			"updated_at":       row.UpdatedAt,
		})
		if err != nil {
			return fmt.Errorf("insert service bundle for poke %d: %w", row.ID, err)
		}

		if err := db.Table("service_bundle_items").Insert(ctx, db.Values{
			"service_bundle_id": bundleID,
			"service_id":        row.ServiceID,
			"listed_rate_kes":   row.ListedRateKES,
			"created_at":        row.CreatedAt,
			"updated_at":        row.UpdatedAt,
		}); err != nil {
			return fmt.Errorf("insert service bundle item for poke %d: %w", row.ID, err)
		}

		if _, err := db.Table("pokes").
			WhereEq("id", row.ID).
			Update(ctx, db.Values{
				"service_bundle_id": bundleID,
			}); err != nil {
			return fmt.Errorf("link service bundle %d to poke %d: %w", bundleID, row.ID, err)
		}
	}

	return nil
}
