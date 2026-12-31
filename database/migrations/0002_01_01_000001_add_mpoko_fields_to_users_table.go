package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addMpokoFieldsToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("role").Default("sex_enjoyer")
		table.String("display_name").Default("")
		table.Date("date_of_birth").Nullable()
		table.Boolean("is_admin").Default(false)
		table.Timestamp("suspended_at").Nullable()
	})
}
