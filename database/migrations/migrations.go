package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_sessions_table", Run: createSessionsTable},
	{Name: "0001_01_01_000002_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000003_create_jobs_table", Run: createJobsTable},
	{Name: "0002_01_01_000001_add_mpoko_fields_to_users_table", Run: addMpokoFieldsToUsersTable},
	{Name: "0002_01_01_000002_create_sex_worker_profiles_table", Run: createSexWorkerProfilesTable},
	{Name: "0002_01_01_000003_create_services_table", Run: createServicesTable},
	{Name: "0002_01_01_000004_create_worker_services_table", Run: createWorkerServicesTable},
	{Name: "0002_01_01_000005_create_gallery_photos_table", Run: createGalleryPhotosTable},
	{Name: "0002_01_01_000006_create_pokes_table", Run: createPokesTable},
	{Name: "0002_01_01_000007_create_conversations_table", Run: createConversationsTable},
	{Name: "0002_01_01_000008_create_messages_table", Run: createMessagesTable},
	{Name: "0002_01_01_000009_create_link_ups_table", Run: createLinkUpsTable},
	{Name: "0002_01_01_000010_create_ratings_table", Run: createRatingsTable},
	{Name: "0002_01_01_000011_create_blocks_table", Run: createBlocksTable},
	{Name: "0002_01_01_000012_create_reports_table", Run: createReportsTable},
	{Name: "0002_01_01_000013_create_verification_reviews_table", Run: createVerificationReviewsTable},
	{Name: "0002_01_01_000014_create_service_bundles_and_migrate_pokes", Run: createServiceBundlesAndMigratePokes},
	{Name: "0002_01_01_000015_add_service_bundle_id_to_link_ups", Run: addServiceBundleIDToLinkUps},
}
