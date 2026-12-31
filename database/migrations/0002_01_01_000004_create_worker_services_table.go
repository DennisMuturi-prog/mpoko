package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWorkerServicesTable(ctx context.Context) error {
	return schema.Create(ctx, "worker_services", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sex_worker_profile_id").Constrained().CascadeOnDelete()
		table.ForeignID("service_id").Constrained().RestrictOnDelete()
		table.Integer("rate_kes")
		table.Text("note").Default("")
		table.Boolean("active").Default(true)
		table.Timestamps()

		table.Unique("sex_worker_profile_id", "service_id")
	})
}
