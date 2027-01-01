package feature_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// Minimal valid 1x1 lossless WebP (VP8L).
var testWebPBytes = []byte{
	'R', 'I', 'F', 'F', 0x1a, 0x00, 0x00, 0x00,
	'W', 'E', 'B', 'P', 'V', 'P', '8', 'L',
	0x0d, 0x00, 0x00, 0x00, 0x2f, 0x00, 0x00, 0x00,
	0x10, 0x07, 0x10, 0x11, 0x11, 0x88, 0x88, 0xfe,
	0x07, 0x00,
}

func testJPEGBytes(t *testing.T, r, g, b uint8) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}

	return buf.Bytes()
}

func testJPEGWithEXIFBytes(t *testing.T, secret string) []byte {
	t.Helper()

	raw := testJPEGBytes(t, 200, 40, 80)
	payload := append([]byte("Exif\x00\x00"), []byte(secret)...)
	segLen := uint16(len(payload) + 2)

	var out bytes.Buffer
	out.Write(raw[:2]) // SOI 0xFF 0xD8
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, segLen)
	out.Write(payload)
	out.Write(raw[2:])

	return out.Bytes()
}

func testPNGBytes(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(1, 1, color.RGBA{R: 20, G: 160, B: 210, A: 255})

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	return buf.Bytes()
}

func TestCanonicalServicesAreSeededByMigration(t *testing.T) {
	client := tests.New(t)

	services, err := model.Query[models.Service]().
		OrderBy("sort_order").
		OrderBy("id").
		Get(client.Context())
	if err != nil {
		t.Fatalf("query services: %v", err)
	}

	want := []struct {
		name      string
		slug      string
		sortOrder int
	}{
		{"Short Time", "short-time", 1},
		{"1 Hour", "1-hour", 2},
		{"2 Hours", "2-hours", 3},
		{"Overnight", "overnight", 4},
		{"Massage", "massage", 5},
		{"Companionship", "companionship", 6},
	}

	if len(services) != len(want) {
		t.Fatalf("seeded services count = %d, want %d", len(services), len(want))
	}

	for i, w := range want {
		got := services[i]
		if got.Name != w.name || got.Slug != w.slug || got.SortOrder != w.sortOrder || !got.Active {
			t.Errorf("service[%d] = (%q, %q, order=%d, active=%v), want (%q, %q, order=%d, active=true)",
				i, got.Name, got.Slug, got.SortOrder, got.Active, w.name, w.slug, w.sortOrder)
		}
	}

	// Re-running the services seeder is idempotent.
	client.Seed("services")
	client.AssertDatabaseCount("services", 6)
}

func TestSexWorkerCanUpdateProfileAndEnjoyerIsForbidden(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	worker := client.Create(factories.User.State(factories.SexWorker), func(u *models.User) {
		u.DisplayName = "Zuri"
		u.Name = "Zuri"
	})
	profile := client.Create(factories.SexWorkerProfile.For(worker))
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))

	// Guest redirected to login on Sex Worker profile routes.
	client.Get("/worker/profile").AssertRedirect("/login")
	client.Patch("/worker/profile", url.Values{"display_name": {"Guest"}}).AssertRedirect("/login")

	// Sex Enjoyer receives 403 on all Sex Worker profile, services, and gallery management endpoints.
	client.ActingAs(&enjoyer).Get("/worker/profile").AssertForbidden()
	client.ActingAs(&enjoyer).Patch("/worker/profile", url.Values{"display_name": {"Nope"}}).AssertForbidden()
	client.ActingAs(&enjoyer).PutJSON("/worker/services", map[string]any{"services": []any{}}).AssertForbidden()
	client.ActingAs(&enjoyer).Upload("/worker/gallery", nil, webtest.File{
		Field:   "photo",
		Name:    "test.jpg",
		Content: testJPEGBytes(t, 10, 20, 30),
	}).AssertForbidden()
	client.ActingAs(&enjoyer).Put("/worker/gallery/1/cover", nil).AssertForbidden()
	client.ActingAs(&enjoyer).PutJSON("/worker/gallery/order", map[string]any{"photo_ids": []int64{1}}).AssertForbidden()
	client.ActingAs(&enjoyer).Delete("/worker/gallery/1").AssertForbidden()

	// Sex Worker loads profile editor with all 6 canonical Services.
	client.ActingAs(&worker).Get("/worker/profile").
		AssertOK().
		AssertInertia("Worker/Profile").
		AssertPropCount("services", 6).
		AssertProp("maxGalleryPhotos", 10)

	// Sex Worker logs in via real session and updates Display Name and bio.
	workerBrowser := client.NewBrowser()
	workerBrowser.Post("/login", url.Values{
		"email":    {worker.Email},
		"password": {"password"},
	}).AssertRedirect("/worker")

	workerBrowser.
		From("/worker/profile").
		Patch("/worker/profile", url.Values{
			"display_name": {"Amara Luxe"},
			"bio":          {"Warm, discreet, and punctual across Nairobi."},
		}).
		AssertRedirect("/worker/profile").
		AssertOK().
		AssertProp("auth.user.display_name", "Amara Luxe").
		AssertProp("profile.bio", "Warm, discreet, and punctual across Nairobi.")

	client.AssertDatabaseHas("users", db.Values{
		"id":           worker.ID,
		"display_name": "Amara Luxe",
		"name":         "Amara Luxe",
	})
	client.AssertDatabaseHas("sex_worker_profiles", db.Values{
		"id":  profile.ID,
		"bio": "Warm, discreet, and punctual across Nairobi.",
	})
}

func TestWorkerServicesAndKESRatesValidationAndSync(t *testing.T) {
	client := tests.New(t)
	worker := client.Create(factories.User.State(factories.SexWorker))
	profile := client.Create(factories.SexWorkerProfile.For(worker))

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatal(err)
	}
	oneHour, err := factories.FindServiceBySlug(client.Context(), "1-hour")
	if err != nil {
		t.Fatal(err)
	}
	overnight, err := factories.FindServiceBySlug(client.Context(), "overnight")
	if err != nil {
		t.Fatal(err)
	}
	inactiveService := client.Create(factories.Service.State(factories.InactiveService))

	// Rejects zero and negative KES Rates.
	client.ActingAs(&worker).
		From("/worker/profile").
		PutJSON("/worker/services", map[string]any{
			"services": []map[string]any{
				{"service_id": shortTime.ID, "enabled": true, "rate_kes": 0, "note": ""},
				{"service_id": oneHour.ID, "enabled": true, "rate_kes": -500, "note": ""},
			},
		}).
		AssertUnprocessable().
		AssertInvalid("services.0.rate_kes", "services.1.rate_kes")

	// Rejects unknown and inactive Service IDs.
	client.ActingAs(&worker).
		PutJSON("/worker/services", map[string]any{
			"services": []map[string]any{
				{"service_id": 999999, "enabled": true, "rate_kes": 3000, "note": ""},
				{"service_id": inactiveService.ID, "enabled": true, "rate_kes": 3000, "note": ""},
			},
		}).
		AssertUnprocessable().
		AssertInvalid("services.0.service_id", "services.1.service_id")

	// Rejects notes longer than 240 characters.
	client.ActingAs(&worker).
		PutJSON("/worker/services", map[string]any{
			"services": []map[string]any{
				{"service_id": shortTime.ID, "enabled": true, "rate_kes": 3000, "note": strings.Repeat("a", 241)},
			},
		}).
		AssertUnprocessable().
		AssertInvalid("services.0.note")

	// Saves valid enabled Services and KES Rates.
	client.ActingAs(&worker).
		Put("/worker/services", url.Values{
			"services[0][service_id]": {fmt.Sprintf("%d", shortTime.ID)},
			"services[0][enabled]":    {"1"},
			"services[0][rate_kes]":   {"3500"},
			"services[0][note]":       {"Outcall around Kilimani"},
			"services[1][service_id]": {fmt.Sprintf("%d", oneHour.ID)},
			"services[1][enabled]":    {"1"},
			"services[1][rate_kes]":   {"6000"},
			"services[1][note]":       {""},
			"services[2][service_id]": {fmt.Sprintf("%d", overnight.ID)},
			"services[2][enabled]":    {"0"},
			"services[2][rate_kes]":   {""},
			"services[2][note]":       {""},
		}).
		AssertRedirect("/worker/profile").
		AssertOK().
		AssertPropCount("workerServices", 2)

	client.AssertDatabaseHas("worker_services", db.Values{
		"sex_worker_profile_id": profile.ID,
		"service_id":            shortTime.ID,
		"rate_kes":              3500,
		"note":                  "Outcall around Kilimani",
		"active":                true,
	})
	client.AssertDatabaseHas("worker_services", db.Values{
		"sex_worker_profile_id": profile.ID,
		"service_id":            oneHour.ID,
		"rate_kes":              6000,
		"active":                true,
	})
	client.AssertDatabaseCount("worker_services", 2)

	// Disabling short-time and updating 1-hour removes unchecked Service and updates enabled one.
	client.ActingAs(&worker).
		Put("/worker/services", url.Values{
			"services[0][service_id]": {fmt.Sprintf("%d", shortTime.ID)},
			"services[0][enabled]":    {"0"},
			"services[0][rate_kes]":   {""},
			"services[1][service_id]": {fmt.Sprintf("%d", oneHour.ID)},
			"services[1][enabled]":    {"1"},
			"services[1][rate_kes]":   {"7000"},
			"services[1][note]":       {"Updated Rate"},
		}).
		AssertRedirect("/worker/profile").
		AssertOK().
		AssertPropCount("workerServices", 1)

	client.AssertDatabaseMissing("worker_services", db.Values{
		"sex_worker_profile_id": profile.ID,
		"service_id":            shortTime.ID,
	})
	client.AssertDatabaseHas("worker_services", db.Values{
		"sex_worker_profile_id": profile.ID,
		"service_id":            oneHour.ID,
		"rate_kes":              7000,
		"note":                  "Updated Rate",
	})
}

func TestGalleryUploadsFormatsEXIFStrippingAndLimit(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	worker := client.Create(factories.User.State(factories.SexWorker))
	profile := client.Create(factories.SexWorkerProfile.For(worker))

	// Upload JPEG with injected EXIF APP1 + GPS secret payload.
	exifJPEG := testJPEGWithEXIFBytes(t, "GPS_SECRET_COORDS")
	if !bytes.Contains(exifJPEG, []byte{0xFF, 0xE1}) || !bytes.Contains(exifJPEG, []byte("GPS_SECRET_COORDS")) {
		t.Fatal("expected test JPEG fixture to contain EXIF APP1 segment")
	}

	client.ActingAs(&worker).
		From("/worker/profile").
		Upload("/worker/gallery", nil, webtest.File{
			Field:   "photo",
			Name:    "camera_gps.jpg",
			Content: exifJPEG,
		}).
		AssertRedirect("/worker/profile").
		AssertOK().
		AssertPropCount("galleryPhotos", 1)

	// Upload PNG and WebP photos.
	client.ActingAs(&worker).
		Upload("/worker/gallery", nil, webtest.File{
			Field:   "photo",
			Name:    "portrait.png",
			Content: testPNGBytes(t),
		}).
		AssertRedirect("/worker/profile").
		AssertOK().
		AssertPropCount("galleryPhotos", 2)

	client.ActingAs(&worker).
		Upload("/worker/gallery", nil, webtest.File{
			Field:   "photo",
			Name:    "modern.webp",
			Content: testWebPBytes,
		}).
		AssertRedirect("/worker/profile").
		AssertOK().
		AssertPropCount("galleryPhotos", 3)

	// Verify EXIF/GPS metadata was completely stripped from the stored private disk file.
	photos, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", profile.ID).
		OrderBy("sort_order").
		OrderBy("id").
		Get(client.Context())
	if err != nil {
		t.Fatalf("load gallery photos: %v", err)
	}
	if len(photos) != 3 {
		t.Fatalf("gallery photos count = %d, want 3", len(photos))
	}

	// First photo automatically became cover; others did not.
	if !photos[0].IsCover || photos[1].IsCover || photos[2].IsCover {
		t.Errorf("cover flags = [%v, %v, %v], want [true, false, false]",
			photos[0].IsCover, photos[1].IsCover, photos[2].IsCover)
	}

	disk := client.Disk("local")
	disk.AssertExists(photos[0].StoragePath)
	disk.AssertExists(photos[1].StoragePath)
	disk.AssertExists(photos[2].StoragePath)

	storedJPEG, err := disk.Get(client.Context(), photos[0].StoragePath)
	if err != nil {
		t.Fatalf("read stored jpeg from private disk: %v", err)
	}
	if _, err := jpeg.Decode(bytes.NewReader(storedJPEG)); err != nil {
		t.Fatalf("stored jpeg failed to decode as valid image: %v", err)
	}
	if bytes.Contains(storedJPEG, []byte{0xFF, 0xE1}) {
		t.Error("stored jpeg still contains EXIF APP1 marker 0xFFE1")
	}
	if bytes.Contains(storedJPEG, []byte("Exif")) || bytes.Contains(storedJPEG, []byte("GPS_SECRET_COORDS")) {
		t.Error("stored jpeg still contains EXIF/GPS secret bytes")
	}

	// Stored PNG decodes cleanly; stored WebP was re-encoded to JPEG cleanly.
	storedPNG, err := disk.Get(client.Context(), photos[1].StoragePath)
	if err != nil {
		t.Fatalf("read stored png: %v", err)
	}
	if _, err := png.Decode(bytes.NewReader(storedPNG)); err != nil {
		t.Fatalf("stored png failed to decode: %v", err)
	}

	storedWebP, err := disk.Get(client.Context(), photos[2].StoragePath)
	if err != nil {
		t.Fatalf("read stored webp: %v", err)
	}
	if _, err := jpeg.Decode(bytes.NewReader(storedWebP)); err != nil {
		t.Fatalf("stored webp failed to decode as jpeg: %v", err)
	}

	// Confirm storage paths are never leaked in Inertia page response.
	profilePage := client.ActingAs(&worker).Get("/worker/profile").AssertOK()
	if strings.Contains(profilePage.Body, photos[0].StoragePath) {
		t.Errorf("profile page leaked private storage_path %q", photos[0].StoragePath)
	}

	// Plain text disguised as .jpg is rejected with validation error.
	client.ActingAs(&worker).
		From("/worker/profile").
		Upload("/worker/gallery", nil, webtest.File{
			Field:   "photo",
			Name:    "disguised.jpg",
			Content: []byte("this is plain text pretending to be a jpeg"),
		}).
		AssertRedirectBackWithErrors("photo")

	// Fill up to 10 photos total (7 more), then verify 11th is rejected.
	for i := range 7 {
		client.ActingAs(&worker).
			Upload("/worker/gallery", nil, webtest.File{
				Field:   "photo",
				Name:    fmt.Sprintf("extra-%d.jpg", i),
				Content: testJPEGBytes(t, uint8(i*20), 100, 150),
			}).
			AssertRedirect("/worker/profile")
	}

	client.AssertDatabaseCount("gallery_photos", 10)

	client.ActingAs(&worker).
		From("/worker/profile").
		Upload("/worker/gallery", nil, webtest.File{
			Field:   "photo",
			Name:    "eleventh.jpg",
			Content: testJPEGBytes(t, 50, 50, 50),
		}).
		AssertRedirectBackWithErrors("photo").
		AssertInvalidMessage("photo", "at most 10")

	client.AssertDatabaseCount("gallery_photos", 10)
}

func TestGalleryCoverReorderingDeletionFallbackAndOwnershipProtection(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	workerA := client.Create(factories.User.State(factories.SexWorker))
	profileA := client.Create(factories.SexWorkerProfile.For(workerA))

	workerB := client.Create(factories.User.State(factories.SexWorker))
	client.Create(factories.SexWorkerProfile.For(workerB))

	// Upload 3 photos for workerA.
	for i := range 3 {
		client.ActingAs(&workerA).
			Upload("/worker/gallery", nil, webtest.File{
				Field:   "photo",
				Name:    fmt.Sprintf("photo-%d.jpg", i),
				Content: testJPEGBytes(t, uint8(30+i*40), 80, 120),
			}).
			AssertRedirect("/worker/profile")
	}

	photos, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", profileA.ID).
		OrderBy("sort_order").
		OrderBy("id").
		Get(client.Context())
	if err != nil {
		t.Fatalf("load photos: %v", err)
	}
	p1, p2, p3 := photos[0], photos[1], photos[2]

	// Cross-worker ownership protection: workerB cannot set cover or delete workerA's photo.
	client.ActingAs(&workerB).Put(fmt.Sprintf("/worker/gallery/%d/cover", p2.ID), nil).AssertForbidden()
	client.ActingAs(&workerB).Delete(fmt.Sprintf("/worker/gallery/%d", p1.ID)).AssertForbidden()
	client.ActingAs(&workerB).PutJSON("/worker/gallery/order", map[string]any{
		"photo_ids": []int64{p1.ID, p2.ID, p3.ID},
	}).AssertUnprocessable().AssertInvalid("photo_ids")

	// Set p2 as Scan cover photo.
	client.ActingAs(&workerA).
		Put(fmt.Sprintf("/worker/gallery/%d/cover", p2.ID), nil).
		AssertRedirect("/worker/profile")

	client.AssertDatabaseHas("gallery_photos", db.Values{"id": p1.ID, "is_cover": false})
	client.AssertDatabaseHas("gallery_photos", db.Values{"id": p2.ID, "is_cover": true})
	client.AssertDatabaseHas("gallery_photos", db.Values{"id": p3.ID, "is_cover": false})

	// Reorder photos to [p3, p1, p2].
	client.ActingAs(&workerA).
		PutJSON("/worker/gallery/order", map[string]any{
			"photo_ids": []int64{p3.ID, p1.ID, p2.ID},
		}).
		AssertRedirect("/worker/profile")

	client.AssertDatabaseHas("gallery_photos", db.Values{"id": p3.ID, "sort_order": 0})
	client.AssertDatabaseHas("gallery_photos", db.Values{"id": p1.ID, "sort_order": 1})
	client.AssertDatabaseHas("gallery_photos", db.Values{"id": p2.ID, "sort_order": 2})

	// Delete current cover photo (p2): removes DB row, deletes private disk file, promotes lowest sort_order (p3) to cover.
	client.ActingAs(&workerA).
		Delete(fmt.Sprintf("/worker/gallery/%d", p2.ID)).
		AssertRedirect("/worker/profile")

	client.AssertModelMissing(&p2)
	client.Disk("local").AssertMissing(p2.StoragePath)
	client.AssertDatabaseHas("gallery_photos", db.Values{"id": p3.ID, "is_cover": true})
	client.AssertDatabaseHas("gallery_photos", db.Values{"id": p1.ID, "is_cover": false})
}

func TestPrivateGalleryServingRouteAndDashboardChecklist(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	worker := client.Create(factories.User.State(factories.SexWorker))
	profile := client.Create(factories.SexWorkerProfile.For(worker))
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer))

	// Dashboard checklist starts with Display Name set, no cover photo, 0 Services.
	client.ActingAs(&worker).Get("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertProp("checklist.has_display_name", true).
		AssertProp("checklist.has_cover_photo", false).
		AssertProp("checklist.enabled_services_count", 0)

	// Upload a photo and enable a Service.
	client.ActingAs(&worker).
		Upload("/worker/gallery", nil, webtest.File{
			Field:   "photo",
			Name:    "cover.jpg",
			Content: testJPEGBytes(t, 120, 40, 180),
		}).
		AssertRedirect("/worker/profile")

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&worker).
		Put("/worker/services", url.Values{
			"services[0][service_id]": {fmt.Sprintf("%d", shortTime.ID)},
			"services[0][enabled]":    {"1"},
			"services[0][rate_kes]":   {"4000"},
		}).
		AssertRedirect("/worker/profile")

	// Dashboard checklist now reflects live completion status.
	client.ActingAs(&worker).Get("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertProp("checklist.has_display_name", true).
		AssertProp("checklist.has_cover_photo", true).
		AssertProp("checklist.enabled_services_count", 1).
		AssertProp("checklist.gallery_photos_count", 1)

	photo, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", profile.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("load gallery photo: %v", err)
	}

	photoURL := photo.URL()

	// Unauthenticated guest is redirected to /login.
	client.NewBrowser().Get(photoURL).AssertRedirect("/login")

	// While Sex Worker is still unverified, owner receives 200 but non-owner receives 404.
	workerRes := client.NewBrowser().ActingAs(&worker).Get(photoURL).
		AssertOK().
		AssertHeader("Content-Type", "image/jpeg").
		AssertHeaderContains("Cache-Control", "private")

	if _, err := jpeg.Decode(bytes.NewReader([]byte(workerRes.Body))); err != nil {
		t.Fatalf("response body for Sex Worker is not a valid JPEG: %v", err)
	}

	client.NewBrowser().ActingAs(&enjoyer).Get(photoURL).AssertNotFound()

	// Once Sex Worker is verified, an 18+ Sex Enjoyer receives 200 with private cache headers and valid image bytes.
	now := date.Now(client.Context()).UTC()
	birthYear := now.Year() - 25
	if err := model.Update(client.Context(), &profile, db.Values{
		"verification_status": models.VerificationVerified,
		"verified_at":         &now,
		"verified_birth_year": &birthYear,
	}); err != nil {
		t.Fatalf("verify worker profile: %v", err)
	}

	enjoyerRes := client.NewBrowser().ActingAs(&enjoyer).Get(photoURL).
		AssertOK().
		AssertHeader("Content-Type", "image/jpeg").
		AssertHeaderContains("Cache-Control", "private").
		AssertHeader("X-Content-Type-Options", "nosniff")

	if _, err := jpeg.Decode(bytes.NewReader([]byte(enjoyerRes.Body))); err != nil {
		t.Fatalf("response body for Sex Enjoyer is not a valid JPEG: %v", err)
	}

	// Missing photo ID returns 404.
	client.NewBrowser().ActingAs(&enjoyer).Get("/gallery-photos/999999").AssertNotFound()
}

func TestPrivateGalleryAuthorizationChecksViewerAgeAndOwnerStatus(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	now := date.Now(client.Context()).UTC()

	uploadPhotoFor := func(worker *models.User, profile *models.SexWorkerProfile) models.GalleryPhoto {
		t.Helper()
		client.ActingAs(worker).
			Upload("/worker/gallery", nil, webtest.File{
				Field:   "photo",
				Name:    "gallery.jpg",
				Content: testJPEGBytes(t, 90, 120, 200),
			}).
			AssertRedirect("/worker/profile")

		photo, err := model.Query[models.GalleryPhoto]().
			WhereEq("sex_worker_profile_id", profile.ID).
			OrderByDesc("id").
			First(client.Context())
		if err != nil {
			t.Fatalf("load uploaded photo: %v", err)
		}
		return photo
	}

	// 1. Verified Sex Worker photo vs adult, underage, and missing-DOB viewers.
	verifiedWorker := client.Create(factories.User.State(factories.SexWorker))
	verifiedProfile := client.Create(factories.SexWorkerProfile.For(verifiedWorker).State(factories.VerifiedProfile))
	verifiedPhoto := uploadPhotoFor(&verifiedWorker, &verifiedProfile)

	adultEnjoyer := client.Create(factories.User.State(factories.SexEnjoyer))
	underageDOB := time.Date(now.Year()-17, now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	underageEnjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DateOfBirth = &underageDOB
	})
	missingDOBEnjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DateOfBirth = nil
	})

	client.NewBrowser().ActingAs(&adultEnjoyer).Get(verifiedPhoto.URL()).AssertOK()
	client.NewBrowser().ActingAs(&underageEnjoyer).Get(verifiedPhoto.URL()).AssertForbidden()
	client.NewBrowser().ActingAs(&missingDOBEnjoyer).Get(verifiedPhoto.URL()).AssertForbidden()

	// 2. Unverified Sex Worker photo returns 404 to non-owner, 200 to owner.
	unverifiedWorker := client.Create(factories.User.State(factories.SexWorker))
	unverifiedProfile := client.Create(factories.SexWorkerProfile.For(unverifiedWorker))
	unverifiedPhoto := uploadPhotoFor(&unverifiedWorker, &unverifiedProfile)

	client.NewBrowser().ActingAs(&adultEnjoyer).Get(unverifiedPhoto.URL()).AssertNotFound()
	client.NewBrowser().ActingAs(&unverifiedWorker).Get(unverifiedPhoto.URL()).AssertOK()

	// 3. Underage-locked Sex Worker photo returns 404 to non-owner, 200 to owner.
	lockedWorker := client.Create(factories.User.State(factories.SexWorker))
	lockedProfile := client.Create(factories.SexWorkerProfile.For(lockedWorker), func(p *models.SexWorkerProfile) {
		p.VerificationStatus = models.VerificationRejected
		p.VerificationLockedUnderage = true
	})
	lockedPhoto := uploadPhotoFor(&lockedWorker, &lockedProfile)

	client.NewBrowser().ActingAs(&adultEnjoyer).Get(lockedPhoto.URL()).AssertNotFound()
	client.NewBrowser().ActingAs(&lockedWorker).Get(lockedPhoto.URL()).AssertOK()

	// 4. Suspended Sex Worker photo returns 404 to non-owner.
	suspendedWorker := client.Create(factories.User.State(factories.SexWorker))
	suspendedProfile := client.Create(factories.SexWorkerProfile.For(suspendedWorker).State(factories.VerifiedProfile))
	suspendedPhoto := uploadPhotoFor(&suspendedWorker, &suspendedProfile)

	if err := model.Update(client.Context(), &suspendedWorker, db.Values{
		"suspended_at": &now,
	}); err != nil {
		t.Fatalf("suspend worker: %v", err)
	}

	client.NewBrowser().ActingAs(&adultEnjoyer).Get(suspendedPhoto.URL()).AssertNotFound()
}
