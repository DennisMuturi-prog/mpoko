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
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/events"
	"app/jobs"
	"app/models"
)

func createConfirmedLinkUpFixture(
	t *testing.T,
	client *laraveltest.Client,
	workerDisplayName string,
	enjoyerDisplayName string,
) (models.User, models.User, models.Conversation, models.LinkUp) {
	t.Helper()

	worker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: workerDisplayName,
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = enjoyerDisplayName
	})

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	conv := openConversationFixture(t, client, worker, enjoyer, &shortTime.ID)

	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), url.Values{
			"service_id":      {fmt.Sprint(shortTime.ID)},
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

	client.Refresh(&linkUp)
	if linkUp.Status != models.LinkUpConfirmed {
		t.Fatalf("link-up status = %q, want confirmed", linkUp.Status)
	}

	return worker, enjoyer, conv, linkUp
}

func assertEphemeralLocationPurged(
	t *testing.T,
	client *laraveltest.Client,
	worker *models.User,
	convID int64,
	linkUp *models.LinkUp,
	forbiddenSnippets ...string,
) {
	t.Helper()

	client.Refresh(linkUp)
	if linkUp.LocationSharingActive ||
		linkUp.LocationSharingStartedAt != nil ||
		linkUp.LiveLat != nil ||
		linkUp.LiveLng != nil ||
		linkUp.LiveUpdatedAt != nil ||
		linkUp.FallbackPinLat != nil ||
		linkUp.FallbackPinLng != nil {
		t.Fatalf(
			"expected all ephemeral location fields purged, got active=%v started_at=%v live=(%v,%v) updated=%v fallback=(%v,%v)",
			linkUp.LocationSharingActive,
			linkUp.LocationSharingStartedAt,
			linkUp.LiveLat,
			linkUp.LiveLng,
			linkUp.LiveUpdatedAt,
			linkUp.FallbackPinLat,
			linkUp.FallbackPinLng,
		)
	}

	// GET /location returns active: false with null coordinates.
	locRes := client.ActingAs(worker).
		GetJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID)).
		AssertOK().
		AssertJSONPath("active", false).
		AssertJSONPath("live_lat", nil).
		AssertJSONPath("live_lng", nil).
		AssertJSONPath("fallback_pin_lat", nil).
		AssertJSONPath("fallback_pin_lng", nil)

	// Conversations/Show passes null activeLinkUpLocation and leaks zero coordinates.
	showRes := client.ActingAs(worker).
		Get(fmt.Sprintf("/conversations/%d", convID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("activeLinkUpLocation", nil)

	for _, snippet := range forbiddenSnippets {
		if snippet == "" {
			continue
		}
		if strings.Contains(locRes.Body, snippet) {
			t.Fatalf("GET /location body leaked purged coordinate %q: %s", snippet, locRes.Body)
		}
		if strings.Contains(showRes.Body, snippet) {
			t.Fatalf("Conversations/Show body leaked purged coordinate %q", snippet)
		}
	}

	// Private location channel rejects Sex Worker once location sharing is inactive.
	client.ActingAs(worker).
		Post("/broadcasting/auth", url.Values{
			"socket_id":    {"123.456"},
			"channel_name": {fmt.Sprintf("private-link-ups.%d.location", linkUp.ID)},
		}).
		AssertForbidden()
}

func TestLinkUpLocationPermissionsChannelAuthLiveUpdatesAndFallbackPin(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)

	worker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Zahara",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4500},
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Malik"
	})
	outsider := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Outsider"
	})
	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	conv := openConversationFixture(t, client, worker, enjoyer, &shortTime.ID)

	// Propose a Link-Up (still proposed — not yet confirmed).
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), url.Values{
			"service_id":      {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"4500"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	linkUp, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv.ID).
		OrderByDesc("id").
		First(client.Context())
	if err != nil {
		t.Fatalf("load proposed link-up: %v", err)
	}

	authChannel := func(c *laraveltest.Client, channel string) {
		t.Helper()
		c.Post("/broadcasting/auth", url.Values{
			"socket_id":    {"123.456"},
			"channel_name": {channel},
		}).AssertOK()
	}
	denyChannel := func(c *laraveltest.Client, channel string) {
		t.Helper()
		c.Post("/broadcasting/auth", url.Values{
			"socket_id":    {"123.456"},
			"channel_name": {channel},
		}).AssertForbidden()
	}

	locationChannel := fmt.Sprintf("private-link-ups.%d.location", linkUp.ID)

	// Guests are rejected across endpoints & channel auth.
	client.Get(fmt.Sprintf("/link-ups/%d/location", linkUp.ID)).AssertRedirect("/login")
	client.PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{"lat": -1.2921, "lng": 36.8219}).AssertUnauthorized()
	denyChannel(client, locationChannel)

	// Proposed Link-Up rejects starting location sharing, fallback pin, and channel auth.
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{"lat": -1.2921, "lng": 36.8219}).
		AssertUnprocessable().
		AssertInvalid("location")
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp.ID), map[string]any{"lat": -1.2921, "lng": 36.8219}).
		AssertUnprocessable().
		AssertInvalid("location")
	client.ActingAs(&enjoyer).
		DeleteJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID)).
		AssertUnprocessable().
		AssertInvalid("location")
	denyChannel(client.ActingAs(&worker), locationChannel)

	// Confirm the Link-Up.
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/confirmation", linkUp.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	// Before sharing starts, channel auth is still denied and GET /location returns active: false.
	denyChannel(client.ActingAs(&worker), locationChannel)
	client.ActingAs(&worker).
		GetJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID)).
		AssertOK().
		AssertJSONPath("active", false).
		AssertJSONPath("live_lat", nil).
		AssertJSONPath("live_lng", nil)

	// Permission boundaries:
	// Worker & outsider cannot PUT /location, PUT /fallback-pin, or DELETE /location.
	for _, actor := range []*models.User{&worker, &outsider} {
		client.ActingAs(actor).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{"lat": -1.2921, "lng": 36.8219}).
			AssertForbidden()
		client.ActingAs(actor).
			PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp.ID), map[string]any{"lat": -1.2921, "lng": 36.8219}).
			AssertForbidden()
		client.ActingAs(actor).
			DeleteJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID)).
			AssertForbidden()
	}

	// Enjoyer & outsider cannot GET /location.
	client.ActingAs(&enjoyer).GetJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID)).AssertForbidden()
	client.ActingAs(&outsider).GetJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID)).AssertForbidden()

	// Invalid coordinates rejected.
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{"lat": 95.0, "lng": 36.8219}).
		AssertUnprocessable().
		AssertInvalid("lat")
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp.ID), map[string]any{"lat": -1.2921, "lng": -181.5}).
		AssertUnprocessable().
		AssertInvalid("lng")

	// Sex Enjoyer starts live location sharing.
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
			"lat": -1.286389,
			"lng": 36.817223,
		}).
		AssertOK().
		AssertJSONPath("ok", true).
		AssertJSONPath("location_sharing_active", true)

	client.Refresh(&linkUp)
	if !linkUp.LocationSharingActive || linkUp.LocationSharingStartedAt == nil || linkUp.LiveLat == nil || linkUp.LiveLng == nil || linkUp.LiveUpdatedAt == nil {
		t.Fatalf("expected active live location fields set, got %+v", linkUp)
	}
	firstStartedAt := *linkUp.LocationSharingStartedAt

	// Verify LinkUpUpdated broadcast includes location_sharing_active=true and NEVER coordinates.
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		payload := b.Payload()
		return !b.Queued &&
			e.ID == linkUp.ID &&
			e.LocationSharingActive &&
			payload["location_sharing_active"] == true &&
			payload["live_lat"] == nil &&
			payload["live_lng"] == nil &&
			payload["fallback_pin_lat"] == nil &&
			payload["fallback_pin_lng"] == nil
	})

	// Verify LinkUpLocationUpdated broadcasts ONLY on private-link-ups.<id>.location.
	broadcasts.AssertBroadcasted(func(e events.LinkUpLocationUpdated, b broadcasttest.Broadcast) bool {
		payload := b.Payload()
		return !b.Queued &&
			len(b.Channels) == 1 &&
			b.Channels[0] == broadcast.Private(fmt.Sprintf("link-ups.%d.location", linkUp.ID)) &&
			e.LinkUpID == linkUp.ID &&
			payload["live_lat"] == -1.286389 &&
			payload["live_lng"] == 36.817223
	})

	// Channel auth now allows ONLY the paired Sex Worker — still rejects Sex Enjoyer & outsider.
	authChannel(client.ActingAs(&worker), locationChannel)
	denyChannel(client.ActingAs(&enjoyer), locationChannel)
	denyChannel(client.ActingAs(&outsider), locationChannel)

	// Sex Worker sees live coordinates via GET /location and Conversations/Show prop;
	// Sex Enjoyer's Conversations/Show prop is null and leaks no coordinates.
	client.ActingAs(&worker).
		GetJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID)).
		AssertOK().
		AssertJSONPath("active", true).
		AssertJSONPath("live_lat", -1.286389).
		AssertJSONPath("live_lng", 36.817223)

	client.ActingAs(&worker).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("activeLinkUpLocation.active", true).
		AssertProp("activeLinkUpLocation.live_lat", -1.286389).
		AssertProp("activeLinkUpLocation.live_lng", 36.817223)

	enjoyerShow := client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("activeLinkUpLocation", nil).
		AssertProp("activeOrLatestLinkUp.location_sharing_active", true)
	if strings.Contains(enjoyerShow.Body, "-1.286389") || strings.Contains(enjoyerShow.Body, "36.817223") {
		t.Fatalf("enjoyer Conversations/Show unexpectedly included coordinate payload")
	}

	// Second live update + static fallback pin preserve original started_at and update in place.
	client.Travel(5 * time.Minute)
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
			"lat": -1.290111,
			"lng": 36.820222,
		}).
		AssertOK()

	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp.ID), map[string]any{
			"lat": -1.295555,
			"lng": 36.825555,
		}).
		AssertOK().
		AssertJSONPath("ok", true).
		AssertJSONPath("location_sharing_active", true)

	client.Refresh(&linkUp)
	if !linkUp.LocationSharingStartedAt.Equal(firstStartedAt) {
		t.Fatalf("location_sharing_started_at changed on update: got %v, want %v", linkUp.LocationSharingStartedAt, firstStartedAt)
	}
	if *linkUp.LiveLat != -1.290111 || *linkUp.LiveLng != 36.820222 || *linkUp.FallbackPinLat != -1.295555 || *linkUp.FallbackPinLng != 36.825555 {
		t.Fatalf("unexpected updated coordinates: live=(%v,%v) fallback=(%v,%v)", linkUp.LiveLat, linkUp.LiveLng, linkUp.FallbackPinLat, linkUp.FallbackPinLng)
	}

	broadcasts.AssertBroadcasted(func(e events.LinkUpLocationUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			len(b.Channels) == 1 &&
			b.Channels[0] == broadcast.Private(fmt.Sprintf("link-ups.%d.location", linkUp.ID)) &&
			e.LinkUpID == linkUp.ID &&
			e.LiveLat != nil && *e.LiveLat == -1.290111 &&
			e.FallbackPinLat != nil && *e.FallbackPinLat == -1.295555 &&
			e.FallbackPinLng != nil && *e.FallbackPinLng == 36.825555
	})

	// Suspended Sex Worker is immediately rejected from GET /location and private location channel.
	suspendedAt := date.Now(client.Context()).UTC()
	if err := model.Update(client.Context(), &worker, map[string]any{"suspended_at": &suspendedAt}); err != nil {
		t.Fatalf("suspend worker: %v", err)
	}
	denyChannel(client.ActingAs(&worker), locationChannel)
}

func TestLinkUpLocationPurgeOnManualStopArrivalCancellationAndTwoHourTimeout(t *testing.T) {
	t.Run("manual stop purges coordinates and broadcasts LinkUpLocationStopped", func(t *testing.T) {
		client, broadcasts := newReverbTestClient(t)
		worker, enjoyer, conv, linkUp := createConfirmedLinkUpFixture(t, client, "Amina", "Sam")

		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
				"lat": -1.271234,
				"lng": 36.811234,
			}).
			AssertOK()
		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp.ID), map[string]any{
				"lat": -1.279876,
				"lng": 36.819876,
			}).
			AssertOK()

		client.ActingAs(&enjoyer).
			DeleteJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID)).
			AssertOK().
			AssertJSONPath("ok", true).
			AssertJSONPath("location_sharing_active", false)

		broadcasts.AssertBroadcasted(func(e events.LinkUpLocationStopped, b broadcasttest.Broadcast) bool {
			return !b.Queued &&
				e.LinkUpID == linkUp.ID &&
				e.ConversationID == conv.ID &&
				e.Reason == "stopped" &&
				slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("link-ups.%d.location", linkUp.ID))) &&
				slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", conv.ID)))
		})

		assertEphemeralLocationPurged(t, client, &worker, conv.ID, &linkUp, "-1.271234", "36.811234", "-1.279876", "36.819876")

		// Non-JSON DELETE also stops sharing and redirects back to the Conversation.
		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp.ID), map[string]any{
				"lat": -1.273333,
				"lng": 36.813333,
			}).
			AssertOK()
		client.ActingAs(&enjoyer).
			Delete(fmt.Sprintf("/link-ups/%d/location", linkUp.ID)).
			AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))
		assertEphemeralLocationPurged(t, client, &worker, conv.ID, &linkUp, "-1.273333", "36.813333")
	})

	t.Run("marking arrived purges coordinates and broadcasts LinkUpLocationStopped", func(t *testing.T) {
		client, broadcasts := newReverbTestClient(t)
		worker, enjoyer, conv, linkUp := createConfirmedLinkUpFixture(t, client, "Binti", "Rami")

		client.ActingAs(&worker).
			Post(fmt.Sprintf("/link-ups/%d/en-route", linkUp.ID), nil).
			AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
				"lat": -1.301234,
				"lng": 36.791234,
			}).
			AssertOK()

		client.ActingAs(&worker).
			Post(fmt.Sprintf("/link-ups/%d/arrival", linkUp.ID), nil).
			AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

		broadcasts.AssertBroadcasted(func(e events.LinkUpLocationStopped, b broadcasttest.Broadcast) bool {
			return !b.Queued &&
				e.LinkUpID == linkUp.ID &&
				e.ConversationID == conv.ID &&
				e.Reason == "arrived" &&
				slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("link-ups.%d.location", linkUp.ID))) &&
				slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", conv.ID)))
		})

		assertEphemeralLocationPurged(t, client, &worker, conv.ID, &linkUp, "-1.301234", "36.791234")

		// Arrived Link-Up rejects restarting location sharing.
		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{"lat": -1.301234, "lng": 36.791234}).
			AssertUnprocessable().
			AssertInvalid("location")

		// Completed Link-Up also rejects restarting location sharing.
		client.ActingAs(&enjoyer).
			Post(fmt.Sprintf("/link-ups/%d/completion", linkUp.ID), nil).
			AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))
		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{"lat": -1.301234, "lng": 36.791234}).
			AssertUnprocessable().
			AssertInvalid("location")
	})

	t.Run("cancelling confirmed or en route link-up purges coordinates and broadcasts LinkUpLocationStopped", func(t *testing.T) {
		client, broadcasts := newReverbTestClient(t)
		worker, enjoyer, conv, linkUp := createConfirmedLinkUpFixture(t, client, "Celine", "Omar")

		client.ActingAs(&worker).
			Post(fmt.Sprintf("/link-ups/%d/en-route", linkUp.ID), nil).
			AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp.ID), map[string]any{
				"lat": -1.315678,
				"lng": 36.785678,
			}).
			AssertOK()

		client.ActingAs(&enjoyer).
			Post(fmt.Sprintf("/link-ups/%d/cancellation", linkUp.ID), nil).
			AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

		broadcasts.AssertBroadcasted(func(e events.LinkUpLocationStopped, b broadcasttest.Broadcast) bool {
			return !b.Queued &&
				e.LinkUpID == linkUp.ID &&
				e.ConversationID == conv.ID &&
				e.Reason == "cancelled" &&
				slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("link-ups.%d.location", linkUp.ID))) &&
				slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", conv.ID)))
		})

		assertEphemeralLocationPurged(t, client, &worker, conv.ID, &linkUp, "-1.315678", "36.785678")

		// Cancelled Link-Up rejects restarting location sharing.
		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{"lat": -1.315678, "lng": 36.785678}).
			AssertUnprocessable().
			AssertInvalid("location")

		// Cancelling while still Confirmed (before En Route) also purges coordinates.
		worker2, enjoyer2, conv2, confirmedLinkUp := createConfirmedLinkUpFixture(t, client, "CelineTwo", "OmarTwo")
		client.ActingAs(&enjoyer2).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", confirmedLinkUp.ID), map[string]any{
				"lat": -1.325678,
				"lng": 36.775678,
			}).
			AssertOK()
		client.ActingAs(&worker2).
			Post(fmt.Sprintf("/link-ups/%d/cancellation", confirmedLinkUp.ID), nil).
			AssertRedirect(fmt.Sprintf("/conversations/%d", conv2.ID))
		broadcasts.AssertBroadcasted(func(e events.LinkUpLocationStopped, b broadcasttest.Broadcast) bool {
			return !b.Queued &&
				e.LinkUpID == confirmedLinkUp.ID &&
				e.ConversationID == conv2.ID &&
				e.Reason == "cancelled"
		})
		assertEphemeralLocationPurged(t, client, &worker2, conv2.ID, &confirmedLinkUp, "-1.325678", "36.775678")
	})

	t.Run("2-hour timeout job expires stale sharing while preserving fresh sharing", func(t *testing.T) {
		client, broadcasts := newReverbTestClient(t)

		workerStale, enjoyerStale, convStale, staleLinkUp := createConfirmedLinkUpFixture(t, client, "Dalia", "Yusuf")
		workerFresh, enjoyerFresh, convFresh, freshLinkUp := createConfirmedLinkUpFixture(t, client, "Eshe", "Kip")

		// Stale Link-Up starts sharing at T=0.
		client.ActingAs(&enjoyerStale).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", staleLinkUp.ID), map[string]any{
				"lat": -1.255555,
				"lng": 36.855555,
			}).
			AssertOK()

		// Advance 1h30m; fresh Link-Up starts sharing at T=1h30m.
		client.Travel(90 * time.Minute)
		client.ActingAs(&enjoyerFresh).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", freshLinkUp.ID), map[string]any{
				"lat": -1.266666,
				"lng": 36.866666,
			}).
			AssertOK()

		// Advance another 31m -> total 2h01m since staleLinkUp started, only 31m since freshLinkUp started.
		client.Travel(31 * time.Minute)

		client.Attempt(jobs.ExpireLinkUpLocations{}).AssertSucceeded()

		// Stale Link-Up is purged and broadcast stopped with reason "timeout".
		broadcasts.AssertBroadcasted(func(e events.LinkUpLocationStopped, b broadcasttest.Broadcast) bool {
			return !b.Queued &&
				e.LinkUpID == staleLinkUp.ID &&
				e.ConversationID == convStale.ID &&
				e.Reason == "timeout" &&
				slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("link-ups.%d.location", staleLinkUp.ID))) &&
				slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", convStale.ID)))
		})
		assertEphemeralLocationPurged(t, client, &workerStale, convStale.ID, &staleLinkUp, "-1.255555", "36.855555")

		// Fresh Link-Up remains active and untouched.
		client.Refresh(&freshLinkUp)
		if !freshLinkUp.LocationSharingActive || freshLinkUp.LiveLat == nil || *freshLinkUp.LiveLat != -1.266666 {
			t.Fatalf("expected fresh link-up location to remain active, got %+v", freshLinkUp)
		}
		client.ActingAs(&workerFresh).
			GetJSON(fmt.Sprintf("/link-ups/%d/location", freshLinkUp.ID)).
			AssertOK().
			AssertJSONPath("active", true).
			AssertJSONPath("live_lat", -1.266666).
			AssertJSONPath("live_lng", 36.866666)
		client.ActingAs(&workerFresh).
			Get(fmt.Sprintf("/conversations/%d", convFresh.ID)).
			AssertOK().
			AssertProp("activeLinkUpLocation.active", true)
	})

	t.Run("background PUT rejected after manual stop or timeout without re-activating", func(t *testing.T) {
		client, _ := newReverbTestClient(t)
		worker, enjoyer, conv, linkUp := createConfirmedLinkUpFixture(t, client, "Farah", "Musa")

		// Start sharing explicitly, then stop manually.
		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
				"lat":        -1.281000,
				"lng":        36.811000,
				"background": false,
			}).
			AssertOK()

		client.ActingAs(&enjoyer).
			DeleteJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID)).
			AssertOK()

		// A stale watchPosition background tick arriving after manual stop MUST get 409 and NOT re-activate.
		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
				"lat":        -1.289999,
				"lng":        36.819999,
				"background": true,
			}).
			AssertConflict().
			AssertJSONPath("ok", false).
			AssertJSONPath("error", "location_sharing_not_active")

		assertEphemeralLocationPurged(t, client, &worker, conv.ID, &linkUp, "-1.289999", "36.819999")

		// Also verify background PUT after 2-hour timeout job gets 409 and does NOT re-activate.
		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
				"lat":        -1.282000,
				"lng":        36.812000,
				"background": false,
			}).
			AssertOK()

		client.Travel(2*time.Hour + time.Minute)
		client.Attempt(jobs.ExpireLinkUpLocations{}).AssertSucceeded()

		client.ActingAs(&enjoyer).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
				"lat":        -1.287777,
				"lng":        36.817777,
				"background": true,
			}).
			AssertConflict().
			AssertJSONPath("error", "location_sharing_not_active")

		assertEphemeralLocationPurged(t, client, &worker, conv.ID, &linkUp, "-1.287777", "36.817777")
	})

	t.Run("PUT location and fallback-pin past 2 hours immediately purge and broadcast timeout stop", func(t *testing.T) {
		client, broadcasts := newReverbTestClient(t)

		// 1. Live location PUT past 2 hours (before cleanup job has run).
		worker1, enjoyer1, conv1, linkUp1 := createConfirmedLinkUpFixture(t, client, "Gala", "Noor")
		client.ActingAs(&enjoyer1).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp1.ID), map[string]any{
				"lat": -1.241111,
				"lng": 36.841111,
			}).
			AssertOK()

		client.Travel(2 * time.Hour)

		client.ActingAs(&enjoyer1).
			PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp1.ID), map[string]any{
				"lat":        -1.242222,
				"lng":        36.842222,
				"background": true,
			}).
			AssertConflict().
			AssertJSONPath("ok", false).
			AssertJSONPath("error", "location_sharing_expired")

		broadcasts.AssertBroadcasted(func(e events.LinkUpLocationStopped, b broadcasttest.Broadcast) bool {
			return !b.Queued &&
				e.LinkUpID == linkUp1.ID &&
				e.ConversationID == conv1.ID &&
				e.Reason == "timeout" &&
				slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("link-ups.%d.location", linkUp1.ID))) &&
				slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", conv1.ID)))
		})
		broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
			return !b.Queued &&
				e.ID == linkUp1.ID &&
				!e.LocationSharingActive
		})
		assertEphemeralLocationPurged(t, client, &worker1, conv1.ID, &linkUp1, "-1.241111", "36.841111", "-1.242222", "36.842222")

		// 2. Fallback pin PUT past 2 hours (before cleanup job has run).
		worker2, enjoyer2, conv2, linkUp2 := createConfirmedLinkUpFixture(t, client, "Hana", "Otis")
		client.ActingAs(&enjoyer2).
			PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp2.ID), map[string]any{
				"lat": -1.251111,
				"lng": 36.851111,
			}).
			AssertOK()

		client.Travel(2*time.Hour + 5*time.Minute)

		client.ActingAs(&enjoyer2).
			PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp2.ID), map[string]any{
				"lat": -1.252222,
				"lng": 36.852222,
			}).
			AssertConflict().
			AssertJSONPath("ok", false).
			AssertJSONPath("error", "location_sharing_expired")

		broadcasts.AssertBroadcasted(func(e events.LinkUpLocationStopped, b broadcasttest.Broadcast) bool {
			return !b.Queued &&
				e.LinkUpID == linkUp2.ID &&
				e.ConversationID == conv2.ID &&
				e.Reason == "timeout"
		})
		assertEphemeralLocationPurged(t, client, &worker2, conv2.ID, &linkUp2, "-1.251111", "36.851111", "-1.252222", "36.852222")
	})
}
