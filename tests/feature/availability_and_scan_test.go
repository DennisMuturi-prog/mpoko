package feature_test

import (
	"fmt"
	"math"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
)

type workerFixtureOptions struct {
	displayName string
	bio         string
	email       string
	dob         *time.Time
	verified    bool
	underage    bool
	suspended   bool
	withCover   bool
	extraPhotos int
	rates       map[string]int
	notes       map[string]string
}

func createSexWorkerFixture(t *testing.T, client *laraveltest.Client, opts workerFixtureOptions) (models.User, models.SexWorkerProfile) {
	t.Helper()

	userFactory := factories.User.State(factories.SexWorker)
	if opts.suspended {
		userFactory = userFactory.State(factories.Suspended)
	}

	user := client.Create(userFactory, func(u *models.User) {
		if opts.displayName != "" {
			u.DisplayName = opts.displayName
			u.Name = opts.displayName
		}
		if opts.email != "" {
			u.Email = opts.email
		}
		if opts.dob != nil {
			u.DateOfBirth = opts.dob
		}
	})

	profileFactory := factories.SexWorkerProfile.For(user)
	if opts.verified {
		profileFactory = profileFactory.State(factories.VerifiedProfile)
	}
	profile := client.Create(profileFactory, func(p *models.SexWorkerProfile) {
		p.Bio = opts.bio
		if opts.underage {
			p.VerificationStatus = models.VerificationRejected
			p.VerificationLockedUnderage = true
		}
	})

	if opts.withCover {
		client.Create(factories.GalleryPhoto.For(profile).State(factories.CoverPhoto), func(g *models.GalleryPhoto) {
			g.SortOrder = 0
		})
	}
	for i := range opts.extraPhotos {
		order := i + 1
		client.Create(factories.GalleryPhoto.For(profile), func(g *models.GalleryPhoto) {
			g.IsCover = false
			g.SortOrder = order
		})
	}

	for slug, rate := range opts.rates {
		svc, err := factories.FindServiceBySlug(client.Context(), slug)
		if err != nil {
			t.Fatalf("find service %q: %v", slug, err)
		}
		note := opts.notes[slug]
		client.Create(factories.WorkerService.For(profile).For(svc), func(ws *models.WorkerService) {
			ws.RateKES = rate
			ws.Note = note
			ws.Active = true
		})
	}

	return user, profile
}

func setWorkerOnlineDirect(t *testing.T, client *laraveltest.Client, profile *models.SexWorkerProfile, lat, lng float64, seenAt time.Time) {
	t.Helper()

	if err := model.Update(client.Context(), profile, db.Values{
		"availability": models.AvailabilityOnline,
		"presence_lat": &lat,
		"presence_lng": &lng,
		"last_seen_at": &seenAt,
	}); err != nil {
		t.Fatalf("set worker online: %v", err)
	}
}

func TestGoOnlineReadinessGuardsAndSuccess(t *testing.T) {
	client := tests.New(t)
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))

	// Guest is redirected to login on browser requests and gets 401 on JSON requests; Sex Enjoyer receives 403.
	client.Put("/worker/availability", url.Values{"availability": {"online"}, "lat": {"-1.2921"}, "lng": {"36.8219"}}).
		AssertRedirect("/login")
	client.PostJSON("/worker/heartbeat", map[string]any{"lat": -1.2921, "lng": 36.8219}).
		AssertUnauthorized()
	client.ActingAs(&enjoyer).
		PutJSON("/worker/availability", map[string]any{"availability": "online", "lat": -1.2921, "lng": 36.8219}).
		AssertForbidden()
	client.ActingAs(&enjoyer).
		PostJSON("/worker/heartbeat", map[string]any{"lat": -1.2921, "lng": 36.8219}).
		AssertForbidden()

	// 1. Unverified Sex Worker (even with cover photo & Service) is blocked from going Online.
	unverifiedWorker, unverifiedProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Unverified Nia",
		verified:    false,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	client.ActingAs(&unverifiedWorker).
		Get("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertProp("readiness.ready", false).
		AssertPropCount("readiness.missing", 1)

	client.ActingAs(&unverifiedWorker).
		PutJSON("/worker/availability", map[string]any{
			"availability": "online",
			"lat":          -1.2921,
			"lng":          36.8219,
		}).
		AssertUnprocessable().
		AssertInvalidMessage("availability", "Verification")

	client.Refresh(&unverifiedProfile)
	if unverifiedProfile.Availability != models.AvailabilityOffline {
		t.Fatalf("unverified availability = %q, want offline", unverifiedProfile.Availability)
	}

	// 2. Underage-locked Sex Worker is blocked from going Online.
	underageWorker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Locked Worker",
		underage:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	client.ActingAs(&underageWorker).
		PutJSON("/worker/availability", map[string]any{
			"availability": "online",
			"lat":          -1.2921,
			"lng":          36.8219,
		}).
		AssertUnprocessable().
		AssertInvalidMessage("availability", "permanently locked")

	// 3. Verified Sex Worker missing cover photo is blocked.
	noCoverWorker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "No Cover",
		verified:    true,
		withCover:   false,
		rates:       map[string]int{"short-time": 3000},
	})
	client.ActingAs(&noCoverWorker).
		PutJSON("/worker/availability", map[string]any{
			"availability": "online",
			"lat":          -1.2921,
			"lng":          36.8219,
		}).
		AssertUnprocessable().
		AssertInvalidMessage("availability", "cover photo")

	// 4. Verified Sex Worker missing active Service/Rate (including only inactive catalog Service) is blocked.
	noServiceWorker, noServiceProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "No Service",
		verified:    true,
		withCover:   true,
	})
	inactiveSvc := client.Create(factories.Service.State(factories.InactiveService))
	client.Create(factories.WorkerService.For(noServiceProfile).For(inactiveSvc), func(ws *models.WorkerService) {
		ws.RateKES = 4000
		ws.Active = true
	})
	client.ActingAs(&noServiceWorker).
		PutJSON("/worker/availability", map[string]any{
			"availability": "online",
			"lat":          -1.2921,
			"lng":          36.8219,
		}).
		AssertUnprocessable().
		AssertInvalidMessage("availability", "Service")

	// 5. Complete & verified Sex Worker validates GPS coordinates and succeeds going Online.
	readyWorker, readyProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Amara Ready",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})

	client.ActingAs(&readyWorker).
		Get("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertProp("readiness.ready", true).
		AssertPropCount("readiness.missing", 0).
		AssertProp("heartbeatIntervalSeconds", 60)

	// Missing coordinates rejected.
	client.ActingAs(&readyWorker).
		PutJSON("/worker/availability", map[string]any{"availability": "online"}).
		AssertUnprocessable().
		AssertInvalid("lat", "lng")

	// Out-of-range coordinates rejected.
	client.ActingAs(&readyWorker).
		PutJSON("/worker/availability", map[string]any{"availability": "online", "lat": 95.0, "lng": 200.0}).
		AssertUnprocessable().
		AssertInvalid("lat", "lng")

	// Valid Online transition succeeds and persists coordinates + last_seen_at.
	client.ActingAs(&readyWorker).
		PutJSON("/worker/availability", map[string]any{
			"availability": "online",
			"lat":          -1.2921,
			"lng":          36.8219,
		}).
		AssertRedirectToRoute("worker.dashboard")

	client.Refresh(&readyProfile)
	if readyProfile.Availability != models.AvailabilityOnline {
		t.Fatalf("availability = %q, want online", readyProfile.Availability)
	}
	if readyProfile.PresenceLat == nil || readyProfile.PresenceLng == nil || readyProfile.LastSeenAt == nil {
		t.Fatalf("expected presence_lat, presence_lng, and last_seen_at to be populated")
	}
	if math.Abs(*readyProfile.PresenceLat-(-1.2921)) > 1e-6 || math.Abs(*readyProfile.PresenceLng-36.8219) > 1e-6 {
		t.Fatalf("stored coords = (%v, %v), want (-1.2921, 36.8219)", *readyProfile.PresenceLat, *readyProfile.PresenceLng)
	}
}

func TestManualOfflineClearsPresenceAndBusyCannotToggle(t *testing.T) {
	client := tests.New(t)
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Sanaa",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})

	// Go Online and verify visible in Scan.
	client.ActingAs(&worker).
		PutJSON("/worker/availability", map[string]any{
			"availability": "online",
			"lat":          -1.2921,
			"lng":          36.8219,
		}).
		AssertRedirectToRoute("worker.dashboard")

	client.ActingAs(&enjoyer).
		Get("/scan?lat=-1.2921&lng=36.8219").
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertPropCount("results", 1)

	// Go Offline manually: coordinates & last_seen_at immediately cleared and hidden from Scan.
	client.ActingAs(&worker).
		PutJSON("/worker/availability", map[string]any{"availability": "offline"}).
		AssertRedirectToRoute("worker.dashboard")

	client.Refresh(&profile)
	if profile.Availability != models.AvailabilityOffline {
		t.Fatalf("availability = %q, want offline", profile.Availability)
	}
	if profile.PresenceLat != nil || profile.PresenceLng != nil || profile.LastSeenAt != nil {
		t.Fatalf("expected presence fields to be cleared on Offline, got lat=%v lng=%v seen=%v",
			profile.PresenceLat, profile.PresenceLng, profile.LastSeenAt)
	}

	client.ActingAs(&enjoyer).
		Get("/scan?lat=-1.2921&lng=36.8219").
		AssertOK().
		AssertPropCount("results", 0)

	// Busy Sex Worker cannot manually toggle Online or Offline.
	busyWorker, busyProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Busy Maya",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	if err := model.Update(client.Context(), &busyProfile, db.Values{
		"availability": models.AvailabilityBusy,
	}); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&busyWorker).
		PutJSON("/worker/availability", map[string]any{
			"availability": "online",
			"lat":          -1.2921,
			"lng":          36.8219,
		}).
		AssertUnprocessable().
		AssertInvalidMessage("availability", "Busy")

	client.ActingAs(&busyWorker).
		PutJSON("/worker/availability", map[string]any{"availability": "offline"}).
		AssertUnprocessable().
		AssertInvalidMessage("availability", "Busy")

	client.Refresh(&busyProfile)
	if busyProfile.Availability != models.AvailabilityBusy {
		t.Fatalf("busy worker availability changed to %q, want busy", busyProfile.Availability)
	}
}

func TestWorkerHeartbeatUpdatesPresenceWhileOnlineAndConflictsWhenOffline(t *testing.T) {
	client := tests.New(t)
	client.FreezeSecond()

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Kendi",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})

	// Heartbeat fails with 409 when Offline.
	client.ActingAs(&worker).
		PostJSON("/worker/heartbeat", map[string]any{"lat": -1.2921, "lng": 36.8219}).
		AssertConflict().
		AssertJSON(map[string]any{"ok": false})

	// Go Online at t=0.
	client.ActingAs(&worker).
		PutJSON("/worker/availability", map[string]any{
			"availability": "online",
			"lat":          -1.2921,
			"lng":          36.8219,
		}).
		AssertRedirectToRoute("worker.dashboard")

	client.Refresh(&profile)
	initialSeenAt := *profile.LastSeenAt

	// Advance clock by 5 minutes and send a heartbeat with updated GPS coordinates.
	client.Travel(5 * time.Minute)

	client.ActingAs(&worker).
		PostJSON("/worker/heartbeat", map[string]any{"lat": -1.2855, "lng": 36.8190}).
		AssertOK().
		AssertJSON(map[string]any{"ok": true})

	client.Refresh(&profile)
	if profile.LastSeenAt == nil || !profile.LastSeenAt.After(initialSeenAt) {
		t.Fatalf("expected last_seen_at (%v) to advance after initial (%v)", profile.LastSeenAt, initialSeenAt)
	}
	if math.Abs(*profile.PresenceLat-(-1.2855)) > 1e-6 || math.Abs(*profile.PresenceLng-36.8190) > 1e-6 {
		t.Fatalf("heartbeat coords = (%v, %v), want (-1.2855, 36.8190)", *profile.PresenceLat, *profile.PresenceLng)
	}

	// Heartbeat fails with 409 when Busy.
	if err := model.Update(client.Context(), &profile, db.Values{
		"availability": models.AvailabilityBusy,
	}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&worker).
		PostJSON("/worker/heartbeat", map[string]any{"lat": -1.2800, "lng": 36.8100}).
		AssertConflict()
}

func TestExpireInactiveWorkersJobFlipsStaleWorkersOffline(t *testing.T) {
	client := tests.New(t)
	client.FreezeSecond()

	staleWorker, staleProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Stale Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	freshWorker, freshProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Fresh Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	_, busyProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Busy Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})

	// Both Online workers go Online at t=0.
	client.ActingAs(&staleWorker).
		PutJSON("/worker/availability", map[string]any{"availability": "online", "lat": -1.2921, "lng": 36.8219}).
		AssertRedirectToRoute("worker.dashboard")
	client.ActingAs(&freshWorker).
		PutJSON("/worker/availability", map[string]any{"availability": "online", "lat": -1.2930, "lng": 36.8220}).
		AssertRedirectToRoute("worker.dashboard")

	// Mark Busy worker with an old timestamp to confirm Busy workers are never expired by inactivity job.
	oldTime := date.Now(client.Context()).UTC().Add(-2 * time.Hour)
	if err := model.Update(client.Context(), &busyProfile, db.Values{
		"availability": models.AvailabilityBusy,
		"last_seen_at": &oldTime,
	}); err != nil {
		t.Fatal(err)
	}

	// At t+15m, Fresh Worker sends a heartbeat.
	client.Travel(15 * time.Minute)
	client.ActingAs(&freshWorker).
		PostJSON("/worker/heartbeat", map[string]any{"lat": -1.2931, "lng": 36.8221}).
		AssertOK()

	// At t+31m, Stale Worker is 31m inactive (> 30m), while Fresh Worker is 16m active (< 30m).
	client.Travel(16 * time.Minute)
	client.Attempt(jobs.ExpireInactiveWorkers{}).AssertSucceeded()

	client.Refresh(&staleProfile)
	if staleProfile.Availability != models.AvailabilityOffline {
		t.Fatalf("stale worker availability = %q, want offline", staleProfile.Availability)
	}
	if staleProfile.PresenceLat != nil || staleProfile.PresenceLng != nil || staleProfile.LastSeenAt != nil {
		t.Fatalf("expected stale worker presence cleared, got lat=%v lng=%v seen=%v",
			staleProfile.PresenceLat, staleProfile.PresenceLng, staleProfile.LastSeenAt)
	}

	client.Refresh(&freshProfile)
	if freshProfile.Availability != models.AvailabilityOnline {
		t.Fatalf("fresh worker availability = %q, want online", freshProfile.Availability)
	}
	if freshProfile.PresenceLat == nil || freshProfile.PresenceLng == nil || freshProfile.LastSeenAt == nil {
		t.Fatalf("expected fresh worker presence preserved")
	}

	client.Refresh(&busyProfile)
	if busyProfile.Availability != models.AvailabilityBusy {
		t.Fatalf("busy worker availability = %q, want busy", busyProfile.Availability)
	}
}

func TestScanNearbyWorkersFilteringOrderingAndExclusions(t *testing.T) {
	client := tests.New(t)
	now := date.Now(client.Context()).UTC()

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))
	someWorker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{displayName: "Role Check", verified: true})

	// Access control: guest redirected, Sex Worker gets 403.
	client.Get("/scan").AssertRedirect("/login")
	client.ActingAs(&someWorker).Get("/scan").AssertForbidden()

	// Without coordinates, /scan loads catalog services and empty results.
	client.ActingAs(&enjoyer).
		Get("/scan").
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertProp("hasLocation", false).
		AssertPropCount("services", 6).
		AssertPropCount("results", 0).
		AssertProp("filters.radius_km", 10.0)

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatal(err)
	}
	massage, err := factories.FindServiceBySlug(client.Context(), "massage")
	if err != nil {
		t.Fatal(err)
	}

	// Origin: Nairobi CBD (-1.2921, 36.8219).
	originLat, originLng := -1.2921, 36.8219

	// ~0.33 km away -> < 0.5 km away (approx 0.5).
	nearUser, nearProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Near Amina",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000, "massage": 7000},
	})
	setWorkerOnlineDirect(t, client, &nearProfile, -1.2891, 36.8219, now)

	// ~2.22 km away -> ~2.5 km away (approx 2.5).
	midUser, midProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Mid Zawadi",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 5000, "1-hour": 8000},
	})
	setWorkerOnlineDirect(t, client, &midProfile, -1.2721, 36.8219, now)

	// ~7.12 km away -> ~7.5 km away (approx 7.5).
	far10User, far10Profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Far10 Malaika",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"overnight": 15000},
	})
	setWorkerOnlineDirect(t, client, &far10Profile, -1.2281, 36.8219, now)

	// ~18.0 km away -> outside default 10 km, inside 25 km max.
	far20User, far20Profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Far20 Talia",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 2500},
	})
	setWorkerOnlineDirect(t, client, &far20Profile, -1.1302, 36.8219, now)

	// ~32 km away -> outside max clamped 25 km.
	_, beyondProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Beyond30",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 2000},
	})
	setWorkerOnlineDirect(t, client, &beyondProfile, -1.0040, 36.8219, now)

	// Excluded workers right at origin: Offline, Busy, Unverified, Suspended.
	_, _ = createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Offline Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 2000},
	})

	_, busyProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Busy Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 2000},
	})
	busyLat, busyLng := -1.2920, 36.8218
	if err := model.Update(client.Context(), &busyProfile, db.Values{
		"availability": models.AvailabilityBusy,
		"presence_lat": &busyLat,
		"presence_lng": &busyLng,
		"last_seen_at": &now,
	}); err != nil {
		t.Fatal(err)
	}

	_, unverifiedProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Unverified Online",
		verified:    false,
		withCover:   true,
		rates:       map[string]int{"short-time": 2000},
	})
	setWorkerOnlineDirect(t, client, &unverifiedProfile, -1.2920, 36.8218, now)

	_, suspendedProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Suspended Online",
		verified:    true,
		suspended:   true,
		withCover:   true,
		rates:       map[string]int{"short-time": 2000},
	})
	setWorkerOnlineDirect(t, client, &suspendedProfile, -1.2920, 36.8218, now)

	type scanPageProps struct {
		HasLocation bool
		Results     []actions.ScanResultCard
		RadiusKM    float64
	}

	getScan := func(query string) scanPageProps {
		res := client.ActingAs(&enjoyer).
			Get("/scan?" + query).
			AssertOK().
			AssertInertia("Enjoyer/Scan")
		return scanPageProps{
			HasLocation: res.Prop[bool]("hasLocation"),
			Results:     res.Prop[[]actions.ScanResultCard]("results"),
			RadiusKM:    res.Prop[float64]("filters.radius_km"),
		}
	}

	// Default 10 km Scan: nearest-first [Near, Mid, Far10].
	defaultScan := getScan(fmt.Sprintf("lat=%f&lng=%f", originLat, originLng))
	if !defaultScan.HasLocation || defaultScan.RadiusKM != 10 {
		t.Fatalf("default scan header = (hasLocation=%v, radius=%v), want (true, 10)", defaultScan.HasLocation, defaultScan.RadiusKM)
	}
	if len(defaultScan.Results) != 3 {
		t.Fatalf("default 10km results count = %d, want 3", len(defaultScan.Results))
	}
	gotIDs := []int64{defaultScan.Results[0].WorkerID, defaultScan.Results[1].WorkerID, defaultScan.Results[2].WorkerID}
	wantIDs := []int64{nearUser.ID, midUser.ID, far10User.ID}
	for i := range wantIDs {
		if gotIDs[i] != wantIDs[i] {
			t.Fatalf("result[%d].worker_id = %d, want %d (full order: %v)", i, gotIDs[i], wantIDs[i], gotIDs)
		}
	}
	if defaultScan.Results[0].ApproximateDistanceKM != 0.5 || defaultScan.Results[0].DistanceLabel != "< 0.5 km away" {
		t.Errorf("near distance = (%v, %q), want (0.5, '< 0.5 km away')", defaultScan.Results[0].ApproximateDistanceKM, defaultScan.Results[0].DistanceLabel)
	}
	if defaultScan.Results[1].ApproximateDistanceKM != 2.5 || defaultScan.Results[1].DistanceLabel != "~2.5 km away" {
		t.Errorf("mid distance = (%v, %q), want (2.5, '~2.5 km away')", defaultScan.Results[1].ApproximateDistanceKM, defaultScan.Results[1].DistanceLabel)
	}
	if defaultScan.Results[0].MinRateKES == nil || *defaultScan.Results[0].MinRateKES != 3000 {
		t.Errorf("near min_rate_kes = %v, want 3000", defaultScan.Results[0].MinRateKES)
	}
	if defaultScan.Results[0].CoverPhotoURL == nil || !strings.HasPrefix(*defaultScan.Results[0].CoverPhotoURL, "/gallery-photos/") {
		t.Errorf("near cover_photo_url = %v, want /gallery-photos/...", defaultScan.Results[0].CoverPhotoURL)
	}

	// Radius clamping upper bound: radius_km=50 clamps to 25 km (includes Far20, still excludes Beyond30).
	clampedMax := getScan(fmt.Sprintf("lat=%f&lng=%f&radius_km=50", originLat, originLng))
	if clampedMax.RadiusKM != 25 {
		t.Fatalf("clamped max radius = %v, want 25", clampedMax.RadiusKM)
	}
	if len(clampedMax.Results) != 4 || clampedMax.Results[3].WorkerID != far20User.ID {
		t.Fatalf("25km scan results = %d (last=%v), want 4 with last=%d", len(clampedMax.Results), clampedMax.Results, far20User.ID)
	}

	// Radius clamping lower bound: radius_km=0.2 clamps to 1 km (only Near).
	clampedMin := getScan(fmt.Sprintf("lat=%f&lng=%f&radius_km=0.2", originLat, originLng))
	if clampedMin.RadiusKM != 1 {
		t.Fatalf("clamped min radius = %v, want 1", clampedMin.RadiusKM)
	}
	if len(clampedMin.Results) != 1 || clampedMin.Results[0].WorkerID != nearUser.ID {
		t.Fatalf("1km scan results = %d, want 1 (Near)", len(clampedMin.Results))
	}

	// Service filter: Short Time returns [Near, Mid].
	byService := getScan(fmt.Sprintf("lat=%f&lng=%f&service_id=%d", originLat, originLng, shortTime.ID))
	if len(byService.Results) != 2 || byService.Results[0].WorkerID != nearUser.ID || byService.Results[1].WorkerID != midUser.ID {
		t.Fatalf("service filter results = %+v, want [Near, Mid]", byService.Results)
	}

	// Max Rate filter alone: max_rate_kes=4000 returns [Near].
	byMaxRate := getScan(fmt.Sprintf("lat=%f&lng=%f&max_rate_kes=4000", originLat, originLng))
	if len(byMaxRate.Results) != 1 || byMaxRate.Results[0].WorkerID != nearUser.ID {
		t.Fatalf("max_rate_kes filter results = %+v, want [Near]", byMaxRate.Results)
	}

	// Combined Service + Max Rate filter: Massage <= 4000 returns empty (Near's Massage is 7000).
	byServiceAndRate := getScan(fmt.Sprintf("lat=%f&lng=%f&service_id=%d&max_rate_kes=4000", originLat, originLng, massage.ID))
	if len(byServiceAndRate.Results) != 0 {
		t.Fatalf("massage <= 4000 results = %d, want 0", len(byServiceAndRate.Results))
	}
}

func TestScanAndWorkerProfileNeverExposeExactGPSOrPrivatePII(t *testing.T) {
	client := tests.New(t)
	now := date.Now(client.Context()).UTC()

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))
	secretDOB := time.Date(1998, time.April, 17, 0, 0, 0, 0, time.UTC)
	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Private Luxe",
		bio:         "Discreet companion in Westlands.",
		email:       "secret-worker-email@example.com",
		dob:         &secretDOB,
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})

	exactLat := -1.281374
	exactLng := 36.814923
	setWorkerOnlineDirect(t, client, &profile, exactLat, exactLng, now)

	forbiddenSnippets := []string{
		"presence_lat",
		"presence_lng",
		"-1.281374",
		"36.814923",
		"-1.28137",
		"36.81492",
		"secret-worker-email@example.com",
		"1998-04-17",
		"storage_path",
		"verification_provider_ref",
	}

	// 1. Inspect raw Inertia response & props of /scan.
	scanRes := client.ActingAs(&enjoyer).
		Get("/scan?lat=-1.292100&lng=36.821900").
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertPropMissing("results.0.presence_lat").
		AssertPropMissing("results.0.presence_lng")

	for _, secret := range forbiddenSnippets {
		if strings.Contains(scanRes.Body, secret) {
			t.Errorf("/scan payload leaked forbidden value %q", secret)
		}
	}

	results := scanRes.Prop[[]actions.ScanResultCard]("results")
	if len(results) != 1 {
		t.Fatalf("expected 1 scan result, got %d", len(results))
	}
	card := results[0]
	if card.ZoneLat == exactLat || card.ZoneLng == exactLng {
		t.Errorf("fuzzy zone (%v, %v) must not equal exact coords (%v, %v)", card.ZoneLat, card.ZoneLng, exactLat, exactLng)
	}
	if card.ZoneRadiusM != actions.FuzzyZoneRadiusM {
		t.Errorf("zone_radius_m = %d, want %d", card.ZoneRadiusM, actions.FuzzyZoneRadiusM)
	}

	// 2. Inspect raw Inertia response & props of /workers/{user}.
	profileRes := client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/workers/%d?lat=-1.292100&lng=36.821900", worker.ID)).
		AssertOK().
		AssertInertia("Enjoyer/WorkerProfile").
		AssertPropMissing("worker.presence_lat").
		AssertPropMissing("worker.presence_lng").
		AssertPropMissing("worker.email").
		AssertPropMissing("worker.date_of_birth")

	for _, secret := range forbiddenSnippets {
		if strings.Contains(profileRes.Body, secret) {
			t.Errorf("/workers/{user} payload leaked forbidden value %q", secret)
		}
	}
}

func TestDiscoveredWorkerProfileViewAndAccessControl(t *testing.T) {
	client := tests.New(t)
	now := date.Now(client.Context()).UTC()

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))
	otherWorker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{displayName: "Viewer Worker", verified: true})

	targetWorker, targetProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Zuri Nairobi",
		bio:         "Warm, discreet, and punctual.",
		verified:    true,
		withCover:   true,
		extraPhotos: 2,
		rates:       map[string]int{"short-time": 3500, "1-hour": 6000},
		notes:       map[string]string{"short-time": "Westlands and Kilimani outcalls"},
	})
	setWorkerOnlineDirect(t, client, &targetProfile, -1.2721, 36.8219, now)

	unverifiedWorker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Unverified Target",
		verified:    false,
		withCover:   true,
	})
	suspendedWorker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Suspended Target",
		verified:    true,
		suspended:   true,
		withCover:   true,
	})

	// Access control checks.
	client.Get(fmt.Sprintf("/workers/%d", targetWorker.ID)).AssertRedirect("/login")
	client.ActingAs(&otherWorker).Get(fmt.Sprintf("/workers/%d", targetWorker.ID)).AssertForbidden()
	client.ActingAs(&enjoyer).Get(fmt.Sprintf("/workers/%d", unverifiedWorker.ID)).AssertNotFound()
	client.ActingAs(&enjoyer).Get(fmt.Sprintf("/workers/%d", suspendedWorker.ID)).AssertNotFound()
	client.ActingAs(&enjoyer).Get(fmt.Sprintf("/workers/%d", enjoyer.ID)).AssertNotFound()
	client.ActingAs(&enjoyer).Get("/workers/999999").AssertNotFound()
	client.ActingAs(&enjoyer).Get("/workers/not-an-id").AssertNotFound()

	// Happy path: full profile with Gallery photos, bio, Services & KES Rates, and approximate distance.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/workers/%d?lat=-1.292100&lng=36.821900&radius_km=15", targetWorker.ID)).
		AssertOK().
		AssertInertia("Enjoyer/WorkerProfile").
		AssertProp("worker.worker_id", targetWorker.ID).
		AssertProp("worker.display_name", "Zuri Nairobi").
		AssertProp("worker.bio", "Warm, discreet, and punctual.").
		AssertProp("worker.availability", "online").
		AssertProp("worker.approximate_distance_km", 2.5).
		AssertProp("worker.distance_label", "~2.5 km away").
		AssertPropCount("worker.gallery_photos", 3).
		AssertPropCount("worker.services", 2).
		AssertProp("worker.services.0.name", "Short Time").
		AssertProp("worker.services.0.rate_kes", 3500).
		AssertProp("worker.services.0.note", "Westlands and Kilimani outcalls").
		AssertProp("worker.rating_count", 0).
		AssertProp("backToScanUrl", "/scan?lat=-1.292100&lng=36.821900&radius_km=15")
}

func TestOnlineSexWorkerFlippedOfflineAndExcludedFromUnfilteredScanWhenProfileIncomplete(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	now := date.Now(client.Context()).UTC()

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))
	admin := client.Create(factories.User.State(factories.SexEnjoyer, factories.Admin))
	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}
	massage, err := factories.FindServiceBySlug(client.Context(), "massage")
	if err != nil {
		t.Fatalf("find massage service: %v", err)
	}

	// 1. Online Sex Worker deletes their last Gallery photo -> flipped Offline, presence cleared, hidden from unfiltered Scan.
	photoWorker, photoProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Photo Delete Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	setWorkerOnlineDirect(t, client, &photoProfile, -1.2921, 36.8219, now)

	onlyPhoto, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", photoProfile.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("load cover photo: %v", err)
	}

	client.ActingAs(&enjoyer).
		Get("/scan?lat=-1.2921&lng=36.8219").
		AssertOK().
		AssertPropCount("results", 1)

	client.ActingAs(&photoWorker).
		Delete(fmt.Sprintf("/worker/gallery/%d", onlyPhoto.ID)).
		AssertRedirect("/worker/profile")

	client.Refresh(&photoProfile)
	if photoProfile.Availability != models.AvailabilityOffline {
		t.Fatalf("availability after deleting last photo = %q, want offline", photoProfile.Availability)
	}
	if photoProfile.PresenceLat != nil || photoProfile.PresenceLng != nil || photoProfile.LastSeenAt != nil {
		t.Fatalf("expected presence cleared after deleting last photo, got lat=%v lng=%v seen=%v",
			photoProfile.PresenceLat, photoProfile.PresenceLng, photoProfile.LastSeenAt)
	}

	client.ActingAs(&enjoyer).
		Get("/scan?lat=-1.2921&lng=36.8219").
		AssertOK().
		AssertPropCount("results", 0)

	// 2. Online Sex Worker disables all Services -> flipped Offline, presence cleared, hidden from unfiltered Scan.
	svcWorker, svcProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Service Sync Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	setWorkerOnlineDirect(t, client, &svcProfile, -1.2921, 36.8219, now)

	client.ActingAs(&enjoyer).
		Get("/scan?lat=-1.2921&lng=36.8219").
		AssertOK().
		AssertPropCount("results", 1)

	client.ActingAs(&svcWorker).
		PutJSON("/worker/services", map[string]any{
			"services": []map[string]any{
				{"service_id": shortTime.ID, "enabled": false, "rate_kes": 0, "note": ""},
			},
		}).
		AssertRedirect("/worker/profile")

	client.Refresh(&svcProfile)
	if svcProfile.Availability != models.AvailabilityOffline {
		t.Fatalf("availability after disabling all services = %q, want offline", svcProfile.Availability)
	}
	if svcProfile.PresenceLat != nil || svcProfile.PresenceLng != nil || svcProfile.LastSeenAt != nil {
		t.Fatalf("expected presence cleared after disabling all services")
	}

	client.ActingAs(&enjoyer).
		Get("/scan?lat=-1.2921&lng=36.8219").
		AssertOK().
		AssertPropCount("results", 0)

	// 3. Admin deactivates the only active Service offered by an Online Sex Worker -> flipped Offline,
	// while another Online Sex Worker who still has a different active Service stays Online!
	_, affectedProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Only Massage Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"massage": 5000},
	})
	setWorkerOnlineDirect(t, client, &affectedProfile, -1.2921, 36.8219, now)

	stayingUser, stayingProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Multi Service Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"massage": 5000, "short-time": 3000},
	})
	setWorkerOnlineDirect(t, client, &stayingProfile, -1.2921, 36.8219, now)

	client.ActingAs(&admin).
		PatchJSON(fmt.Sprintf("/admin/services/%d", massage.ID), map[string]any{
			"name":   massage.Name,
			"active": false,
		}).
		AssertRedirect("/admin")

	client.Refresh(&affectedProfile)
	if affectedProfile.Availability != models.AvailabilityOffline || affectedProfile.PresenceLat != nil || affectedProfile.PresenceLng != nil || affectedProfile.LastSeenAt != nil {
		t.Fatalf("expected worker with only deactivated service to be flipped offline with cleared presence, got %+v", affectedProfile)
	}

	client.Refresh(&stayingProfile)
	if stayingProfile.Availability != models.AvailabilityOnline {
		t.Fatalf("expected worker with another active service to remain online, got %q", stayingProfile.Availability)
	}

	// 4. Defense-in-depth: even if an Online row in DB lacks a cover photo or active Service,
	// unfiltered Scan excludes them while still returning complete Online Sex Workers.
	_, noCoverOnline := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "No Cover DB Online",
		verified:    true,
		withCover:   false,
		rates:       map[string]int{"short-time": 3000},
	})
	setWorkerOnlineDirect(t, client, &noCoverOnline, -1.2921, 36.8219, now)

	_, noServiceOnline := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "No Service DB Online",
		verified:    true,
		withCover:   true,
	})
	setWorkerOnlineDirect(t, client, &noServiceOnline, -1.2921, 36.8219, now)

	scanRes := client.ActingAs(&enjoyer).
		Get("/scan?lat=-1.2921&lng=36.8219").
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertPropCount("results", 1).
		AssertProp("results.0.worker_id", stayingUser.ID)
	_ = scanRes
}

func seedWorkerRatings(t *testing.T, client *laraveltest.Client, worker models.User, serviceID int64, scores ...int) {
	t.Helper()

	for _, score := range scores {
		rater := client.Create(factories.User.State(factories.SexEnjoyer))
		_, linkUp := completedLinkUpFixture(t, client, worker, rater, serviceID)
		if _, err := actions.SubmitRating(client.Context(), &rater, linkUp.ID, score, ""); err != nil {
			t.Fatalf("submit rating (%d) for worker %d: %v", score, worker.ID, err)
		}
	}
}

func TestScanRankScoreFormula(t *testing.T) {
	// Closer beats farther at equal ratings (both unrated and highly rated).
	if actions.ScanRankScore(1.0, 0, 0) <= actions.ScanRankScore(4.0, 0, 0) {
		t.Fatalf("expected closer unrated (1km=%f) to beat farther unrated (4km=%f)",
			actions.ScanRankScore(1.0, 0, 0), actions.ScanRankScore(4.0, 0, 0))
	}
	if actions.ScanRankScore(1.0, 25, 5) <= actions.ScanRankScore(4.0, 25, 5) {
		t.Fatalf("expected closer 5-star (1km=%f) to beat farther 5-star (4km=%f)",
			actions.ScanRankScore(1.0, 25, 5), actions.ScanRankScore(4.0, 25, 5))
	}

	// At equal distance: 5★×5 > 5★×1 (Bayesian confidence) > unrated > 2★×3 > 1★×3.
	fiveByFive := actions.ScanRankScore(1.0, 25, 5)
	fiveByOne := actions.ScanRankScore(1.0, 5, 1)
	unrated := actions.ScanRankScore(1.0, 0, 0)
	twoByThree := actions.ScanRankScore(1.0, 6, 3)
	oneByThree := actions.ScanRankScore(1.0, 3, 3)

	if !(fiveByFive > fiveByOne && fiveByOne > unrated && unrated > twoByThree && twoByThree > oneByThree) {
		t.Fatalf("unexpected equal-distance score ordering: 5x5=%f 5x1=%f unrated=%f 2x3=%f 1x3=%f",
			fiveByFive, fiveByOne, unrated, twoByThree, oneByThree)
	}

	// Cross-distance trade-off: nearby strongly-rated beats slightly closer poorly-rated,
	// while very close unrated still beats far 5-star.
	closeUnrated := actions.ScanRankScore(0.5, 0, 0)
	nearbyFiveStar := actions.ScanRankScore(1.5, 25, 5)
	closeOneStar := actions.ScanRankScore(0.5, 5, 5)
	farFiveStar := actions.ScanRankScore(8.0, 25, 5)

	if !(closeUnrated > nearbyFiveStar && nearbyFiveStar > closeOneStar && closeOneStar > farFiveStar) {
		t.Fatalf("unexpected cross-distance score ordering: closeUnrated=%f nearby5x5=%f close1x5=%f far5x5=%f",
			closeUnrated, nearbyFiveStar, closeOneStar, farFiveStar)
	}
}

func TestScanRankingByRatingsAtEqualDistance(t *testing.T) {
	client := tests.New(t)
	now := date.Now(client.Context()).UTC()

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))
	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	originLat, originLng := -1.2921, 36.8219
	// All 4 Online Sex Workers sit at the exact same location (~1.0 km north of origin).
	workerLat, workerLng := -1.2831, 36.8219

	// Seed in reverse rank order (D, C, B, A) so insertion/profile ID order cannot mask SQL ranking.
	workerD, profileD := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Worker D Low",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	seedWorkerRatings(t, client, workerD, shortTime.ID, 2, 2, 2)
	setWorkerOnlineDirect(t, client, &profileD, workerLat, workerLng, now)

	workerC, profileC := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Worker C Unrated",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	setWorkerOnlineDirect(t, client, &profileC, workerLat, workerLng, now)

	workerB, profileB := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Worker B One Five",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	seedWorkerRatings(t, client, workerB, shortTime.ID, 5)
	setWorkerOnlineDirect(t, client, &profileB, workerLat, workerLng, now)

	workerA, profileA := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Worker A Five Fives",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	seedWorkerRatings(t, client, workerA, shortTime.ID, 5, 5, 5, 5, 5)
	setWorkerOnlineDirect(t, client, &profileA, workerLat, workerLng, now)

	// 1. Verify actions.ScanNearbyWorkers directly.
	cards, totalCount, err := actions.ScanNearbyWorkers(client.Context(), actions.ScanParams{
		ViewerID: enjoyer.ID,
		Lat:      originLat,
		Lng:      originLng,
		RadiusKM: 10,
	})
	if err != nil {
		t.Fatalf("ScanNearbyWorkers: %v", err)
	}
	if totalCount != 4 || len(cards) != 4 {
		t.Fatalf("got len=%d totalCount=%d, want 4/4", len(cards), totalCount)
	}

	wantOrder := []int64{workerA.ID, workerB.ID, workerC.ID, workerD.ID}
	for i, wantID := range wantOrder {
		if cards[i].WorkerID != wantID {
			t.Fatalf("cards[%d].WorkerID = %d, want %d (got [%d, %d, %d, %d])",
				i, cards[i].WorkerID, wantID, cards[0].WorkerID, cards[1].WorkerID, cards[2].WorkerID, cards[3].WorkerID)
		}
	}

	if cards[0].RatingAverage == nil || *cards[0].RatingAverage != 5.0 || cards[0].RatingCount != 5 {
		t.Errorf("Worker A rating = (%v, %d), want (5.0, 5)", cards[0].RatingAverage, cards[0].RatingCount)
	}
	if cards[1].RatingAverage == nil || *cards[1].RatingAverage != 5.0 || cards[1].RatingCount != 1 {
		t.Errorf("Worker B rating = (%v, %d), want (5.0, 1)", cards[1].RatingAverage, cards[1].RatingCount)
	}
	if cards[2].RatingAverage != nil || cards[2].RatingCount != 0 {
		t.Errorf("Worker C rating = (%v, %d), want (nil, 0)", cards[2].RatingAverage, cards[2].RatingCount)
	}
	if cards[3].RatingAverage == nil || *cards[3].RatingAverage != 2.0 || cards[3].RatingCount != 3 {
		t.Errorf("Worker D rating = (%v, %d), want (2.0, 3)", cards[3].RatingAverage, cards[3].RatingCount)
	}

	// 2. Verify GET /scan Inertia response returns the exact same order, totalCount, and rating fields.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/scan?lat=%f&lng=%f&radius_km=10", originLat, originLng)).
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertProp("hasLocation", true).
		AssertProp("totalCount", 4).
		AssertPropCount("results", 4).
		AssertProp("results.0.worker_id", workerA.ID).
		AssertProp("results.0.rating_average", 5.0).
		AssertProp("results.0.rating_count", 5).
		AssertProp("results.1.worker_id", workerB.ID).
		AssertProp("results.1.rating_average", 5.0).
		AssertProp("results.1.rating_count", 1).
		AssertProp("results.2.worker_id", workerC.ID).
		AssertProp("results.2.rating_average", nil).
		AssertProp("results.2.rating_count", 0).
		AssertProp("results.3.worker_id", workerD.ID).
		AssertProp("results.3.rating_average", 2.0).
		AssertProp("results.3.rating_count", 3)
}

func TestScanRankingBalancesDistanceAndRatings(t *testing.T) {
	client := tests.New(t)
	now := date.Now(client.Context()).UTC()

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))
	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	originLat, originLng := -1.2921, 36.8219
	// Coordinates north of Nairobi CBD:
	//   -1.2876 => ~0.50 km
	//   -1.2786 => ~1.50 km
	//   -1.2201 => ~8.01 km
	closeLat := -1.2876
	nearbyLat := -1.2786
	farLat := -1.2201

	// Double-check the reference Go scoring formula matches our expected ordering for these exact coordinates.
	closeKM := actions.HaversineKM(originLat, originLng, closeLat, originLng)
	nearbyKM := actions.HaversineKM(originLat, originLng, nearbyLat, originLng)
	farKM := actions.HaversineKM(originLat, originLng, farLat, originLng)

	scoreCloseUnrated := actions.ScanRankScore(closeKM, 0, 0)
	scoreNearbyFiveStar := actions.ScanRankScore(nearbyKM, 25, 5)
	scoreCloseOneStar := actions.ScanRankScore(closeKM, 5, 5)
	scoreFarFiveStar := actions.ScanRankScore(farKM, 25, 5)
	if !(scoreCloseUnrated > scoreNearbyFiveStar && scoreNearbyFiveStar > scoreCloseOneStar && scoreCloseOneStar > scoreFarFiveStar) {
		t.Fatalf("test coordinate scores out of expected order: closeUnrated=%f nearby5x5=%f close1x5=%f far5x5=%f",
			scoreCloseUnrated, scoreNearbyFiveStar, scoreCloseOneStar, scoreFarFiveStar)
	}

	// Create in reverse rank order so profile ID order cannot match expected output.
	farFiveStar, farFiveProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Far Five Star",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	seedWorkerRatings(t, client, farFiveStar, shortTime.ID, 5, 5, 5, 5, 5)
	setWorkerOnlineDirect(t, client, &farFiveProfile, farLat, originLng, now)

	closeOneStar, closeOneProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Close One Star",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	seedWorkerRatings(t, client, closeOneStar, shortTime.ID, 1, 1, 1, 1, 1)
	setWorkerOnlineDirect(t, client, &closeOneProfile, closeLat, originLng, now)

	nearbyFiveStar, nearbyFiveProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Nearby Five Star",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	seedWorkerRatings(t, client, nearbyFiveStar, shortTime.ID, 5, 5, 5, 5, 5)
	setWorkerOnlineDirect(t, client, &nearbyFiveProfile, nearbyLat, originLng, now)

	closeUnrated, closeUnratedProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Close Unrated",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	setWorkerOnlineDirect(t, client, &closeUnratedProfile, closeLat, originLng, now)

	wantOrder := []int64{closeUnrated.ID, nearbyFiveStar.ID, closeOneStar.ID, farFiveStar.ID}

	// Verify actions.ScanNearbyWorkers directly.
	cards, totalCount, err := actions.ScanNearbyWorkers(client.Context(), actions.ScanParams{
		ViewerID: enjoyer.ID,
		Lat:      originLat,
		Lng:      originLng,
		RadiusKM: 10,
	})
	if err != nil {
		t.Fatalf("ScanNearbyWorkers: %v", err)
	}
	if totalCount != 4 || len(cards) != 4 {
		t.Fatalf("got len=%d totalCount=%d, want 4/4", len(cards), totalCount)
	}
	for i, wantID := range wantOrder {
		if cards[i].WorkerID != wantID {
			t.Fatalf("cards[%d].WorkerID = %d, want %d (got [%d, %d, %d, %d])",
				i, cards[i].WorkerID, wantID, cards[0].WorkerID, cards[1].WorkerID, cards[2].WorkerID, cards[3].WorkerID)
		}
	}

	// Verify GET /scan Inertia response matches the exact cross-distance ranking.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/scan?lat=%f&lng=%f&radius_km=10", originLat, originLng)).
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertProp("totalCount", 4).
		AssertPropCount("results", 4).
		AssertProp("results.0.worker_id", closeUnrated.ID).
		AssertProp("results.1.worker_id", nearbyFiveStar.ID).
		AssertProp("results.2.worker_id", closeOneStar.ID).
		AssertProp("results.3.worker_id", farFiveStar.ID)
}

func TestScanCustomLimitAndNoLocationTotalCount(t *testing.T) {
	client := tests.New(t)
	now := date.Now(client.Context()).UTC()

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))

	// Without coordinates, /scan returns hasLocation=false, totalCount=0, and empty results.
	client.ActingAs(&enjoyer).
		Get("/scan").
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertProp("hasLocation", false).
		AssertProp("totalCount", 0).
		AssertPropCount("results", 0)

	originLat, originLng := -1.2921, 36.8219

	// Create 5 Online Sex Workers from farthest (~5 km) to nearest (~1 km).
	offsets := []float64{0.045, 0.036, 0.027, 0.018, 0.009}
	createdIDs := make([]int64, len(offsets))
	for i, dLat := range offsets {
		worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
			displayName: fmt.Sprintf("Limit Worker %d", i+1),
			verified:    true,
			withCover:   true,
			rates:       map[string]int{"short-time": 3000},
		})
		setWorkerOnlineDirect(t, client, &profile, originLat+dLat, originLng, now)
		createdIDs[i] = worker.ID
	}

	// Custom Limit: 3 returns only the top-3 ranked workers (nearest 3) while totalCount reports all 5.
	cards, totalCount, err := actions.ScanNearbyWorkers(client.Context(), actions.ScanParams{
		ViewerID: enjoyer.ID,
		Lat:      originLat,
		Lng:      originLng,
		RadiusKM: 10,
		Limit:    3,
	})
	if err != nil {
		t.Fatalf("ScanNearbyWorkers with Limit=3: %v", err)
	}
	if len(cards) != 3 {
		t.Fatalf("len(cards) = %d, want 3", len(cards))
	}
	if totalCount != 5 {
		t.Fatalf("totalCount = %d, want 5", totalCount)
	}

	wantTopThree := []int64{createdIDs[4], createdIDs[3], createdIDs[2]}
	for i, wantID := range wantTopThree {
		if cards[i].WorkerID != wantID {
			t.Fatalf("top-3 card[%d].WorkerID = %d, want %d (got [%d, %d, %d])",
				i, cards[i].WorkerID, wantID, cards[0].WorkerID, cards[1].WorkerID, cards[2].WorkerID)
		}
	}
}

func TestScanDefaultCapReturnsTopFiftyWithTotalCount(t *testing.T) {
	client := tests.New(t)
	now := date.Now(client.Context()).UTC()

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))
	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	originLat, originLng := -1.2921, 36.8219

	// Seed 2 clearly lowest-ranked workers FIRST (far ~9 km + 1★×3 ratings, score ~0.275)
	// so their exclusion proves ranking—not insertion order—determines the 50-result cap.
	farLow1, farLowProfile1 := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Far Low One",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	seedWorkerRatings(t, client, farLow1, shortTime.ID, 1, 1, 1)
	setWorkerOnlineDirect(t, client, &farLowProfile1, -1.2111, originLng, now)

	farLow2, farLowProfile2 := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Far Low Two",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	seedWorkerRatings(t, client, farLow2, shortTime.ID, 1, 1, 1)
	setWorkerOnlineDirect(t, client, &farLowProfile2, -1.2129, originLng, now)

	// Seed 49 unrated Online Sex Workers between ~1.0 km and ~5.8 km (scores ~0.70 down to ~0.45).
	for i := range 49 {
		_, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
			displayName: fmt.Sprintf("Mid Online %02d", i+1),
			verified:    true,
			withCover:   true,
			rates:       map[string]int{"short-time": 3500},
		})
		lat := originLat + 0.009 + float64(i)*0.0009
		setWorkerOnlineDirect(t, client, &profile, lat, originLng, now)
	}

	// Seed 1 top-ranked worker LAST (~0.2 km + 5★×5 ratings, score ~0.906).
	topWorker, topProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Top Ranked Star",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	seedWorkerRatings(t, client, topWorker, shortTime.ID, 5, 5, 5, 5, 5)
	setWorkerOnlineDirect(t, client, &topProfile, -1.2903, originLng, now)

	// GET /scan caps results to actions.MaxScanResults (50) while reporting totalCount = 52.
	res := client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/scan?lat=%f&lng=%f&radius_km=10", originLat, originLng)).
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertProp("hasLocation", true).
		AssertProp("totalCount", 52).
		AssertPropCount("results", actions.MaxScanResults).
		AssertProp("results.0.worker_id", topWorker.ID).
		AssertProp("results.0.rating_average", 5.0).
		AssertProp("results.0.rating_count", 5)

	results := res.Prop[[]actions.ScanResultCard]("results")
	if len(results) != actions.MaxScanResults {
		t.Fatalf("len(results) = %d, want %d", len(results), actions.MaxScanResults)
	}
	for _, card := range results {
		if card.WorkerID == farLow1.ID || card.WorkerID == farLow2.ID {
			t.Fatalf("expected low-ranked far worker %d to be excluded by %d-result cap", card.WorkerID, actions.MaxScanResults)
		}
	}
}

func TestScanResultsIncludePokeEligibilityStates(t *testing.T) {
	client := tests.New(t)
	now := date.Now(client.Context()).UTC()

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))
	originLat, originLng := -1.2921, 36.8219

	readyWorker, readyProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Ready Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	setWorkerOnlineDirect(t, client, &readyProfile, -1.2915, originLng, now)

	pendingWorker, pendingProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Pending Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	setWorkerOnlineDirect(t, client, &pendingProfile, -1.2910, originLng, now)
	pendingPoke := client.Create(
		factories.Poke.For(enjoyer, "enjoyer").For(pendingWorker, "worker"),
	)

	chatWorker, chatProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Chat Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	setWorkerOnlineDirect(t, client, &chatProfile, -1.2905, originLng, now)
	acceptedPoke := client.Create(
		factories.Poke.For(enjoyer, "enjoyer").For(chatWorker, "worker").State(factories.AcceptedPoke),
	)
	openConv := client.Create(
		factories.Conversation.For(acceptedPoke).For(chatWorker, "worker").For(enjoyer, "enjoyer"),
	)

	cooldownWorker, cooldownProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Cooldown Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	setWorkerOnlineDirect(t, client, &cooldownProfile, -1.2900, originLng, now)
	client.Create(
		factories.Poke.For(enjoyer, "enjoyer").For(cooldownWorker, "worker").State(factories.DeclinedPoke),
	)

	res := client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/scan?lat=%f&lng=%f&radius_km=10", originLat, originLng)).
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertPropCount("results", 4)

	results := res.Prop[[]actions.ScanResultCard]("results")
	byWorker := make(map[int64]actions.ScanResultCard, len(results))
	for _, card := range results {
		byWorker[card.WorkerID] = card
	}

	if got := byWorker[readyWorker.ID].PokeEligibility; !got.CanPoke || got.Code != "ready" {
		t.Fatalf("readyWorker poke_eligibility = %+v, want can_poke=true code=ready", got)
	}
	if got := byWorker[pendingWorker.ID].PokeEligibility; got.CanPoke || got.Code != "pending_poke" || got.PendingPokeID == nil || *got.PendingPokeID != pendingPoke.ID {
		t.Fatalf("pendingWorker poke_eligibility = %+v, want pending_poke id=%d", got, pendingPoke.ID)
	}
	if got := byWorker[chatWorker.ID].PokeEligibility; got.CanPoke || got.Code != "open_conversation" || got.ExistingConversationID == nil || *got.ExistingConversationID != openConv.ID {
		t.Fatalf("chatWorker poke_eligibility = %+v, want open_conversation id=%d", got, openConv.ID)
	}
	if got := byWorker[cooldownWorker.ID].PokeEligibility; got.CanPoke || got.Code != "decline_cooldown" || got.CooldownEndsAt == nil {
		t.Fatalf("cooldownWorker poke_eligibility = %+v, want decline_cooldown with cooldown_ends_at", got)
	}
}
