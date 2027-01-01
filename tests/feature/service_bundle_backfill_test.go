package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"

	"app/actions"
	"app/database/migrations"
	"app/tests"
)

func TestLegacyServiceBundleMigrationBackfills(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	const tempSchema = "test_service_bundle_backfill"

	if _, err := db.Exec(ctx, "CREATE SCHEMA "+tempSchema); err != nil {
		t.Fatalf("create temp schema: %v", err)
	}
	if _, err := db.Exec(ctx, "SET LOCAL search_path TO "+tempSchema); err != nil {
		t.Fatalf("set local search_path: %v", err)
	}

	const (
		pokeMigrationName   = "0002_01_01_000014_create_service_bundles_and_migrate_pokes"
		linkUpMigrationName = "0002_01_01_000015_add_service_bundle_id_to_link_ups"
	)

	var pokeMigration, linkUpMigration *db.Migration
	for i := range migrations.All {
		m := &migrations.All[i]
		switch m.Name {
		case pokeMigrationName:
			pokeMigration = m
			continue
		case linkUpMigrationName:
			linkUpMigration = m
			continue
		}
		if pokeMigration != nil {
			continue
		}
		if err := m.Run(ctx); err != nil {
			t.Fatalf("run prerequisite migration %s: %v", m.Name, err)
		}
	}
	if pokeMigration == nil || linkUpMigration == nil {
		t.Fatalf("expected migrations %s and %s in migrations.All", pokeMigrationName, linkUpMigrationName)
	}

	createdAt := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	expiresAt := createdAt.Add(30 * time.Minute)

	workerID, err := db.Table("users").InsertGetID(ctx, db.Values{
		"name":         "Worker Legacy",
		"email":        "worker-legacy@example.com",
		"password":     "hashed-password",
		"role":         "sex_worker",
		"display_name": "Worker Legacy",
		"created_at":   createdAt,
		"updated_at":   createdAt,
	})
	if err != nil {
		t.Fatalf("insert worker: %v", err)
	}

	enjoyerID, err := db.Table("users").InsertGetID(ctx, db.Values{
		"name":         "Enjoyer Legacy",
		"email":        "enjoyer-legacy@example.com",
		"password":     "hashed-password",
		"role":         "sex_enjoyer",
		"display_name": "Enjoyer Legacy",
		"created_at":   createdAt,
		"updated_at":   createdAt,
	})
	if err != nil {
		t.Fatalf("insert enjoyer: %v", err)
	}

	profileID, err := db.Table("sex_worker_profiles").InsertGetID(ctx, db.Values{
		"user_id":             workerID,
		"verification_status": "verified",
		"availability":        "online",
		"created_at":          createdAt,
		"updated_at":          createdAt,
	})
	if err != nil {
		t.Fatalf("insert sex_worker_profile: %v", err)
	}

	type serviceIDRow struct {
		ID int64 `db:"id"`
	}
	findServiceID := func(slug string) int64 {
		t.Helper()
		row, err := db.Table("services").Select("id").WhereEq("slug", slug).First[serviceIDRow](ctx)
		if err != nil {
			t.Fatalf("find service %q: %v", slug, err)
		}
		return row.ID
	}

	shortTimeID := findServiceID("short-time")
	oneHourID := findServiceID("1-hour")
	overnightID := findServiceID("overnight")

	retiredServiceID, err := db.Table("services").InsertGetID(ctx, db.Values{
		"name":       "Retired Service",
		"slug":       "retired-service",
		"active":     false,
		"sort_order": 99,
		"created_at": createdAt,
		"updated_at": createdAt,
	})
	if err != nil {
		t.Fatalf("insert retired service: %v", err)
	}

	// Worker actively offers short-time (4500), disabled 1-hour (7000), offers retired service (9000),
	// and does not list overnight at all.
	if err := db.Table("worker_services").Insert(ctx,
		db.Values{
			"sex_worker_profile_id": profileID,
			"service_id":            shortTimeID,
			"rate_kes":              4500,
			"active":                true,
			"created_at":            createdAt,
			"updated_at":            createdAt,
		},
		db.Values{
			"sex_worker_profile_id": profileID,
			"service_id":            oneHourID,
			"rate_kes":              7000,
			"active":                false,
			"created_at":            createdAt,
			"updated_at":            createdAt,
		},
		db.Values{
			"sex_worker_profile_id": profileID,
			"service_id":            retiredServiceID,
			"rate_kes":              9000,
			"active":                true,
			"created_at":            createdAt,
			"updated_at":            createdAt,
		},
	); err != nil {
		t.Fatalf("insert worker_services: %v", err)
	}

	insertLegacyPoke := func(serviceID any, status string) int64 {
		t.Helper()
		id, err := db.Table("pokes").InsertGetID(ctx, db.Values{
			"enjoyer_id": enjoyerID,
			"worker_id":  workerID,
			"service_id": serviceID,
			"note":       "legacy poke",
			"status":     status,
			"expires_at": expiresAt,
			"created_at": createdAt,
			"updated_at": createdAt,
		})
		if err != nil {
			t.Fatalf("insert legacy poke: %v", err)
		}
		return id
	}

	pokeActiveID := insertLegacyPoke(shortTimeID, "accepted")
	pokeInactiveWorkerSvcID := insertLegacyPoke(oneHourID, "expired")
	pokeInactiveGlobalSvcID := insertLegacyPoke(retiredServiceID, "expired")
	pokeUnlistedID := insertLegacyPoke(overnightID, "expired")
	pokeGeneralID := insertLegacyPoke(nil, "expired")

	convID, err := db.Table("conversations").InsertGetID(ctx, db.Values{
		"poke_id":    pokeActiveID,
		"worker_id":  workerID,
		"enjoyer_id": enjoyerID,
		"status":     "open",
		"created_at": createdAt,
		"updated_at": createdAt,
	})
	if err != nil {
		t.Fatalf("insert conversation: %v", err)
	}

	insertLegacyLinkUp := func(serviceID int64, agreedRateKES int) int64 {
		t.Helper()
		id, err := db.Table("link_ups").InsertGetID(ctx, db.Values{
			"conversation_id": convID,
			"proposer_id":     enjoyerID,
			"worker_id":       workerID,
			"enjoyer_id":      enjoyerID,
			"service_id":      serviceID,
			"agreed_rate_kes": agreedRateKES,
			"meeting_note":    "legacy link-up",
			"status":          "completed",
			"created_at":      createdAt,
			"updated_at":      createdAt,
		})
		if err != nil {
			t.Fatalf("insert legacy link-up: %v", err)
		}
		return id
	}

	linkUpActiveID := insertLegacyLinkUp(shortTimeID, 4000)
	linkUpInactiveWorkerSvcID := insertLegacyLinkUp(oneHourID, 6500)
	linkUpInactiveGlobalSvcID := insertLegacyLinkUp(retiredServiceID, 8000)
	linkUpUnlistedID := insertLegacyLinkUp(overnightID, 12000)

	// Run migrations 14 and 15 against the seeded legacy rows.
	if err := pokeMigration.Run(ctx); err != nil {
		t.Fatalf("run migration %s: %v", pokeMigrationName, err)
	}
	if err := linkUpMigration.Run(ctx); err != nil {
		t.Fatalf("run migration %s: %v", linkUpMigrationName, err)
	}

	// Verify schema post-conditions: legacy service_id columns dropped and link_ups.service_bundle_id NOT NULL.
	type colInfo struct {
		ColumnName string `db:"column_name"`
		IsNullable string `db:"is_nullable"`
	}
	pokeServiceCols, err := db.Select[colInfo](ctx, `
		select column_name, is_nullable
		from information_schema.columns
		where table_schema = ? and table_name = 'pokes' and column_name = 'service_id'
	`, tempSchema)
	if err != nil {
		t.Fatalf("check pokes.service_id column: %v", err)
	}
	if len(pokeServiceCols) != 0 {
		t.Fatalf("expected pokes.service_id column to be dropped")
	}

	linkUpCols, err := db.Select[colInfo](ctx, `
		select column_name, is_nullable
		from information_schema.columns
		where table_schema = ? and table_name = 'link_ups' and column_name in ('service_id', 'service_bundle_id')
	`, tempSchema)
	if err != nil {
		t.Fatalf("check link_ups columns: %v", err)
	}
	if len(linkUpCols) != 1 || linkUpCols[0].ColumnName != "service_bundle_id" || linkUpCols[0].IsNullable != "NO" {
		t.Fatalf("unexpected link_ups columns after migration 15: %+v", linkUpCols)
	}

	type pokeBundleRow struct {
		ID              int64  `db:"id"`
		ServiceBundleID *int64 `db:"service_bundle_id"`
	}
	pokeRows, err := db.Table("pokes").Select("id", "service_bundle_id").OrderBy("id").Get[pokeBundleRow](ctx)
	if err != nil {
		t.Fatalf("load migrated pokes: %v", err)
	}
	pokeBundleByID := make(map[int64]*int64, len(pokeRows))
	for _, row := range pokeRows {
		pokeBundleByID[row.ID] = row.ServiceBundleID
	}

	if pokeBundleByID[pokeGeneralID] != nil {
		t.Fatalf("general poke should remain unbundled, got service_bundle_id=%d", *pokeBundleByID[pokeGeneralID])
	}

	assertBundle := func(label string, bundleID *int64, wantServiceID int64, wantRate int) {
		t.Helper()
		if bundleID == nil {
			t.Fatalf("%s: expected non-nil service_bundle_id", label)
		}

		summary, err := actions.LoadServiceBundle(ctx, *bundleID)
		if err != nil {
			t.Fatalf("%s: load service bundle %d: %v", label, *bundleID, err)
		}
		if summary.ListedTotalKES != wantRate {
			t.Fatalf("%s: listed_total_kes = %d, want %d", label, summary.ListedTotalKES, wantRate)
		}
		if len(summary.Items) != 1 {
			t.Fatalf("%s: items len = %d, want 1", label, len(summary.Items))
		}
		if summary.Items[0].ServiceID != wantServiceID || summary.Items[0].ListedRateKES != wantRate {
			t.Fatalf("%s: item = %+v, want service_id=%d listed_rate_kes=%d", label, summary.Items[0], wantServiceID, wantRate)
		}

		type bundleMetaRow struct {
			WorkerID int64 `db:"worker_id"`
		}
		meta, err := db.Table("service_bundles").Select("worker_id").WhereEq("id", *bundleID).First[bundleMetaRow](ctx)
		if err != nil {
			t.Fatalf("%s: load bundle meta: %v", label, err)
		}
		if meta.WorkerID != workerID {
			t.Fatalf("%s: worker_id = %d, want %d", label, meta.WorkerID, workerID)
		}
	}

	// Pokes backfill assertions: active snapshots worker_services.rate_kes; inactive/unlisted fall back to 0.
	assertBundle("poke active worker service", pokeBundleByID[pokeActiveID], shortTimeID, 4500)
	assertBundle("poke inactive worker service", pokeBundleByID[pokeInactiveWorkerSvcID], oneHourID, 0)
	assertBundle("poke inactive global service", pokeBundleByID[pokeInactiveGlobalSvcID], retiredServiceID, 0)
	assertBundle("poke unlisted service", pokeBundleByID[pokeUnlistedID], overnightID, 0)

	// Link-Ups backfill assertions: active snapshots worker_services.rate_kes; inactive/unlisted fall back to agreed_rate_kes.
	type linkUpBundleRow struct {
		ID              int64 `db:"id"`
		ServiceBundleID int64 `db:"service_bundle_id"`
		AgreedRateKES   int   `db:"agreed_rate_kes"`
	}
	linkUpRows, err := db.Table("link_ups").Select("id", "service_bundle_id", "agreed_rate_kes").OrderBy("id").Get[linkUpBundleRow](ctx)
	if err != nil {
		t.Fatalf("load migrated link_ups: %v", err)
	}
	linkUpByID := make(map[int64]linkUpBundleRow, len(linkUpRows))
	for _, row := range linkUpRows {
		linkUpByID[row.ID] = row
	}

	linkUpBundlePtr := func(id int64) *int64 {
		v := linkUpByID[id].ServiceBundleID
		return &v
	}

	assertBundle("link_up active worker service", linkUpBundlePtr(linkUpActiveID), shortTimeID, 4500)
	if linkUpByID[linkUpActiveID].AgreedRateKES != 4000 {
		t.Fatalf("link_up active agreed_rate_kes = %d, want 4000 preserved", linkUpByID[linkUpActiveID].AgreedRateKES)
	}
	assertBundle("link_up inactive worker service", linkUpBundlePtr(linkUpInactiveWorkerSvcID), oneHourID, 6500)
	assertBundle("link_up inactive global service", linkUpBundlePtr(linkUpInactiveGlobalSvcID), retiredServiceID, 8000)
	assertBundle("link_up unlisted service", linkUpBundlePtr(linkUpUnlistedID), overnightID, 12000)
}
