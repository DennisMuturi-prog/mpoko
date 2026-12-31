package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createVerificationReviewsTable(ctx context.Context) error {
	return schema.Create(ctx, "verification_reviews", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("sex_worker_profile_id").References("sex_worker_profiles").CascadeOnDelete()
		table.ForeignID("reviewer_id").References("users").RestrictOnDelete()
		table.String("decision")
		table.Text("note").Default("")
		table.Timestamps()

		table.Index("sex_worker_profile_id", "created_at")
	})
}
