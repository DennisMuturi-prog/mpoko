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
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/events"
	"app/models"
	"app/tests"
)

func TestBlockValidationSelfBlockAndIdempotency(t *testing.T) {
	client := tests.New(t)

	worker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Nadia",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Tariq"
	})

	// Guests are rejected.
	client.Post("/blocks", url.Values{"blocked_user_id": {fmt.Sprint(worker.ID)}}).AssertRedirect("/login")
	client.PostJSON("/blocks", map[string]any{"blocked_user_id": worker.ID}).AssertUnauthorized()

	// Self-block is rejected.
	client.ActingAs(&enjoyer).
		PostJSON("/blocks", map[string]any{"blocked_user_id": enjoyer.ID}).
		AssertUnprocessable().
		AssertInvalid("blocked_user_id")

	// Missing target returns 404.
	client.ActingAs(&enjoyer).
		PostJSON("/blocks", map[string]any{"blocked_user_id": 999999}).
		AssertNotFound()

	// Valid Block via web form redirects to role home (/scan for Sex Enjoyer).
	client.ActingAs(&enjoyer).
		Post("/blocks", url.Values{"blocked_user_id": {fmt.Sprint(worker.ID)}}).
		AssertRedirect("/scan")

	client.AssertDatabaseHas("blocks", db.Values{
		"blocker_id": enjoyer.ID,
		"blocked_id": worker.ID,
	})
	client.AssertDatabaseCount("blocks", 1)

	// Re-blocking the same user is idempotent and returns 200 JSON for JSON clients.
	client.ActingAs(&enjoyer).
		PostJSON("/blocks", map[string]any{"blocked_user_id": worker.ID}).
		AssertOK().
		AssertJSONPath("ok", true).
		AssertJSONPath("blocked_user_id", worker.ID)

	client.AssertDatabaseCount("blocks", 1)
}

func TestBlockCascadeCancelsActiveLinkUpPurgesLocationReleasesWorkerBlocksConversationAndExpiresPokes(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)

	worker, enjoyer, conv, linkUp := createConfirmedLinkUpFixture(t, client, "Amani", "Juma")

	// Start live location sharing + fallback pin, then transition Link-Up to En Route.
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
			"lat": -1.281234,
			"lng": 36.821234,
		}).
		AssertOK()

	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp.ID), map[string]any{
			"lat": -1.285678,
			"lng": 36.825678,
		}).
		AssertOK()

	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/en-route", linkUp.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	// Create an additional pending Poke between the same pair to verify it expires on Block.
	now := date.Now(client.Context()).UTC()
	pendingPoke := client.Create(factories.Poke.For(enjoyer, "enjoyer").For(worker, "worker"), func(p *models.Poke) {
		p.Status = models.PokePending
		p.ExpiresAt = now.Add(25 * time.Minute)
		p.Note = "Extra pending poke"
	})

	// Verify Worker/Pokes includes enjoyer_id on incoming Poke items before Block.
	client.ActingAs(&worker).
		Get("/worker/pokes").
		AssertOK().
		AssertInertia("Worker/Pokes").
		AssertProp("pokes.0.enjoyer_id", enjoyer.ID)

	// Confirm Sex Worker is currently Busy.
	profile, err := model.Query[models.SexWorkerProfile]().WhereEq("user_id", worker.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load sex worker profile: %v", err)
	}
	if profile.Availability != models.AvailabilityBusy {
		t.Fatalf("expected sex worker availability busy before block, got %q", profile.Availability)
	}

	// Trigger instant Block from the Sex Enjoyer.
	client.ActingAs(&enjoyer).
		Post("/blocks", url.Values{"blocked_user_id": {fmt.Sprint(worker.ID)}}).
		AssertRedirect("/scan")

	// 1. Link-Up is cancelled with all 7 ephemeral location fields nulled.
	client.Refresh(&linkUp)
	if linkUp.Status != models.LinkUpCancelled {
		t.Fatalf("link-up status = %q, want cancelled", linkUp.Status)
	}
	if linkUp.CancelledByID == nil || *linkUp.CancelledByID != enjoyer.ID || linkUp.CancelledAt == nil {
		t.Fatalf("expected cancelled_by_id=%d and cancelled_at set, got by=%v at=%v", enjoyer.ID, linkUp.CancelledByID, linkUp.CancelledAt)
	}
	if linkUp.LocationSharingActive ||
		linkUp.LocationSharingStartedAt != nil ||
		linkUp.LiveLat != nil ||
		linkUp.LiveLng != nil ||
		linkUp.LiveUpdatedAt != nil ||
		linkUp.FallbackPinLat != nil ||
		linkUp.FallbackPinLng != nil {
		t.Fatalf("expected all 7 ephemeral location fields cleared on block, got %+v", linkUp)
	}

	// 2. Sex Worker returns from Busy to Offline with presence coords cleared.
	client.Refresh(&profile)
	if profile.Availability != models.AvailabilityOffline {
		t.Fatalf("worker availability = %q, want offline", profile.Availability)
	}
	if profile.PresenceLat != nil || profile.PresenceLng != nil || profile.LastSeenAt != nil {
		t.Fatalf("expected presence fields cleared on block, got lat=%v lng=%v seen=%v", profile.PresenceLat, profile.PresenceLng, profile.LastSeenAt)
	}

	// 3. Conversation is marked blocked with closed metadata and no grace window.
	client.Refresh(&conv)
	if conv.Status != models.ConversationBlocked {
		t.Fatalf("conversation status = %q, want blocked", conv.Status)
	}
	if conv.ClosedByID == nil || *conv.ClosedByID != enjoyer.ID || conv.ClosedAt == nil || conv.GraceClosesAt != nil {
		t.Fatalf("unexpected conversation closure fields: by=%v at=%v grace=%v", conv.ClosedByID, conv.ClosedAt, conv.GraceClosesAt)
	}

	// 4. Pending Poke is expired.
	client.Refresh(&pendingPoke)
	if pendingPoke.Status != models.PokeExpired || pendingPoke.RespondedAt == nil {
		t.Fatalf("expected pending poke expired with responded_at, got status=%q responded_at=%v", pendingPoke.Status, pendingPoke.RespondedAt)
	}

	// 5. Real-time broadcasts dispatched immediately (BroadcastNow).
	broadcasts.AssertBroadcasted(func(e events.LinkUpLocationStopped, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.LinkUpID == linkUp.ID &&
			e.ConversationID == conv.ID &&
			e.Reason == "blocked" &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("link-ups.%d.location", linkUp.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", conv.ID)))
	})

	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == linkUp.ID &&
			e.Status == models.LinkUpCancelled &&
			e.ServiceBundle.ID == linkUp.ServiceBundleID &&
			e.ServiceBundle.ListedTotalKES == 4000 &&
			len(e.ServiceBundle.Items) == 1 &&
			!e.LocationSharingActive &&
			e.WorkerAvailability == models.AvailabilityOffline &&
			e.ConversationGraceClosesAt == nil
	})

	broadcasts.AssertBroadcasted(func(e events.ConversationClosed, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ConversationID == conv.ID &&
			e.Status == models.ConversationBlocked &&
			e.ClosedByID != nil && *e.ClosedByID == enjoyer.ID &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", conv.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", worker.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", enjoyer.ID)))
	})

	broadcasts.AssertBroadcasted(func(e events.PokeUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == pendingPoke.ID &&
			e.Status == models.PokeExpired &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", worker.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", enjoyer.ID)))
	})
}

func TestBlockCascadeCancelsProposedLinkUp(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)

	worker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Zuri",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Biko"
	})
	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	conv := openConversationFixture(t, client, worker, enjoyer, &shortTime.ID)

	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"3500"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	linkUp, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv.ID).
		OrderByDesc("id").
		First(client.Context())
	if err != nil {
		t.Fatalf("load proposed link-up: %v", err)
	}

	// Sex Worker blocks Sex Enjoyer -> redirects to /worker and cancels proposed Link-Up.
	client.ActingAs(&worker).
		Post("/blocks", url.Values{"blocked_user_id": {fmt.Sprint(enjoyer.ID)}}).
		AssertRedirect("/worker")

	client.Refresh(&linkUp)
	if linkUp.Status != models.LinkUpCancelled || linkUp.CancelledByID == nil || *linkUp.CancelledByID != worker.ID {
		t.Fatalf("expected proposed link-up cancelled by worker, got status=%q by=%v", linkUp.Status, linkUp.CancelledByID)
	}

	client.Refresh(&conv)
	if conv.Status != models.ConversationBlocked {
		t.Fatalf("expected conversation blocked, got %q", conv.Status)
	}

	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == linkUp.ID &&
			e.Status == models.LinkUpCancelled &&
			e.ServiceBundle.ID == linkUp.ServiceBundleID &&
			e.ServiceBundle.ListedTotalKES == 3500 &&
			len(e.ServiceBundle.Items) == 1 &&
			e.ServiceBundle.Items[0].ServiceID == shortTime.ID
	})
	broadcasts.AssertBroadcasted(func(e events.ConversationClosed, b broadcasttest.Broadcast) bool {
		return !b.Queued && e.ConversationID == conv.ID && e.Status == models.ConversationBlocked
	})
}

func TestMutualBlockInvisibilityAcrossAllSurfaces(t *testing.T) {
	directions := []struct {
		name            string
		workerInitiates bool
	}{
		{name: "enjoyer blocks worker", workerInitiates: false},
		{name: "worker blocks enjoyer", workerInitiates: true},
	}

	for _, tc := range directions {
		t.Run(tc.name, func(t *testing.T) {
			client := tests.New(t,
				laraveltest.FakeDisk(),
				laraveltest.Env(map[string]string{
					"BROADCAST_CONNECTION": "reverb",
					"REVERB_APP_ID":        "mpoko-test",
					"REVERB_APP_KEY":       "test-key",
					"REVERB_APP_SECRET":    "test-secret",
					"REVERB_HOST":          "localhost",
					"REVERB_PORT":          "8080",
					"REVERB_SCHEME":        "http",
				}),
			)
			_ = broadcasttest.New(client)

			worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
				displayName: "Sanaa",
				verified:    true,
				withCover:   false,
				rates:       map[string]int{"short-time": 4000},
			})

			// Upload a real gallery photo to the faked disk so GET /gallery-photos/{photo} serves 200 for unblocked users.
			client.ActingAs(&worker).
				Upload("/worker/gallery", nil, webtest.File{
					Field:   "photo",
					Name:    "cover.jpg",
					Content: testJPEGBytes(t, 160, 40, 120),
				}).
				AssertRedirect("/worker/profile")

			photo, err := model.Query[models.GalleryPhoto]().
				WhereEq("sex_worker_profile_id", profile.ID).
				First(client.Context())
			if err != nil {
				t.Fatalf("load uploaded photo: %v", err)
			}

			enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
				u.DisplayName = "Darius"
			})
			bystander := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
				u.DisplayName = "Bystander"
			})

			shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
			if err != nil {
				t.Fatalf("find short-time service: %v", err)
			}

			conv := openConversationFixture(t, client, worker, enjoyer, &shortTime.ID)
			client.ActingAs(&enjoyer).
				Post(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), url.Values{
					"service_ids[]":   {fmt.Sprint(shortTime.ID)},
					"agreed_rate_kes": {"4000"},
				}).
				AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

			linkUp, err := model.Query[models.LinkUp]().
				WhereEq("conversation_id", conv.ID).
				OrderByDesc("id").
				First(client.Context())
			if err != nil {
				t.Fatalf("load proposed link-up: %v", err)
			}
			client.ActingAs(&worker).
				Post(fmt.Sprintf("/link-ups/%d/confirmation", linkUp.ID), nil).
				AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))
			client.ActingAs(&enjoyer).
				PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
					"lat": -1.2921,
					"lng": 36.8219,
				}).
				AssertOK()

			// Perform Block in the test direction.
			if tc.workerInitiates {
				client.ActingAs(&worker).
					PostJSON("/blocks", map[string]any{"blocked_user_id": enjoyer.ID}).
					AssertOK()
			} else {
				client.ActingAs(&enjoyer).
					PostJSON("/blocks", map[string]any{"blocked_user_id": worker.ID}).
					AssertOK()
			}

			// Sex Worker goes Online again right next to the Scan point.
			now := date.Now(client.Context()).UTC()
			client.Refresh(&profile)
			setWorkerOnlineDirect(t, client, &profile, -1.2921, 36.8219, now)

			// 1. Blocked Sex Enjoyer cannot see Sex Worker in GET /scan; unblocked bystander still can.
			client.ActingAs(&enjoyer).
				Get("/scan?lat=-1.2921&lng=36.8219&radius_km=10").
				AssertOK().
				AssertInertia("Enjoyer/Scan").
				AssertProp("results", []any{})

			client.ActingAs(&bystander).
				Get("/scan?lat=-1.2921&lng=36.8219&radius_km=10").
				AssertOK().
				AssertInertia("Enjoyer/Scan").
				AssertProp("results.0.worker_id", worker.ID)

			// 2. GET /workers/{user} returns 404 for blocked Sex Enjoyer, 200 for unblocked bystander.
			client.ActingAs(&enjoyer).
				Get(fmt.Sprintf("/workers/%d", worker.ID)).
				AssertNotFound()

			client.ActingAs(&bystander).
				Get(fmt.Sprintf("/workers/%d", worker.ID)).
				AssertOK().
				AssertInertia("Enjoyer/WorkerProfile")

			// 3. GET /gallery-photos/{photo} returns 404 for blocked Sex Enjoyer, 200 for bystander & owner.
			client.NewBrowser().ActingAs(&enjoyer).
				Get(photo.URL()).
				AssertNotFound()

			client.NewBrowser().ActingAs(&bystander).
				Get(photo.URL()).
				AssertOK()

			client.NewBrowser().ActingAs(&worker).
				Get(photo.URL()).
				AssertOK()

			// 4. POST /workers/{user}/pokes is rejected for blocked pair.
			pokesBefore, err := model.Query[models.Poke]().Count(client.Context())
			if err != nil {
				t.Fatalf("count pokes: %v", err)
			}
			client.ActingAs(&enjoyer).
				PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{
					"service_ids": []int64{shortTime.ID},
					"note":        "Trying after block",
				}).
				AssertForbidden()
			pokesAfter, err := model.Query[models.Poke]().Count(client.Context())
			if err != nil {
				t.Fatalf("count pokes after: %v", err)
			}
			if pokesAfter != pokesBefore {
				t.Fatalf("expected no new poke created after block: before=%d after=%d", pokesBefore, pokesAfter)
			}

			// 5. POST /conversations/{id}/messages and /link-ups are rejected for BOTH users.
			for _, actor := range []*models.User{&enjoyer, &worker} {
				client.ActingAs(actor).
					PostJSON(fmt.Sprintf("/conversations/%d/messages", conv.ID), map[string]any{
						"body": "Message after block",
					}).
					AssertForbidden()

				client.ActingAs(actor).
					PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
						"service_ids":     []int64{shortTime.ID},
						"agreed_rate_kes": 4000,
					}).
					AssertForbidden()
			}
			client.AssertDatabaseMissing("messages", db.Values{"body": "Message after block"})

			// 6. POST /broadcasting/auth rejects BOTH private-conversations.{id} and private-link-ups.{id}.location.
			convChannel := fmt.Sprintf("private-conversations.%d", conv.ID)
			locChannel := fmt.Sprintf("private-link-ups.%d.location", linkUp.ID)
			for _, actor := range []*models.User{&enjoyer, &worker} {
				client.ActingAs(actor).
					Post("/broadcasting/auth", url.Values{
						"socket_id":    {"123.456"},
						"channel_name": {convChannel},
					}).
					AssertForbidden()

				client.ActingAs(actor).
					Post("/broadcasting/auth", url.Values{
						"socket_id":    {"123.456"},
						"channel_name": {locChannel},
					}).
					AssertForbidden()
			}

			// Defense-in-depth: even if a blocks row exists with an open conversation / active location sharing row,
			// channel auth STILL denies both channels because routes/channels.go checks IsBlockedBetween directly.
			if err := model.Update(client.Context(), &conv, db.Values{"status": models.ConversationOpen}); err != nil {
				t.Fatalf("reopen conv for channel auth guard test: %v", err)
			}
			if err := model.Update(client.Context(), &linkUp, db.Values{
				"status":                  models.LinkUpConfirmed,
				"location_sharing_active": true,
			}); err != nil {
				t.Fatalf("reactivate link-up for channel auth guard test: %v", err)
			}

			client.ActingAs(&worker).
				Post("/broadcasting/auth", url.Values{
					"socket_id":    {"123.456"},
					"channel_name": {convChannel},
				}).
				AssertForbidden()
			client.ActingAs(&worker).
				Post("/broadcasting/auth", url.Values{
					"socket_id":    {"123.456"},
					"channel_name": {locChannel},
				}).
				AssertForbidden()
		})
	}
}

func TestReportsValidationPersistenceAndAlsoBlockCascade(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)

	worker, enjoyer, conv, linkUp := createConfirmedLinkUpFixture(t, client, "Imani", "Caleb")
	otherWorker, otherEnjoyer, otherConv, otherLinkUp := createConfirmedLinkUpFixture(t, client, "Lulu", "Femi")
	_ = otherWorker
	_ = otherEnjoyer

	// Guest rejected.
	client.Post("/reports", url.Values{
		"reported_user_id": {fmt.Sprint(worker.ID)},
		"reason":           {"harassment"},
	}).AssertRedirect("/login")
	client.PostJSON("/reports", map[string]any{
		"reported_user_id": worker.ID,
		"reason":           "harassment",
	}).AssertUnauthorized()

	// Self-report rejected.
	client.ActingAs(&enjoyer).
		PostJSON("/reports", map[string]any{
			"reported_user_id": enjoyer.ID,
			"reason":           "harassment",
		}).
		AssertUnprocessable().
		AssertInvalid("reported_user_id")

	// Invalid reason rejected.
	client.ActingAs(&enjoyer).
		PostJSON("/reports", map[string]any{
			"reported_user_id": worker.ID,
			"reason":           "not_a_real_reason",
		}).
		AssertUnprocessable().
		AssertInvalid("reason")

	// Oversized details (>2000 runes) rejected.
	client.ActingAs(&enjoyer).
		PostJSON("/reports", map[string]any{
			"reported_user_id": worker.ID,
			"reason":           "safety_concern",
			"details":          strings.Repeat("x", 2001),
		}).
		AssertUnprocessable().
		AssertInvalid("details")

	// Missing reported user returns 404.
	client.ActingAs(&enjoyer).
		PostJSON("/reports", map[string]any{
			"reported_user_id": 999999,
			"reason":           "fake_profile",
		}).
		AssertNotFound()

	// Mismatched conversation_id rejected.
	client.ActingAs(&enjoyer).
		PostJSON("/reports", map[string]any{
			"reported_user_id": worker.ID,
			"reason":           "harassment",
			"conversation_id":  otherConv.ID,
		}).
		AssertUnprocessable().
		AssertInvalid("conversation_id")

	// Mismatched link_up_id rejected.
	client.ActingAs(&enjoyer).
		PostJSON("/reports", map[string]any{
			"reported_user_id": worker.ID,
			"reason":           "harassment",
			"conversation_id":  conv.ID,
			"link_up_id":       otherLinkUp.ID,
		}).
		AssertUnprocessable().
		AssertInvalid("conversation_id")

	// Valid Report WITHOUT also_block persists in open status and leaves Conversation/Link-Up open.
	client.ActingAs(&enjoyer).
		WithHeader("Referer", fmt.Sprintf("/conversations/%d", conv.ID)).
		Post("/reports", url.Values{
			"reported_user_id": {fmt.Sprint(worker.ID)},
			"reason":           {"safety_concern"},
			"details":          {"   Felt unsafe during coordination   "},
			"conversation_id":  {fmt.Sprint(conv.ID)},
			"link_up_id":       {fmt.Sprint(linkUp.ID)},
			"also_block":       {"0"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.AssertDatabaseHas("reports", db.Values{
		"reporter_id":     enjoyer.ID,
		"reported_id":     worker.ID,
		"conversation_id": conv.ID,
		"link_up_id":      linkUp.ID,
		"reason":          string(models.ReportReasonSafetyConcern),
		"details":         "Felt unsafe during coordination",
		"status":          string(models.ReportStatusOpen),
	})
	client.AssertDatabaseCount("blocks", 0)
	client.Refresh(&conv)
	if conv.Status != models.ConversationOpen {
		t.Fatalf("expected conversation to stay open when also_block=false, got %q", conv.Status)
	}

	// Start live location sharing + En Route, then submit Report WITH also_block=true.
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
			"lat": -1.275555,
			"lng": 36.815555,
		}).
		AssertOK()
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/en-route", linkUp.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	now := date.Now(client.Context()).UTC()
	pendingPoke := client.Create(factories.Poke.For(enjoyer, "enjoyer").For(worker, "worker"), func(p *models.Poke) {
		p.Status = models.PokePending
		p.ExpiresAt = now.Add(20 * time.Minute)
	})

	client.ActingAs(&worker).
		Post("/reports", url.Values{
			"reported_user_id": {fmt.Sprint(enjoyer.ID)},
			"reason":           {"harassment"},
			"details":          {"Abusive messages in Conversation"},
			"conversation_id":  {fmt.Sprint(conv.ID)},
			"link_up_id":       {fmt.Sprint(linkUp.ID)},
			"also_block":       {"1"},
		}).
		AssertRedirect("/worker")

	// Report persisted as open.
	client.AssertDatabaseHas("reports", db.Values{
		"reporter_id":     worker.ID,
		"reported_id":     enjoyer.ID,
		"conversation_id": conv.ID,
		"link_up_id":      linkUp.ID,
		"reason":          string(models.ReportReasonHarassment),
		"details":         "Abusive messages in Conversation",
		"status":          string(models.ReportStatusOpen),
	})

	// Full Block cascade triggered!
	client.AssertDatabaseHas("blocks", db.Values{
		"blocker_id": worker.ID,
		"blocked_id": enjoyer.ID,
	})

	client.Refresh(&linkUp)
	if linkUp.Status != models.LinkUpCancelled ||
		linkUp.LocationSharingActive ||
		linkUp.LiveLat != nil ||
		linkUp.LiveLng != nil {
		t.Fatalf("expected link-up cancelled and location cleared on report+block, got %+v", linkUp)
	}

	profile, err := model.Query[models.SexWorkerProfile]().WhereEq("user_id", worker.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load sex worker profile: %v", err)
	}
	if profile.Availability != models.AvailabilityOffline {
		t.Fatalf("expected worker availability offline after report+block, got %q", profile.Availability)
	}

	client.Refresh(&conv)
	if conv.Status != models.ConversationBlocked {
		t.Fatalf("expected conversation blocked after report+block, got %q", conv.Status)
	}

	client.Refresh(&pendingPoke)
	if pendingPoke.Status != models.PokeExpired {
		t.Fatalf("expected pending poke expired after report+block, got %q", pendingPoke.Status)
	}

	broadcasts.AssertBroadcasted(func(e events.LinkUpLocationStopped, b broadcasttest.Broadcast) bool {
		return !b.Queued && e.LinkUpID == linkUp.ID && e.Reason == "blocked"
	})
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == linkUp.ID &&
			e.Status == models.LinkUpCancelled &&
			e.ServiceBundle.ID == linkUp.ServiceBundleID &&
			len(e.ServiceBundle.Items) == 1
	})
	broadcasts.AssertBroadcasted(func(e events.ConversationClosed, b broadcasttest.Broadcast) bool {
		return !b.Queued && e.ConversationID == conv.ID && e.Status == models.ConversationBlocked
	})
	broadcasts.AssertBroadcasted(func(e events.PokeUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued && e.ID == pendingPoke.ID && e.Status == models.PokeExpired
	})
}
