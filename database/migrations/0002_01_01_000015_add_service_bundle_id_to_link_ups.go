package migrations

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

type legacyLinkUpServiceRow struct {
	ID            int64      `db:"id"`
	WorkerID      int64      `db:"worker_id"`
	ServiceID     int64      `db:"service_id"`
	ListedRateKES int        `db:"listed_rate_kes"`
	CreatedAt     *time.Time `db:"created_at"`
	UpdatedAt     *time.Time `db:"updated_at"`
}

func addServiceBundleIDToLinkUps(ctx context.Context) error {
	if err := schema.Alter(ctx, "link_ups", func(table *schema.Blueprint) {
		table.ForeignID("service_bundle_id").Nullable().References("service_bundles").RestrictOnDelete()
		table.Index("service_bundle_id")
	}); err != nil {
		return err
	}

	if err := backfillLegacyLinkUpServiceBundles(ctx); err != nil {
		return err
	}

	if _, err := db.Exec(ctx, "alter table link_ups alter column service_bundle_id set not null"); err != nil {
		return fmt.Errorf("set link_ups.service_bundle_id not null: %w", err)
	}

	return schema.Alter(ctx, "link_ups", func(table *schema.Blueprint) {
		table.DropConstrainedForeignID("service_id")
	})
}

func backfillLegacyLinkUpServiceBundles(ctx context.Context) error {
	rows, err := db.Select[legacyLinkUpServiceRow](ctx, `
		select
			l.id as id,
			l.worker_id as worker_id,
			l.service_id as service_id,
			coalesce(ws.rate_kes, l.agreed_rate_kes) as listed_rate_kes,
			l.created_at as created_at,
			l.updated_at as updated_at
		from link_ups as l
		left join sex_worker_profiles as swp on swp.user_id = l.worker_id
		left join services as s on s.id = l.service_id and s.active = true
		left join worker_services as ws
			on ws.sex_worker_profile_id = swp.id
			and ws.service_id = s.id
			and ws.active = true
			and ws.rate_kes > 0
		order by l.id asc
	`)
	if err != nil {
		return fmt.Errorf("select legacy link-ups for service bundle backfill: %w", err)
	}

	for _, row := range rows {
		bundleID, err := db.Table("service_bundles").InsertGetID(ctx, db.Values{
			"worker_id":        row.WorkerID,
			"listed_total_kes": row.ListedRateKES,
			"created_at":       row.CreatedAt,
			"updated_at":       row.UpdatedAt,
		})
		if err != nil {
			return fmt.Errorf("insert service bundle for link-up %d: %w", row.ID, err)
		}

		if err := db.Table("service_bundle_items").Insert(ctx, db.Values{
			"service_bundle_id": bundleID,
			"service_id":        row.ServiceID,
			"listed_rate_kes":   row.ListedRateKES,
			"created_at":        row.CreatedAt,
			"updated_at":        row.UpdatedAt,
		}); err != nil {
			return fmt.Errorf("insert service bundle item for link-up %d: %w", row.ID, err)
		}

		if _, err := db.Table("link_ups").
			WhereEq("id", row.ID).
			Update(ctx, db.Values{
				"service_bundle_id": bundleID,
			}); err != nil {
			return fmt.Errorf("link service bundle %d to link-up %d: %w", bundleID, row.ID, err)
		}
	}

	return nil
}
