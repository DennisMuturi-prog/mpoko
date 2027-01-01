package feature_test

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/broadcast"
	"go.laravel.com/broadcasttest"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/events"
	"app/models"
	"app/tests"
)

func TestAdminConsoleAuthorizationBoundaries(t *testing.T) {
	client := tests.New(t)

	admin := client.Create(factories.User.State(factories.SexEnjoyer, factories.Admin), func(u *models.User) {
		u.DisplayName = "ModAdmin"
	})
	worker, workerProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Amani",
		verified:    false,
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Juma"
	})
	service, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatal(err)
	}
	report := client.Create(factories.Report.For(enjoyer, "reporter").For(worker, "reported"))

	endpoints := []struct {
		name   string
		method string
		path   string
		data   url.Values
	}{
		{"index", "GET", "/admin", nil},
		{"service_store", "POST", "/admin/services", url.Values{"name": {"VIP Date"}}},
		{"service_update", "PATCH", fmt.Sprintf("/admin/services/%d", service.ID), url.Values{"name": {"Short Time"}, "active": {"true"}}},
		{"report_update", "PATCH", fmt.Sprintf("/admin/reports/%d", report.ID), url.Values{"status": {"resolved"}, "resolution_note": {"Handled"}}},
		{"user_suspend", "POST", fmt.Sprintf("/admin/users/%d/suspension", enjoyer.ID), nil},
		{"user_unsuspend", "DELETE", fmt.Sprintf("/admin/users/%d/suspension", enjoyer.ID), nil},
		{"verification_review", "POST", fmt.Sprintf("/admin/verifications/%d/review", workerProfile.ID), url.Values{"decision": {"verified"}, "note": {"Checked"}}},
	}

	send := func(actor *models.User, method, path string, data url.Values) {
		t.Helper()
		c := client
		if actor != nil {
			c = client.ActingAs(actor)
		}

		var statusAssert func()
		switch method {
		case "GET":
			res := c.Get(path)
			statusAssert = func() {
				if actor == nil {
					res.AssertRedirect("/login")
				} else {
					res.AssertForbidden()
				}
			}
		case "POST":
			res := c.Post(path, data)
			statusAssert = func() {
				if actor == nil {
					res.AssertRedirect("/login")
				} else {
					res.AssertForbidden()
				}
			}
		case "PATCH":
			res := c.Patch(path, data)
			statusAssert = func() {
				if actor == nil {
					res.AssertRedirect("/login")
				} else {
					res.AssertForbidden()
				}
			}
		case "DELETE":
			res := c.Delete(path)
			statusAssert = func() {
				if actor == nil {
					res.AssertRedirect("/login")
				} else {
					res.AssertForbidden()
				}
			}
		default:
			t.Fatalf("unsupported method %q", method)
		}

		statusAssert()
	}

	for _, ep := range endpoints {
		t.Run("guest_"+ep.name, func(t *testing.T) {
			send(nil, ep.method, ep.path, ep.data)
		})
		t.Run("sex_worker_"+ep.name, func(t *testing.T) {
			send(&worker, ep.method, ep.path, ep.data)
		})
		t.Run("sex_enjoyer_"+ep.name, func(t *testing.T) {
			send(&enjoyer, ep.method, ep.path, ep.data)
		})
	}

	// Admin accesses the console cleanly.
	client.ActingAs(&admin).
		Get("/admin").
		AssertOK().
		AssertInertia("Admin/Console").
		AssertProp("auth.user.is_admin", true)
}

func TestAdminServiceCatalogManagementAndDeactivationEffects(t *testing.T) {
	client := tests.New(t)

	admin := client.Create(factories.User.State(factories.SexEnjoyer, factories.Admin), func(u *models.User) {
		u.DisplayName = "CatalogAdmin"
	})

	// 1. Admin creates a new Service with next sort_order.
	client.ActingAs(&admin).
		From("/admin").
		Post("/admin/services", url.Values{"name": {"Dinner Date"}}).
		AssertRedirect("/admin")

	created, err := factories.FindServiceBySlug(client.Context(), "dinner-date")
	if err != nil {
		t.Fatalf("expected created service dinner-date: %v", err)
	}
	if !created.Active || created.SortOrder != 7 {
		t.Fatalf("unexpected created service: active=%v sort_order=%d", created.Active, created.SortOrder)
	}

	// Duplicate name (case-insensitive) and slug collisions are rejected.
	client.ActingAs(&admin).
		From("/admin").
		Post("/admin/services", url.Values{"name": {"dinner date"}}).
		AssertRedirectBackWithErrors("name")

	client.ActingAs(&admin).
		From("/admin").
		Post("/admin/services", url.Values{"name": {"Dinner  Date!"}}).
		AssertRedirectBackWithErrors("name")

	// 2. Admin renames the Service.
	client.ActingAs(&admin).
		From("/admin").
		PatchJSON(fmt.Sprintf("/admin/services/%d", created.ID), map[string]any{
			"name":   "Evening Dinner Date",
			"active": true,
		}).
		AssertRedirect("/admin")

	client.Refresh(&created)
	if created.Name != "Evening Dinner Date" || created.Slug != "evening-dinner-date" || !created.Active {
		t.Fatalf("unexpected renamed service: %+v", created)
	}

	// 3. Create a historical Link-Up referencing the seeded "Short Time" Service, then deactivate it.
	worker, enjoyer, conv, linkUp := createConfirmedLinkUpFixture(t, client, "Zuri", "Kofi")
	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("load link-up service: %v", err)
	}

	client.ActingAs(&admin).
		From("/admin").
		PatchJSON(fmt.Sprintf("/admin/services/%d", shortTime.ID), map[string]any{
			"name":   shortTime.Name,
			"active": false,
		}).
		AssertRedirect("/admin")

	client.Refresh(&shortTime)
	if shortTime.Active {
		t.Fatal("expected service to be deactivated")
	}

	// Deactivated Service does NOT appear in Scan filter options.
	scanPage := client.ActingAs(&enjoyer).
		Get("/scan").
		AssertOK().
		AssertInertia("Enjoyer/Scan")
	if strings.Contains(scanPage.Body, fmt.Sprintf(`"slug":"%s"`, shortTime.Slug)) {
		t.Fatalf("deactivated service %q leaked into Scan filter options", shortTime.Slug)
	}

	// Deactivated Service does NOT appear in Sex Worker profile edit options.
	profilePage := client.ActingAs(&worker).
		Get("/worker/profile").
		AssertOK().
		AssertInertia("Worker/Profile")
	if strings.Contains(profilePage.Body, fmt.Sprintf(`"slug":"%s"`, shortTime.Slug)) {
		t.Fatalf("deactivated service %q leaked into Worker/Profile options", shortTime.Slug)
	}

	// SyncWorkerServices rejects enabling the deactivated Service.
	client.ActingAs(&worker).
		PutJSON("/worker/services", map[string]any{
			"services": []map[string]any{
				{
					"service_id": shortTime.ID,
					"enabled":    true,
					"rate_kes":   5000,
					"note":       "Trying inactive service",
				},
			},
		}).
		AssertUnprocessable().
		AssertInvalid("services.0.service_id")

	// Historical Link-Up referencing the deactivated Service still renders its full Service Bundle cleanly!
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("services", []any{}).
		AssertProp("linkUps.0.id", linkUp.ID).
		AssertProp("linkUps.0.service_bundle.id", float64(linkUp.ServiceBundleID)).
		AssertProp("linkUps.0.service_bundle.listed_total_kes", float64(4000)).
		AssertPropCount("linkUps.0.service_bundle.items", 1).
		AssertProp("linkUps.0.service_bundle.items.0.service_id", float64(shortTime.ID)).
		AssertProp("linkUps.0.service_bundle.items.0.service_name", shortTime.Name).
		AssertProp("linkUps.0.service_bundle.items.0.listed_rate_kes", float64(4000))
}

func TestAdminReportModerationAndPrivacyBoundaries(t *testing.T) {
	client := tests.New(t)
	reviewTime := time.Date(2026, time.July, 10, 14, 30, 0, 0, time.UTC)
	client.TravelTo(reviewTime)

	admin := client.Create(factories.User.State(factories.SexEnjoyer, factories.Admin), func(u *models.User) {
		u.DisplayName = "SafetyLead"
	})
	dob := time.Date(1997, time.April, 12, 0, 0, 0, 0, time.UTC)
	worker, enjoyer, conv, linkUp := createConfirmedLinkUpFixture(t, client, "Nia", "Baraka")
	if err := model.Update(client.Context(), &worker, db.Values{
		"name":          "Private Worker Legal Name",
		"email":         "secret.worker@example.com",
		"date_of_birth": &dob,
	}); err != nil {
		t.Fatalf("update worker private fields: %v", err)
	}

	reportOne := client.Create(factories.Report.For(enjoyer, "reporter").For(worker, "reported"), func(r *models.Report) {
		r.Reason = models.ReportReasonSafetyConcern
		r.Details = "Aggressive messages during negotiation."
		r.ConversationID = &conv.ID
		r.LinkUpID = &linkUp.ID
	})
	reportTwo := client.Create(factories.Report.For(worker, "reporter").For(enjoyer, "reported"), func(r *models.Report) {
		r.Reason = models.ReportReasonOther
		r.Details = "Duplicate accidental filing."
	})

	// Admin views open Reports with Display Names and context, without exposing private fields.
	consolePage := client.ActingAs(&admin).
		Get("/admin").
		AssertOK().
		AssertInertia("Admin/Console").
		AssertProp("openReports.0.id", reportTwo.ID).
		AssertProp("openReports.1.id", reportOne.ID).
		AssertProp("openReports.1.reporter_display_name", "Baraka").
		AssertProp("openReports.1.reported_display_name", "Nia").
		AssertProp("openReports.1.reason", string(models.ReportReasonSafetyConcern)).
		AssertProp("openReports.1.details", "Aggressive messages during negotiation.").
		AssertProp("openReports.1.conversation_id", conv.ID).
		AssertProp("openReports.1.link_up_id", linkUp.ID)

	for _, secret := range []string{"secret.worker@example.com", "Private Worker Legal Name", "1997-04-12"} {
		if strings.Contains(consolePage.Body, secret) {
			t.Errorf("admin console leaked private value %q", secret)
		}
	}

	// Invalid status is rejected.
	client.ActingAs(&admin).
		PatchJSON(fmt.Sprintf("/admin/reports/%d", reportOne.ID), map[string]any{
			"status":          "open",
			"resolution_note": "Invalid transition",
		}).
		AssertUnprocessable().
		AssertInvalid("status")

	// Resolve reportOne.
	client.ActingAs(&admin).
		From("/admin").
		PatchJSON(fmt.Sprintf("/admin/reports/%d", reportOne.ID), map[string]any{
			"status":          string(models.ReportStatusResolved),
			"resolution_note": "Warned account and confirmed Link-Up safety.",
		}).
		AssertRedirect("/admin")

	client.Refresh(&reportOne)
	if reportOne.Status != models.ReportStatusResolved {
		t.Fatalf("reportOne status = %q, want resolved", reportOne.Status)
	}
	if reportOne.ReviewedByID == nil || *reportOne.ReviewedByID != admin.ID {
		t.Fatalf("reportOne reviewed_by_id = %v, want %d", reportOne.ReviewedByID, admin.ID)
	}
	if reportOne.ReviewedAt == nil || !reportOne.ReviewedAt.UTC().Equal(reviewTime) {
		t.Fatalf("reportOne reviewed_at = %v, want %v", reportOne.ReviewedAt, reviewTime)
	}
	if reportOne.ResolutionNote != "Warned account and confirmed Link-Up safety." {
		t.Fatalf("unexpected resolution_note: %q", reportOne.ResolutionNote)
	}

	// Dismiss reportTwo.
	client.ActingAs(&admin).
		From("/admin").
		PatchJSON(fmt.Sprintf("/admin/reports/%d", reportTwo.ID), map[string]any{
			"status":          string(models.ReportStatusDismissed),
			"resolution_note": "Confirmed accidental duplicate.",
		}).
		AssertRedirect("/admin")

	client.Refresh(&reportTwo)
	if reportTwo.Status != models.ReportStatusDismissed || reportTwo.ReviewedByID == nil || *reportTwo.ReviewedByID != admin.ID {
		t.Fatalf("unexpected dismissed reportTwo: %+v", reportTwo)
	}

	// Console now shows empty openReports and both in recentHandledReports.
	client.ActingAs(&admin).
		Get("/admin").
		AssertOK().
		AssertProp("openReports", []any{}).
		AssertProp("recentHandledReports.0.reviewed_by_display_name", "SafetyLead")
}

func TestAdminSuspensionCascadeLocksOutActiveSessionAndUnsuspensionRestoresLogin(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)
	now := time.Date(2026, time.July, 12, 16, 0, 0, 0, time.UTC)
	client.TravelTo(now)

	admin := client.Create(factories.User.State(factories.SexEnjoyer, factories.Admin), func(u *models.User) {
		u.DisplayName = "TrustAdmin"
	})

	// Admin cannot suspend themselves.
	client.ActingAs(&admin).
		PostJSON(fmt.Sprintf("/admin/users/%d/suspension", admin.ID), nil).
		AssertUnprocessable().
		AssertInvalid("user")

	// Scenario A: Suspend a Sex Worker mid-En Route Link-Up with live location + fallback pin + pending Poke + active session.
	worker, enjoyer, conv, linkUp := createConfirmedLinkUpFixture(t, client, "Zahara", "Jabari")
	otherEnjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Darius"
	})

	// Log the Sex Worker in on a separate browser session to verify immediate lockout.
	workerBrowser := client.NewBrowser()
	workerBrowser.Post("/login", url.Values{
		"email":    {worker.Email},
		"password": {"password"},
	}).AssertRedirect("/worker").AssertOK().AssertAuthenticatedAs(&worker)

	// Share live location + fallback pin, then transition Link-Up to En Route.
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
			"lat": -1.281111,
			"lng": 36.821111,
		}).
		AssertOK()

	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp.ID), map[string]any{
			"lat": -1.284444,
			"lng": 36.824444,
		}).
		AssertOK()

	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/en-route", linkUp.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	// Create a pending Poke targeting the Sex Worker.
	pendingPoke := client.Create(factories.Poke.For(otherEnjoyer, "enjoyer").For(worker, "worker"), func(p *models.Poke) {
		p.Status = models.PokePending
		p.ExpiresAt = now.Add(20 * time.Minute)
		p.Note = "Pending before suspension"
	})

	// Seed a DB session row for the target user to verify DB session cleanup.
	if err := db.Table("sessions").Insert(client.Context(), db.Values{
		"id":            "session-worker-db-1",
		"user_id":       worker.ID,
		"ip_address":    "127.0.0.1",
		"user_agent":    "test-agent",
		"payload":       "serialized",
		"last_activity": now,
	}); err != nil {
		t.Fatalf("insert test session row: %v", err)
	}

	// Admin suspends the Sex Worker.
	client.ActingAs(&admin).
		Post(fmt.Sprintf("/admin/users/%d/suspension", worker.ID), nil).
		AssertRedirect("/admin")

	// 1. User is suspended and DB session rows are cleared.
	client.Refresh(&worker)
	if worker.SuspendedAt == nil {
		t.Fatal("expected worker.suspended_at to be set")
	}
	client.AssertDatabaseMissing("sessions", db.Values{"user_id": worker.ID})

	// 2. Sex Worker profile is forced Offline with presence cleared.
	profile, err := model.Query[models.SexWorkerProfile]().WhereEq("user_id", worker.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load worker profile: %v", err)
	}
	if profile.Availability != models.AvailabilityOffline {
		t.Fatalf("worker availability = %q, want offline", profile.Availability)
	}
	if profile.PresenceLat != nil || profile.PresenceLng != nil || profile.LastSeenAt != nil {
		t.Fatalf("expected worker presence cleared, got lat=%v lng=%v seen=%v", profile.PresenceLat, profile.PresenceLng, profile.LastSeenAt)
	}

	// 3. Active Link-Up is cancelled and all 7 ephemeral location fields are purged.
	client.Refresh(&linkUp)
	if linkUp.Status != models.LinkUpCancelled {
		t.Fatalf("linkUp status = %q, want cancelled", linkUp.Status)
	}
	if linkUp.CancelledByID == nil || *linkUp.CancelledByID != admin.ID || linkUp.CancelledAt == nil {
		t.Fatalf("expected cancelled_by_id=%d and cancelled_at set, got by=%v at=%v", admin.ID, linkUp.CancelledByID, linkUp.CancelledAt)
	}
	if linkUp.LocationSharingActive ||
		linkUp.LocationSharingStartedAt != nil ||
		linkUp.LiveLat != nil ||
		linkUp.LiveLng != nil ||
		linkUp.LiveUpdatedAt != nil ||
		linkUp.FallbackPinLat != nil ||
		linkUp.FallbackPinLng != nil {
		t.Fatalf("expected all 7 ephemeral location fields cleared on suspension, got %+v", linkUp)
	}

	// 4. Pending Poke is expired.
	client.Refresh(&pendingPoke)
	if pendingPoke.Status != models.PokeExpired || pendingPoke.RespondedAt == nil {
		t.Fatalf("expected pending poke expired with responded_at, got status=%q at=%v", pendingPoke.Status, pendingPoke.RespondedAt)
	}

	// 5. Real-time broadcasts dispatched.
	broadcasts.AssertBroadcasted(func(e events.LinkUpLocationStopped, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.LinkUpID == linkUp.ID &&
			e.ConversationID == conv.ID &&
			e.Reason == "suspended" &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("link-ups.%d.location", linkUp.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", conv.ID)))
	})
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == linkUp.ID &&
			e.Status == models.LinkUpCancelled &&
			!e.LocationSharingActive &&
			e.WorkerAvailability == models.AvailabilityOffline
	})
	broadcasts.AssertBroadcasted(func(e events.PokeUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == pendingPoke.ID &&
			e.Status == models.PokeExpired
	})

	// 6. Active browser session is immediately rejected and logged out, and subsequent logins fail.
	workerBrowser.Get("/worker").
		AssertRedirect("/login").
		AssertOK().
		AssertProp("flash.error", "This account has been suspended.").
		AssertGuest()

	workerBrowser.From("/login").Post("/login", url.Values{
		"email":    {worker.Email},
		"password": {"password"},
	}).AssertRedirectBackWithErrors("email").
		AssertInvalidMessage("email", "suspended").
		AssertGuest()

	// 7. Admin console lists suspended users (even with no reports) in suspendedUsers without leaking PII,
	// and unsuspending removes them from suspendedUsers and lets them log in again.
	client.ActingAs(&admin).
		Get("/admin").
		AssertOK().
		AssertInertia("Admin/Console").
		AssertPropCount("suspendedUsers", 1).
		AssertProp("suspendedUsers.0.id", worker.ID).
		AssertProp("suspendedUsers.0.display_name", worker.DisplayName)

	client.ActingAs(&admin).
		Delete(fmt.Sprintf("/admin/users/%d/suspension", worker.ID)).
		AssertRedirect("/admin")

	client.ActingAs(&admin).
		Get("/admin").
		AssertOK().
		AssertPropCount("suspendedUsers", 0)

	client.Refresh(&worker)
	if worker.SuspendedAt != nil {
		t.Fatal("expected worker.suspended_at to be cleared on unsuspend")
	}

	workerBrowser.Post("/login", url.Values{
		"email":    {worker.Email},
		"password": {"password"},
	}).AssertRedirect("/worker").AssertOK().AssertAuthenticatedAs(&worker)

	// Scenario B: Suspending a Sex Enjoyer mid-En Route Link-Up releases the counterpart Busy Sex Worker to Offline.
	workerB, enjoyerB, convB, linkUpB := createConfirmedLinkUpFixture(t, client, "Imani", "Malik")
	client.ActingAs(&enjoyerB).
		PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUpB.ID), map[string]any{
			"lat": -1.290001,
			"lng": 36.810001,
		}).
		AssertOK()
	client.ActingAs(&workerB).
		Post(fmt.Sprintf("/link-ups/%d/en-route", linkUpB.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", convB.ID))

	client.ActingAs(&admin).
		Post(fmt.Sprintf("/admin/users/%d/suspension", enjoyerB.ID), nil).
		AssertRedirect("/admin")

	client.Refresh(&linkUpB)
	if linkUpB.Status != models.LinkUpCancelled {
		t.Fatalf("linkUpB status = %q, want cancelled", linkUpB.Status)
	}
	assertEphemeralLocationPurged(t, client, &workerB, convB.ID, &linkUpB, "-1.290001", "36.810001")

	profileB, err := model.Query[models.SexWorkerProfile]().WhereEq("user_id", workerB.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load counterpart workerB profile: %v", err)
	}
	if profileB.Availability != models.AvailabilityOffline || profileB.PresenceLat != nil || profileB.PresenceLng != nil {
		t.Fatalf("expected counterpart workerB released to offline with cleared coords, got %+v", profileB)
	}
}

func TestAdminManualVerificationOverridesAndAuditTrail(t *testing.T) {
	client := tests.New(t)
	reviewTime := time.Date(2026, time.July, 15, 11, 15, 0, 0, time.UTC)
	client.TravelTo(reviewTime)

	admin := client.Create(factories.User.State(factories.SexEnjoyer, factories.Admin), func(u *models.User) {
		u.DisplayName = "VerifyAdmin"
	})

	createProfileWithStatus := func(displayName string, status models.VerificationStatus, ref string, underageLocked bool) (models.User, models.SexWorkerProfile) {
		t.Helper()
		user := client.Create(factories.User.State(factories.SexWorker), func(u *models.User) {
			u.DisplayName = displayName
		})
		providerRef := ref
		profile := client.Create(factories.SexWorkerProfile.For(user), func(p *models.SexWorkerProfile) {
			p.VerificationStatus = status
			p.VerificationProviderRef = &providerRef
			p.VerificationLockedUnderage = underageLocked
			if status == models.VerificationVerified {
				ts := date.Now(client.Context()).UTC()
				p.VerifiedAt = &ts
			}
		})
		return user, profile
	}

	_, needsReviewApprove := createProfileWithStatus("Asha", models.VerificationNeedsReview, "didit-ref-approve-1", false)
	_, needsReviewReject := createProfileWithStatus("Lulu", models.VerificationNeedsReview, "didit-ref-reject-2", false)
	_, unverifiedProfile := createProfileWithStatus("Sana", models.VerificationUnverified, "didit-ref-unverified", false)
	_, alreadyVerified := createProfileWithStatus("Maya", models.VerificationVerified, "didit-ref-verified", false)
	_, underageLocked := createProfileWithStatus("Locked", models.VerificationNeedsReview, "didit-ref-underage", true)

	// Admin console lists only Needs Review profiles that are not underage-locked.
	console := client.ActingAs(&admin).
		Get("/admin").
		AssertOK().
		AssertInertia("Admin/Console")
	if !strings.Contains(console.Body, "didit-ref-approve-1") || !strings.Contains(console.Body, "didit-ref-reject-2") {
		t.Fatalf("expected needs_review provider references in admin console props")
	}
	if strings.Contains(console.Body, "didit-ref-underage") || strings.Contains(console.Body, "didit-ref-unverified") {
		t.Fatalf("non-eligible profiles should not appear in pendingVerifications")
	}

	// Missing audit note is rejected.
	client.ActingAs(&admin).
		PostJSON(fmt.Sprintf("/admin/verifications/%d/review", needsReviewApprove.ID), map[string]any{
			"decision": string(models.VerificationVerified),
			"note":     "   ",
		}).
		AssertUnprocessable().
		AssertInvalid("note")

	// 1. Admin approves Needs Review profile with an audit note.
	client.ActingAs(&admin).
		From("/admin").
		PostJSON(fmt.Sprintf("/admin/verifications/%d/review", needsReviewApprove.ID), map[string]any{
			"decision": string(models.VerificationVerified),
			"note":     "Confirmed adult ID match via Didit manual check.",
		}).
		AssertRedirect("/admin")

	client.Refresh(&needsReviewApprove)
	if needsReviewApprove.VerificationStatus != models.VerificationVerified {
		t.Fatalf("verification_status = %q, want verified", needsReviewApprove.VerificationStatus)
	}
	if needsReviewApprove.VerifiedAt == nil || !needsReviewApprove.VerifiedAt.UTC().Equal(reviewTime) {
		t.Fatalf("verified_at = %v, want %v", needsReviewApprove.VerifiedAt, reviewTime)
	}

	client.AssertDatabaseHas("verification_reviews", db.Values{
		"sex_worker_profile_id": needsReviewApprove.ID,
		"reviewer_id":           admin.ID,
		"decision":              string(models.VerificationVerified),
		"note":                  "Confirmed adult ID match via Didit manual check.",
	})

	// 2. Admin rejects second Needs Review profile with an audit note.
	client.ActingAs(&admin).
		From("/admin").
		PostJSON(fmt.Sprintf("/admin/verifications/%d/review", needsReviewReject.ID), map[string]any{
			"decision": string(models.VerificationRejected),
			"note":     "Blurry selfie did not match document.",
		}).
		AssertRedirect("/admin")

	client.Refresh(&needsReviewReject)
	if needsReviewReject.VerificationStatus != models.VerificationRejected || needsReviewReject.VerifiedAt != nil {
		t.Fatalf("unexpected rejected profile state: status=%q verified_at=%v", needsReviewReject.VerificationStatus, needsReviewReject.VerifiedAt)
	}

	client.AssertDatabaseHas("verification_reviews", db.Values{
		"sex_worker_profile_id": needsReviewReject.ID,
		"reviewer_id":           admin.ID,
		"decision":              string(models.VerificationRejected),
		"note":                  "Blurry selfie did not match document.",
	})

	// 3. Non-Needs Review and underage-locked profiles cannot be overridden.
	for _, tc := range []struct {
		name    string
		profile models.SexWorkerProfile
	}{
		{"unverified", unverifiedProfile},
		{"already_verified", alreadyVerified},
		{"underage_locked", underageLocked},
		{"already_reviewed_now_verified", needsReviewApprove},
	} {
		t.Run("rejects_"+tc.name, func(t *testing.T) {
			client.ActingAs(&admin).
				PostJSON(fmt.Sprintf("/admin/verifications/%d/review", tc.profile.ID), map[string]any{
					"decision": string(models.VerificationVerified),
					"note":     "Should be rejected.",
				}).
				AssertUnprocessable().
				AssertInvalid("decision")
		})
	}

	client.AssertDatabaseCount("verification_reviews", 2)

	// 4. Audit trail renders cleanly on Admin/Console.
	client.ActingAs(&admin).
		Get("/admin").
		AssertOK().
		AssertProp("pendingVerifications", []any{}).
		AssertProp("recentVerificationReviews.0.worker_display_name", "Lulu").
		AssertProp("recentVerificationReviews.0.reviewer_display_name", "VerifyAdmin").
		AssertProp("recentVerificationReviews.0.decision", string(models.VerificationRejected)).
		AssertProp("recentVerificationReviews.1.worker_display_name", "Asha").
		AssertProp("recentVerificationReviews.1.decision", string(models.VerificationVerified))
}
