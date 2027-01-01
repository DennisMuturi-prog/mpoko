package feature_test

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/commands"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestPrepareE2EPrunesLegacyUsersAndSeedsReusableVerifiedWorkers(t *testing.T) {
	t.Setenv("E2E_TEST_PASSWORD", "")

	client := tests.New(t, laraveltest.FakeDisk())
	credsPath := filepath.Join(t.TempDir(), ".e2e-accounts.json")

	realUser := client.Create(factories.User, func(u *models.User) {
		u.Email = "real-dev@gmail.com"
		u.DisplayName = "Real Dev"
		u.Name = "Real Dev"
		u.Role = models.RoleSexEnjoyer
	})

	legacyWorker := client.Create(factories.User.State(factories.SexWorker), func(u *models.User) {
		u.Email = "worker-scanmap-old123@example.com"
		u.DisplayName = "Imani scanmap-old123"
		u.Name = "Imani scanmap-old123"
	})
	legacyProfile := client.Create(factories.SexWorkerProfile.For(legacyWorker).State(factories.VerifiedProfile))
	legacyEnjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.Email = "enjoyer-scanmap-old123@example.com"
		u.DisplayName = "Tamu scanmap-old123"
		u.Name = "Tamu scanmap-old123"
	})
	client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.Email = "datepicker-old123@example.com"
		u.DisplayName = "Datepicker Old"
		u.Name = "Datepicker Old"
	})

	if _, err := actions.UploadGalleryPhoto(
		client.Context(),
		&legacyProfile,
		testJPEGBytes(t, 200, 40, 80),
		actions.DefaultMaxGalleryPhotos,
	); err != nil {
		t.Fatalf("upload legacy gallery photo: %v", err)
	}
	client.Create(factories.Block, func(b *models.Block) {
		b.BlockerID = legacyEnjoyer.ID
		b.BlockedID = legacyWorker.ID
	})

	client.CommandArgs([]string{"e2e:prepare", "--credentials=" + credsPath}).
		AssertSuccessful().
		AssertErrorOutputContains("Pruned 3 legacy E2E user(s); prepared 10 verified Sex Workers and 5 Sex Enjoyers")

	client.AssertDatabaseHas("users", db.Values{"id": realUser.ID, "email": "real-dev@gmail.com"})
	client.AssertDatabaseMissing("users", db.Values{"email": "worker-scanmap-old123@example.com"})
	client.AssertDatabaseMissing("users", db.Values{"email": "enjoyer-scanmap-old123@example.com"})
	client.AssertDatabaseMissing("users", db.Values{"email": "datepicker-old123@example.com"})

	raw, err := os.ReadFile(credsPath)
	if err != nil {
		t.Fatalf("read credentials file: %v", err)
	}
	var creds commands.E2ECredentialsFile
	if err := json.Unmarshal(raw, &creds); err != nil {
		t.Fatalf("unmarshal credentials file: %v", err)
	}
	if len(creds.Workers) != 10 {
		t.Fatalf("workers count = %d, want 10", len(creds.Workers))
	}
	if len(creds.Enjoyers) != 5 {
		t.Fatalf("enjoyers count = %d, want 5", len(creds.Enjoyers))
	}

	firstWorkerCred := creds.Workers[0]
	firstEnjoyerCred := creds.Enjoyers[0]

	client.Post("/login", url.Values{
		"email":    {firstWorkerCred.Email},
		"password": {firstWorkerCred.Password},
	}).AssertRedirect("/worker")

	workerUser, err := model.Query[models.User]().WhereEq("email", firstWorkerCred.Email).First(client.Context())
	if err != nil {
		t.Fatalf("load seeded worker %s: %v", firstWorkerCred.Email, err)
	}
	profile, err := model.Query[models.SexWorkerProfile]().WhereEq("user_id", workerUser.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load seeded worker profile: %v", err)
	}
	if profile.VerificationStatus != models.VerificationVerified {
		t.Errorf("verification_status = %q, want verified", profile.VerificationStatus)
	}
	if profile.Availability != models.AvailabilityOnline {
		t.Errorf("availability = %q, want online", profile.Availability)
	}
	if profile.PresenceLat == nil || profile.PresenceLng == nil {
		t.Fatal("expected seeded worker to have Nairobi/Kiambu presence coordinates")
	}
	if firstWorkerCred.LocationName == "" || firstWorkerCred.Latitude == nil || firstWorkerCred.Longitude == nil {
		t.Fatal("expected credentials file to record worker location metadata")
	}
	if *profile.PresenceLat != *firstWorkerCred.Latitude || *profile.PresenceLng != *firstWorkerCred.Longitude {
		t.Errorf(
			"presence coords = (%v, %v), want (%v, %v)",
			*profile.PresenceLat,
			*profile.PresenceLng,
			*firstWorkerCred.Latitude,
			*firstWorkerCred.Longitude,
		)
	}
	readiness, err := actions.CheckOnlineReadiness(client.Context(), &workerUser, &profile)
	if err != nil {
		t.Fatalf("check readiness: %v", err)
	}
	if !readiness.Ready {
		t.Errorf("expected seeded worker to be ready to go Online, missing: %v", readiness.Missing)
	}

	// Verify seeded workers are discoverable across both Nairobi and Kiambu.
	nairobiResults, nairobiTotal, err := actions.ScanNearbyWorkers(client.Context(), actions.ScanParams{
		ViewerID: realUser.ID,
		Lat:      -1.2864,
		Lng:      36.8172,
		RadiusKM: 10,
	})
	if err != nil {
		t.Fatalf("scan nairobi: %v", err)
	}
	if len(nairobiResults) < 5 {
		t.Errorf("nairobi 10km scan found %d workers, want at least 5", len(nairobiResults))
	}
	if nairobiTotal != len(nairobiResults) {
		t.Errorf("nairobi totalCount = %d, want %d", nairobiTotal, len(nairobiResults))
	}

	kiambuResults, kiambuTotal, err := actions.ScanNearbyWorkers(client.Context(), actions.ScanParams{
		ViewerID: realUser.ID,
		Lat:      -1.1714,
		Lng:      36.8356,
		RadiusKM: 20,
	})
	if err != nil {
		t.Fatalf("scan kiambu: %v", err)
	}
	if len(kiambuResults) < 5 {
		t.Errorf("kiambu 20km scan found %d workers, want at least 5", len(kiambuResults))
	}
	if kiambuTotal != len(kiambuResults) {
		t.Errorf("kiambu totalCount = %d, want %d", kiambuTotal, len(kiambuResults))
	}

	client.Post("/logout", url.Values{}).AssertRedirect("/login")
	client.Post("/login", url.Values{
		"email":    {firstEnjoyerCred.Email},
		"password": {firstEnjoyerCred.Password},
	}).AssertRedirect("/scan")

	enjoyerUser, err := model.Query[models.User]().WhereEq("email", firstEnjoyerCred.Email).First(client.Context())
	if err != nil {
		t.Fatalf("load seeded enjoyer %s: %v", firstEnjoyerCred.Email, err)
	}

	// Mutate the seeded worker (name, bio, Offline, block) and re-run e2e:prepare:
	// it must reuse the exact same user ID, preserve saved password, and reset back to Online at its default location.
	if _, err := actions.UpdateWorkerProfile(client.Context(), &workerUser, "Custom Test Name", "Custom bio"); err != nil {
		t.Fatalf("update worker profile: %v", err)
	}
	if _, err := actions.GoOffline(client.Context(), &workerUser); err != nil {
		t.Fatalf("go offline: %v", err)
	}
	client.Create(factories.Block, func(b *models.Block) {
		b.BlockerID = enjoyerUser.ID
		b.BlockedID = workerUser.ID
	})

	client.CommandArgs([]string{"e2e:prepare", "--credentials=" + credsPath}).AssertSuccessful()

	reloadedWorker, err := model.Query[models.User]().WhereEq("email", firstWorkerCred.Email).First(client.Context())
	if err != nil {
		t.Fatalf("reload worker: %v", err)
	}
	if reloadedWorker.ID != workerUser.ID {
		t.Errorf("worker user ID changed from %d to %d; expected reuse", workerUser.ID, reloadedWorker.ID)
	}
	if reloadedWorker.DisplayName != firstWorkerCred.DisplayName {
		t.Errorf("display_name = %q, want reset to %q", reloadedWorker.DisplayName, firstWorkerCred.DisplayName)
	}

	reloadedProfile, err := model.Query[models.SexWorkerProfile]().WhereEq("user_id", reloadedWorker.ID).First(client.Context())
	if err != nil {
		t.Fatalf("reload worker profile: %v", err)
	}
	if reloadedProfile.Availability != models.AvailabilityOnline {
		t.Errorf("availability = %q, want online after reset", reloadedProfile.Availability)
	}
	if reloadedProfile.PresenceLat == nil || *reloadedProfile.PresenceLat != *firstWorkerCred.Latitude {
		t.Errorf("presence_lat = %v, want %v after reset", reloadedProfile.PresenceLat, *firstWorkerCred.Latitude)
	}
	client.AssertDatabaseMissing("blocks", db.Values{"blocker_id": enjoyerUser.ID, "blocked_id": workerUser.ID})

	// Password from the credentials file must remain unchanged across re-runs.
	rawSecond, err := os.ReadFile(credsPath)
	if err != nil {
		t.Fatalf("read credentials file after rerun: %v", err)
	}
	var credsSecond commands.E2ECredentialsFile
	if err := json.Unmarshal(rawSecond, &credsSecond); err != nil {
		t.Fatalf("unmarshal credentials file after rerun: %v", err)
	}
	if credsSecond.Workers[0].Password != firstWorkerCred.Password {
		t.Error("expected e2e:prepare to preserve existing password from credentials file")
	}
}

func TestPrepareE2EPruneOnlyLeavesReusablePoolIntact(t *testing.T) {
	t.Setenv("E2E_TEST_PASSWORD", "")

	client := tests.New(t, laraveltest.FakeDisk())
	credsPath := filepath.Join(t.TempDir(), ".e2e-accounts.json")

	client.CommandArgs([]string{"e2e:prepare", "--credentials=" + credsPath}).AssertSuccessful()

	client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.Email = "datepicker-temp-123@example.com"
		u.DisplayName = "Datepicker Temp"
		u.Name = "Datepicker Temp"
	})

	client.CommandArgs([]string{"e2e:prepare", "--prune-only"}).
		AssertSuccessful().
		AssertErrorOutputContains("Pruned 1 legacy/ephemeral E2E user(s).")

	client.AssertDatabaseMissing("users", db.Values{"email": "datepicker-temp-123@example.com"})
	client.AssertDatabaseHas("users", db.Values{"email": "e2e-worker-01@mpoko.test"})
}

func TestPrepareE2ERefusesToRunInProduction(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV": "production",
	}))

	client.CommandArgs([]string{"e2e:prepare"}).
		AssertFailed().
		AssertErrorOutputContains("refusing to run e2e:prepare in production")
}
