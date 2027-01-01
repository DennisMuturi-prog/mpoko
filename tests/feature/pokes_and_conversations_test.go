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

	"app/actions"
	"app/database/factories"
	"app/events"
	"app/jobs"
	"app/models"
	"app/tests"
)

func newReverbTestClient(t *testing.T) (*laraveltest.Client, *broadcasttest.Fake) {
	t.Helper()

	client := tests.New(t, laraveltest.Env(map[string]string{
		"BROADCAST_CONNECTION": "reverb",
		"REVERB_APP_ID":        "mpoko-test",
		"REVERB_APP_KEY":       "test-key",
		"REVERB_APP_SECRET":    "test-secret",
		"REVERB_HOST":          "localhost",
		"REVERB_PORT":          "8080",
		"REVERB_SCHEME":        "http",
	}))
	broadcasts := broadcasttest.New(client)

	return client, broadcasts
}

func TestPokeGuardsEligibilityAndDeclineCooldown(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)
	now := date.Now(client.Context()).UTC()

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Zuri Online",
		bio:         "Friendly and punctual",
		email:       "zuri-secret@example.com",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}
	overnight, err := factories.FindServiceBySlug(client.Context(), "overnight")
	if err != nil {
		t.Fatalf("find overnight service: %v", err)
	}

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.Name = "Secret Legal Enjoyer"
		u.DisplayName = "Kofi"
		u.Email = "kofi-private@example.com"
	})

	// 1. Offline Sex Worker rejects Pokes and WorkerProfile reports ineligible.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/workers/%d", worker.ID)).
		AssertOK().
		AssertInertia("Enjoyer/WorkerProfile").
		AssertProp("pokeEligibility.can_poke", false).
		AssertProp("pokeEligibility.code", "worker_unavailable")

	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{
			"service_ids": []int64{shortTime.ID},
			"note":        "Hey there",
		}).
		AssertUnprocessable().
		AssertInvalid("poke")
	broadcasts.AssertNothingBroadcasted()

	// 2. Busy Sex Worker also rejects Pokes.
	if err := model.Update(client.Context(), &profile, db.Values{
		"availability": models.AvailabilityBusy,
	}); err != nil {
		t.Fatalf("set busy: %v", err)
	}
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{
			"note": "Are you free?",
		}).
		AssertUnprocessable().
		AssertInvalid("poke")

	// 3. Unverified Sex Worker returns 404.
	unverifiedWorker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Unverified",
		verified:    false,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", unverifiedWorker.ID), map[string]any{"note": "Hi"}).
		AssertNotFound()

	// 4. Bring Sex Worker Online.
	setWorkerOnlineDirect(t, client, &profile, -1.2921, 36.8219, now)

	// Note > 200 UTF-8 runes is rejected.
	tooLongNote := strings.Repeat("a", 201)
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{
			"service_ids": []int64{shortTime.ID},
			"note":        tooLongNote,
		}).
		AssertUnprocessable().
		AssertInvalid("note")

	// Service not offered by this Sex Worker is rejected.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{
			"service_ids": []int64{overnight.ID},
			"note":        "Overnight?",
		}).
		AssertUnprocessable().
		AssertInvalid("service_ids")

	// 5. Valid Poke with exactly 200 UTF-8 runes succeeds and broadcasts PokeCreated synchronously.
	exactNote := strings.Repeat("é", 200)
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/workers/%d/pokes", worker.ID), url.Values{
			"service_ids[]": {fmt.Sprint(shortTime.ID)},
			"note":          {exactNote},
		}).
		AssertRedirect("/pokes")

	poke, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyer.ID).
		WhereEq("worker_id", worker.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("load created poke: %v", err)
	}
	if poke.Status != models.PokePending {
		t.Fatalf("poke status = %q, want pending", poke.Status)
	}
	if poke.ServiceBundleID == nil {
		t.Fatalf("poke service_bundle_id is nil, want bundle id")
	}

	broadcasts.AssertBroadcasted(func(e events.PokeCreated, b broadcasttest.Broadcast) bool {
		payload := b.Payload()
		return !b.Queued &&
			len(b.Channels) == 1 &&
			b.Channels[0] == broadcast.Private(fmt.Sprintf("users.%d", worker.ID)) &&
			e.ID == poke.ID &&
			e.ServiceBundle != nil &&
			e.ServiceBundle.ID == *poke.ServiceBundleID &&
			e.ServiceBundle.ListedTotalKES == 3500 &&
			len(e.ServiceBundle.Items) == 1 &&
			e.ServiceBundle.Items[0].ServiceID == shortTime.ID &&
			e.ServiceBundle.Items[0].ServiceName == shortTime.Name &&
			e.ServiceBundle.Items[0].ListedRateKES == 3500 &&
			payload["display_name"] == "Kofi" &&
			payload["service_bundle"] != nil &&
			payload["note"] == exactNote &&
			payload["status"] == string(models.PokePending) &&
			payload["email"] == nil
	})

	// 6. Duplicate pending Poke is blocked, and WorkerProfile shows pending_poke_id.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/workers/%d", worker.ID)).
		AssertOK().
		AssertInertia("Enjoyer/WorkerProfile").
		AssertProp("pokeEligibility.can_poke", false).
		AssertProp("pokeEligibility.code", "pending_poke").
		AssertProp("pokeEligibility.pending_poke_id", float64(poke.ID))

	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{
			"note": "Second poke",
		}).
		AssertUnprocessable().
		AssertInvalid("poke")

	// 7. Sex Worker views incoming Pokes without private enjoyer PII leaked.
	workerPokesRes := client.ActingAs(&worker).
		Get("/worker/pokes").
		AssertOK().
		AssertInertia("Worker/Pokes").
		AssertPropCount("pokes", 1)
	if strings.Contains(workerPokesRes.Body, "Secret Legal Enjoyer") || strings.Contains(workerPokesRes.Body, "kofi-private@example.com") {
		t.Fatalf("worker pokes leaked private enjoyer PII")
	}

	// 8. Sex Worker declines Poke -> broadcasts PokeUpdated to both users and triggers 24h cooldown.
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/worker/pokes/%d/decline", poke.ID), nil).
		AssertRedirect("/worker/pokes")

	client.Refresh(&poke)
	if poke.Status != models.PokeDeclined || poke.RespondedAt == nil {
		t.Fatalf("declined poke status=%q responded_at=%v", poke.Status, poke.RespondedAt)
	}

	broadcasts.AssertBroadcasted(func(e events.PokeUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == poke.ID &&
			e.Status == models.PokeDeclined &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", worker.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", enjoyer.ID)))
	})

	// Re-poking immediately is blocked by 24h cooldown.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/workers/%d", worker.ID)).
		AssertOK().
		AssertProp("pokeEligibility.can_poke", false).
		AssertProp("pokeEligibility.code", "decline_cooldown")

	client.Travel(23*time.Hour + 59*time.Minute)
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{"note": "Still too soon"}).
		AssertUnprocessable().
		AssertInvalid("poke")

	// After 24h + 2m (past 24h cooldown), re-poking succeeds!
	client.Travel(2 * time.Minute)
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/workers/%d", worker.ID)).
		AssertOK().
		AssertProp("pokeEligibility.can_poke", true)

	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/workers/%d/pokes", worker.ID), url.Values{
			"note": {"Checking in after 24h"},
		}).
		AssertRedirect("/pokes")
}

func TestEnjoyerWithdrawPokeAndExpiryJob(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)
	now := date.Now(client.Context()).UTC()

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Amara",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})
	setWorkerOnlineDirect(t, client, &profile, -1.2921, 36.8219, now)

	enjoyerA := client.Create(factories.User.State(factories.SexEnjoyer))
	enjoyerB := client.Create(factories.User.State(factories.SexEnjoyer))

	// Enjoyer A sends Poke and withdraws it.
	client.ActingAs(&enjoyerA).
		Post(fmt.Sprintf("/workers/%d/pokes", worker.ID), url.Values{"note": {"Hello"}}).
		AssertRedirect("/pokes")

	pokeA, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyerA.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("load pokeA: %v", err)
	}

	// Another Sex Enjoyer cannot withdraw Enjoyer A's Poke.
	client.ActingAs(&enjoyerB).
		Delete(fmt.Sprintf("/pokes/%d", pokeA.ID)).
		AssertForbidden()

	client.ActingAs(&enjoyerA).
		Delete(fmt.Sprintf("/pokes/%d", pokeA.ID)).
		AssertRedirect("/pokes")

	client.Refresh(&pokeA)
	if pokeA.Status != models.PokeWithdrawn || pokeA.RespondedAt == nil {
		t.Fatalf("pokeA status=%q responded_at=%v, want withdrawn", pokeA.Status, pokeA.RespondedAt)
	}
	broadcasts.AssertBroadcasted(func(e events.PokeUpdated, b broadcasttest.Broadcast) bool {
		return e.ID == pokeA.ID && e.Status == models.PokeWithdrawn
	})

	// Enjoyer A can immediately send a fresh Poke after withdrawing (no cooldown).
	client.ActingAs(&enjoyerA).
		Post(fmt.Sprintf("/workers/%d/pokes", worker.ID), url.Values{"note": {"Older poke"}}).
		AssertRedirect("/pokes")

	olderPoke, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyerA.ID).
		WhereEq("status", models.PokePending).
		First(client.Context())
	if err != nil {
		t.Fatalf("load older poke: %v", err)
	}

	// Travel 20 minutes, then Enjoyer B sends a newer Poke.
	client.Travel(20 * time.Minute)
	client.ActingAs(&enjoyerB).
		Post(fmt.Sprintf("/workers/%d/pokes", worker.ID), url.Values{"note": {"Newer poke"}}).
		AssertRedirect("/pokes")

	newerPoke, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyerB.ID).
		WhereEq("status", models.PokePending).
		First(client.Context())
	if err != nil {
		t.Fatalf("load newer poke: %v", err)
	}

	// Travel 11 more minutes (olderPoke is 31 min old -> expired; newerPoke is 11 min old -> still pending).
	client.Travel(11 * time.Minute)

	// Attempting to accept an expired Poke before the cleanup job runs marks it expired and returns 422.
	// First verify direct jobs.ExpirePendingPokes marks olderPoke expired while leaving newerPoke pending.
	if err := (jobs.ExpirePendingPokes{}).Handle(client.Context()); err != nil {
		t.Fatalf("ExpirePendingPokes.Handle: %v", err)
	}

	client.Refresh(&olderPoke)
	client.Refresh(&newerPoke)
	if olderPoke.Status != models.PokeExpired || olderPoke.RespondedAt == nil {
		t.Fatalf("olderPoke status=%q responded_at=%v, want expired", olderPoke.Status, olderPoke.RespondedAt)
	}
	if newerPoke.Status != models.PokePending {
		t.Fatalf("newerPoke status=%q, want pending", newerPoke.Status)
	}

	broadcasts.AssertBroadcasted(func(e events.PokeUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == olderPoke.ID &&
			e.Status == models.PokeExpired &&
			e.RespondedAt != nil &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", worker.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", enjoyerA.ID)))
	})

	// Also verify accepting a Poke that expired without the job running yet marks it expired and returns 422.
	client.Travel(20 * time.Minute) // newerPoke is now 31 minutes old
	client.ActingAs(&worker).
		PostJSON(fmt.Sprintf("/worker/pokes/%d/acceptance", newerPoke.ID), nil).
		AssertUnprocessable().
		AssertInvalid("poke")

	client.Refresh(&newerPoke)
	if newerPoke.Status != models.PokeExpired {
		t.Fatalf("newerPoke after late accept status=%q, want expired", newerPoke.Status)
	}

	// Verify declining an expired Poke (before cleanup job runs) marks it expired,
	// broadcasts PokeUpdated{expired}, returns 422, and does NOT trigger a 24-hour decline cooldown.
	client.ActingAs(&enjoyerB).
		Post(fmt.Sprintf("/workers/%d/pokes", worker.ID), url.Values{"note": {"Will expire before decline"}}).
		AssertRedirect("/pokes")

	expiringPoke, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyerB.ID).
		WhereEq("status", models.PokePending).
		OrderByDesc("id").
		First(client.Context())
	if err != nil {
		t.Fatalf("load expiring poke: %v", err)
	}

	client.Travel(31 * time.Minute)
	client.ActingAs(&worker).
		PostJSON(fmt.Sprintf("/worker/pokes/%d/decline", expiringPoke.ID), nil).
		AssertUnprocessable().
		AssertInvalid("poke")

	client.Refresh(&expiringPoke)
	if expiringPoke.Status != models.PokeExpired || expiringPoke.RespondedAt == nil {
		t.Fatalf("expiringPoke after late decline status=%q responded_at=%v, want expired with responded_at", expiringPoke.Status, expiringPoke.RespondedAt)
	}

	broadcasts.AssertBroadcasted(func(e events.PokeUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == expiringPoke.ID &&
			e.Status == models.PokeExpired &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", worker.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", enjoyerB.ID)))
	})

	// Enjoyer B is NOT in decline cooldown and can immediately send a fresh Poke.
	client.ActingAs(&enjoyerB).
		Get(fmt.Sprintf("/workers/%d", worker.ID)).
		AssertOK().
		AssertProp("pokeEligibility.can_poke", true)

	client.ActingAs(&enjoyerB).
		Post(fmt.Sprintf("/workers/%d/pokes", worker.ID), url.Values{"note": {"Fresh poke after expired decline"}}).
		AssertRedirect("/pokes")
}

func TestManualOfflineBlocksNewPokesButAllowsPendingResponsesAndOpenConversations(t *testing.T) {
	client, _ := newReverbTestClient(t)
	now := date.Now(client.Context()).UTC()

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Nia",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	setWorkerOnlineDirect(t, client, &profile, -1.2921, 36.8219, now)

	enjoyerExisting := client.Create(factories.User.State(factories.SexEnjoyer))
	enjoyerPending := client.Create(factories.User.State(factories.SexEnjoyer))
	enjoyerNew := client.Create(factories.User.State(factories.SexEnjoyer))

	// 1. Existing Conversation opened while Online.
	client.ActingAs(&enjoyerExisting).
		Post(fmt.Sprintf("/workers/%d/pokes", worker.ID), url.Values{"note": {"Open conv"}}).
		AssertRedirect("/pokes")
	existingPoke, err := model.Query[models.Poke]().WhereEq("enjoyer_id", enjoyerExisting.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load existing poke: %v", err)
	}
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/worker/pokes/%d/acceptance", existingPoke.ID), nil).
		AssertOK().
		AssertInertia("Conversations/Show")
	openConv, err := model.Query[models.Conversation]().WhereEq("poke_id", existingPoke.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load open conversation: %v", err)
	}

	// 2. Pending Poke received while Online.
	client.ActingAs(&enjoyerPending).
		Post(fmt.Sprintf("/workers/%d/pokes", worker.ID), url.Values{"note": {"Pending before offline"}}).
		AssertRedirect("/pokes")
	pendingPoke, err := model.Query[models.Poke]().WhereEq("enjoyer_id", enjoyerPending.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load pending poke: %v", err)
	}

	// 3. Sex Worker manually goes Offline.
	client.ActingAs(&worker).
		Put("/worker/availability", url.Values{"availability": {"offline"}}).
		AssertRedirect("/worker")

	// 4. New Poke from enjoyerNew is rejected because worker is Offline.
	client.ActingAs(&enjoyerNew).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{"note": "Late poke"}).
		AssertUnprocessable().
		AssertInvalid("poke")

	// 5. Offline Sex Worker CAN still accept the already-received pending Poke!
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/worker/pokes/%d/acceptance", pendingPoke.ID), nil).
		AssertOK().
		AssertInertia("Conversations/Show")
	client.Refresh(&pendingPoke)
	if pendingPoke.Status != models.PokeAccepted {
		t.Fatalf("pendingPoke accepted while offline status=%q, want accepted", pendingPoke.Status)
	}

	// 6. Offline Sex Worker CAN still send messages in the existing Open Conversation!
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/conversations/%d/messages", openConv.ID), url.Values{
			"body": {"Still here even while Offline!"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", openConv.ID))

	msgCount, err := model.Query[models.Message]().WhereEq("conversation_id", openConv.ID).Count(client.Context())
	if err != nil {
		t.Fatalf("count messages: %v", err)
	}
	if msgCount != 1 {
		t.Fatalf("message count = %d, want 1", msgCount)
	}
}

func TestConversationMessagingClosureBroadcastsAndChannelAuth(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)
	now := date.Now(client.Context()).UTC()

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Sanaa",
		email:       "sanaa-private@example.com",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	setWorkerOnlineDirect(t, client, &profile, -1.2921, 36.8219, now)

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Darius"
		u.Email = "darius-private@example.com"
	})
	outsider := client.Create(factories.User.State(factories.SexEnjoyer))
	suspended := client.Create(factories.User.State(factories.SexEnjoyer).State(factories.Suspended))

	// Send and accept Poke to open Conversation.
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/workers/%d/pokes", worker.ID), url.Values{"note": {"Let's connect"}}).
		AssertRedirect("/pokes")
	poke, err := model.Query[models.Poke]().WhereEq("enjoyer_id", enjoyer.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load poke: %v", err)
	}

	client.ActingAs(&worker).
		Post(fmt.Sprintf("/worker/pokes/%d/acceptance", poke.ID), nil).
		AssertOK().
		AssertInertia("Conversations/Show")

	conv, err := model.Query[models.Conversation]().WhereEq("poke_id", poke.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load conversation: %v", err)
	}

	broadcasts.AssertBroadcasted(func(e events.PokeUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == poke.ID &&
			e.Status == models.PokeAccepted &&
			e.ConversationID != nil && *e.ConversationID == conv.ID &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", worker.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", enjoyer.ID)))
	})

	// Existing open Conversation blocks a new Poke and WorkerProfile links directly to it.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/workers/%d", worker.ID)).
		AssertOK().
		AssertProp("pokeEligibility.can_poke", false).
		AssertProp("pokeEligibility.existing_conversation_id", float64(conv.ID))

	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{"note": "Another poke"}).
		AssertUnprocessable().
		AssertInvalid("poke")

	// Channel authorization checks on POST /broadcasting/auth.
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

	// Guest denied everywhere.
	denyChannel(client, fmt.Sprintf("private-users.%d", worker.ID))
	denyChannel(client, fmt.Sprintf("private-conversations.%d", conv.ID))

	// User channels: own allowed, other user denied, suspended denied.
	authChannel(client.ActingAs(&worker), fmt.Sprintf("private-users.%d", worker.ID))
	denyChannel(client.ActingAs(&worker), fmt.Sprintf("private-users.%d", enjoyer.ID))
	authChannel(client.ActingAs(&enjoyer), fmt.Sprintf("private-users.%d", enjoyer.ID))
	denyChannel(client.ActingAs(&suspended), fmt.Sprintf("private-users.%d", suspended.ID))

	// Conversation channel: both participants allowed, outsider denied.
	authChannel(client.ActingAs(&worker), fmt.Sprintf("private-conversations.%d", conv.ID))
	authChannel(client.ActingAs(&enjoyer), fmt.Sprintf("private-conversations.%d", conv.ID))
	denyChannel(client.ActingAs(&outsider), fmt.Sprintf("private-conversations.%d", conv.ID))

	// Outsider cannot view, post messages, or close Conversation.
	client.ActingAs(&outsider).Get(fmt.Sprintf("/conversations/%d", conv.ID)).AssertForbidden()
	client.ActingAs(&outsider).PostJSON(fmt.Sprintf("/conversations/%d/messages", conv.ID), map[string]any{"body": "Intruder"}).AssertForbidden()
	client.ActingAs(&outsider).PostJSON(fmt.Sprintf("/conversations/%d/close", conv.ID), nil).AssertForbidden()

	// Empty or oversized messages are rejected.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/messages", conv.ID), map[string]any{"body": "   "}).
		AssertUnprocessable().
		AssertInvalid("body")
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/messages", conv.ID), map[string]any{"body": strings.Repeat("x", 2001)}).
		AssertUnprocessable().
		AssertInvalid("body")

	// Participants exchange text messages -> broadcasts MessageSent on private-conversations.<id>.
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/conversations/%d/messages", conv.ID), url.Values{"body": {"Hi Sanaa, are you free at 8pm?"}}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.ActingAs(&worker).
		Post(fmt.Sprintf("/conversations/%d/messages", conv.ID), url.Values{"body": {"Yes! KES 4,000 for Short Time."}}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	broadcasts.AssertBroadcastedTimes[events.MessageSent](2)
	broadcasts.AssertBroadcasted(func(e events.MessageSent, b broadcasttest.Broadcast) bool {
		payload := b.Payload()
		return !b.Queued &&
			len(b.Channels) == 1 &&
			b.Channels[0] == broadcast.Private(fmt.Sprintf("conversations.%d", conv.ID)) &&
			e.SenderID == enjoyer.ID &&
			payload["sender_display_name"] == "Darius" &&
			payload["body"] == "Hi Sanaa, are you free at 8pm?"
	})

	// Both participants see conversation in index and messages in show, without private emails leaked.
	showRes := client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertPropCount("messages", 2)
	if strings.Contains(showRes.Body, "sanaa-private@example.com") || strings.Contains(showRes.Body, "-1.2921") {
		t.Fatalf("conversation show leaked private email or coordinates")
	}

	client.ActingAs(&worker).
		Get("/conversations").
		AssertOK().
		AssertInertia("Conversations/Index").
		AssertPropCount("conversations", 1)

	// Closing Conversation broadcasts ConversationClosed to conversation + both users.
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/conversations/%d/close", conv.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.Refresh(&conv)
	if conv.Status != models.ConversationClosed || conv.ClosedByID == nil || *conv.ClosedByID != worker.ID || conv.ClosedAt == nil {
		t.Fatalf("closed conv status=%q closed_by=%v closed_at=%v", conv.Status, conv.ClosedByID, conv.ClosedAt)
	}

	broadcasts.AssertBroadcasted(func(e events.ConversationClosed, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ConversationID == conv.ID &&
			e.Status == models.ConversationClosed &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", conv.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", worker.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", enjoyer.ID)))
	})

	// Closed Conversation rejects further messages.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/messages", conv.ID), map[string]any{"body": "After close"}).
		AssertUnprocessable().
		AssertInvalid("body")

	// After closing, Enjoyer can send a fresh Poke since Sex Worker is Online.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/workers/%d", worker.ID)).
		AssertOK().
		AssertProp("pokeEligibility.can_poke", true)

	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/workers/%d/pokes", worker.ID), url.Values{"note": {"Fresh poke after closing"}}).
		AssertRedirect("/pokes")

	// Blocked conversation denies private channel authorization even for participants.
	if err := model.Update(client.Context(), &conv, db.Values{
		"status": models.ConversationBlocked,
	}); err != nil {
		t.Fatalf("mark conversation blocked: %v", err)
	}
	denyChannel(client.ActingAs(&worker), fmt.Sprintf("private-conversations.%d", conv.ID))
	denyChannel(client.ActingAs(&enjoyer), fmt.Sprintf("private-conversations.%d", conv.ID))
}

func TestPokeServiceBundlesMultiServiceOrderingValidationAndImmutability(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)
	now := date.Now(client.Context()).UTC()

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Amina Bundles",
		verified:    true,
		withCover:   true,
		rates: map[string]int{
			"short-time": 3500,
			"1-hour":     5000,
			"overnight":  12000,
		},
	})
	setWorkerOnlineDirect(t, client, &profile, -1.2921, 36.8219, now)

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time: %v", err)
	}
	oneHour, err := factories.FindServiceBySlug(client.Context(), "1-hour")
	if err != nil {
		t.Fatalf("find 1-hour: %v", err)
	}
	overnight, err := factories.FindServiceBySlug(client.Context(), "overnight")
	if err != nil {
		t.Fatalf("find overnight: %v", err)
	}
	unoffered, err := factories.FindServiceBySlug(client.Context(), "companionship")
	if err != nil {
		t.Fatalf("find companionship: %v", err)
	}
	disabledOnProfile, err := factories.FindServiceBySlug(client.Context(), "massage")
	if err != nil {
		t.Fatalf("find massage: %v", err)
	}
	client.Create(factories.WorkerService.For(profile).For(disabledOnProfile), func(ws *models.WorkerService) {
		ws.RateKES = 4500
		ws.Active = false
	})
	inactiveCatalogSvc := client.Create(factories.Service.State(factories.InactiveService), func(s *models.Service) {
		s.Name = "Archived Service"
		s.Slug = "archived-service"
		s.SortOrder = 5
	})
	client.Create(factories.WorkerService.For(profile).For(inactiveCatalogSvc), func(ws *models.WorkerService) {
		ws.RateKES = 4000
		ws.Active = true
	})

	enjoyerOmitted := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "OmittedGuest"
	})
	enjoyerGeneral := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "GeneralGuest"
	})
	enjoyerMulti := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "MultiGuest"
	})

	// 1. Validation rejections on "service_ids" leave zero orphan service_bundles rows.
	invalidPayloads := []struct {
		name       string
		serviceIDs []int64
	}{
		{name: "duplicate", serviceIDs: []int64{shortTime.ID, shortTime.ID}},
		{name: "zero id", serviceIDs: []int64{0}},
		{name: "negative id", serviceIDs: []int64{-4}},
		{name: "inactive catalog service", serviceIDs: []int64{inactiveCatalogSvc.ID}},
		{name: "disabled on worker profile", serviceIDs: []int64{disabledOnProfile.ID}},
		{name: "service not offered by worker", serviceIDs: []int64{unoffered.ID}},
		{name: "mix of valid and unoffered", serviceIDs: []int64{shortTime.ID, unoffered.ID}},
	}
	for _, tc := range invalidPayloads {
		t.Run(tc.name, func(t *testing.T) {
			client.ActingAs(&enjoyerMulti).
				PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{
					"service_ids": tc.serviceIDs,
					"note":        "Invalid bundle attempt",
				}).
				AssertUnprocessable().
				AssertInvalid("service_ids")
		})
	}
	client.AssertDatabaseCount("service_bundles", 0)
	client.AssertDatabaseCount("service_bundle_items", 0)

	// 2a. General Poke with omitted service_ids creates zero service_bundles rows and broadcasts null service_bundle.
	client.ActingAs(&enjoyerOmitted).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{
			"note": "No service_ids key",
		}).
		AssertRedirect("/pokes")

	client.AssertDatabaseCount("service_bundles", 0)

	omittedPoke, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyerOmitted.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("load omitted poke: %v", err)
	}
	if omittedPoke.ServiceBundleID != nil {
		t.Fatalf("omitted poke service_bundle_id = %v, want nil", *omittedPoke.ServiceBundleID)
	}

	broadcasts.AssertBroadcasted(func(e events.PokeCreated, b broadcasttest.Broadcast) bool {
		payload := b.Payload()
		return !b.Queued &&
			e.ID == omittedPoke.ID &&
			e.ServiceBundle == nil &&
			payload["service_bundle"] == nil
	})

	// 2b. General Poke with empty service_ids creates zero service_bundles rows and broadcasts null service_bundle.
	client.ActingAs(&enjoyerGeneral).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{
			"service_ids": []int64{},
			"note":        "Just saying hi",
		}).
		AssertRedirect("/pokes")

	client.AssertDatabaseCount("service_bundles", 0)

	generalPoke, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyerGeneral.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("load general poke: %v", err)
	}
	if generalPoke.ServiceBundleID != nil {
		t.Fatalf("general poke service_bundle_id = %v, want nil", *generalPoke.ServiceBundleID)
	}

	broadcasts.AssertBroadcasted(func(e events.PokeCreated, b broadcasttest.Broadcast) bool {
		payload := b.Payload()
		return !b.Queued &&
			e.ID == generalPoke.ID &&
			e.ServiceBundle == nil &&
			payload["service_bundle"] == nil
	})

	client.ActingAs(&enjoyerGeneral).
		Get("/pokes").
		AssertOK().
		AssertInertia("Enjoyer/Pokes").
		AssertPropCount("pokes", 1).
		AssertProp("pokes.0.service_bundle", nil)

	// 3. Multi-Service Poke submitted out of sort order is persisted and returned in deterministic order
	// (sort_order ASC, name ASC, id ASC) with exact integer listed_total_kes sum.
	client.ActingAs(&enjoyerMulti).
		PostJSON(fmt.Sprintf("/workers/%d/pokes", worker.ID), map[string]any{
			"service_ids": []int64{overnight.ID, shortTime.ID, oneHour.ID},
			"note":        "Interested in a few options",
		}).
		AssertRedirect("/pokes")

	client.AssertDatabaseCount("service_bundles", 1)
	client.AssertDatabaseCount("service_bundle_items", 3)

	multiPoke, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyerMulti.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("load multi poke: %v", err)
	}
	if multiPoke.ServiceBundleID == nil {
		t.Fatalf("multi poke service_bundle_id is nil, want bundle id")
	}
	bundleID := *multiPoke.ServiceBundleID

	// Seeded sort order: short-time (10), one-hour (20), overnight (30).
	wantTotal := 3500 + 5000 + 12000
	broadcasts.AssertBroadcasted(func(e events.PokeCreated, b broadcasttest.Broadcast) bool {
		if b.Queued || e.ID != multiPoke.ID || e.ServiceBundle == nil {
			return false
		}
		sb := e.ServiceBundle
		return sb.ID == bundleID &&
			sb.ListedTotalKES == wantTotal &&
			len(sb.Items) == 3 &&
			sb.Items[0].ServiceID == shortTime.ID &&
			sb.Items[0].ServiceName == shortTime.Name &&
			sb.Items[0].ListedRateKES == 3500 &&
			sb.Items[1].ServiceID == oneHour.ID &&
			sb.Items[1].ServiceName == oneHour.Name &&
			sb.Items[1].ListedRateKES == 5000 &&
			sb.Items[2].ServiceID == overnight.ID &&
			sb.Items[2].ServiceName == overnight.Name &&
			sb.Items[2].ListedRateKES == 12000
	})

	// Accept multi-Service Poke to open a Conversation.
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/worker/pokes/%d/acceptance", multiPoke.ID), nil).
		AssertOK().
		AssertInertia("Conversations/Show")

	conv, err := model.Query[models.Conversation]().
		WhereEq("poke_id", multiPoke.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("load conversation for multi poke: %v", err)
	}

	// 4. Immutability: Worker raises short-time rate, disables one-hour on profile, and admin deactivates overnight in catalog.
	if _, err := db.Table("worker_services").
		WhereEq("sex_worker_profile_id", profile.ID).
		WhereEq("service_id", shortTime.ID).
		Update(client.Context(), db.Values{"rate_kes": 9999}); err != nil {
		t.Fatalf("update short-time rate: %v", err)
	}
	if _, err := db.Table("worker_services").
		WhereEq("sex_worker_profile_id", profile.ID).
		WhereEq("service_id", oneHour.ID).
		Update(client.Context(), db.Values{"active": false}); err != nil {
		t.Fatalf("disable one-hour worker service: %v", err)
	}
	if _, err := db.Table("services").
		WhereEq("id", overnight.ID).
		Update(client.Context(), db.Values{"active": false}); err != nil {
		t.Fatalf("deactivate overnight catalog service: %v", err)
	}

	assertBundleProps := func(res *webtest.Response, prefix string) {
		t.Helper()
		res.AssertProp(prefix+".id", float64(bundleID)).
			AssertProp(prefix+".listed_total_kes", float64(wantTotal)).
			AssertPropCount(prefix+".items", 3).
			AssertProp(prefix+".items.0.service_id", float64(shortTime.ID)).
			AssertProp(prefix+".items.0.service_name", shortTime.Name).
			AssertProp(prefix+".items.0.listed_rate_kes", float64(3500)).
			AssertProp(prefix+".items.1.service_id", float64(oneHour.ID)).
			AssertProp(prefix+".items.1.service_name", oneHour.Name).
			AssertProp(prefix+".items.1.listed_rate_kes", float64(5000)).
			AssertProp(prefix+".items.2.service_id", float64(overnight.ID)).
			AssertProp(prefix+".items.2.service_name", overnight.Name).
			AssertProp(prefix+".items.2.listed_rate_kes", float64(12000))
	}

	// Sent Pokes (Enjoyer/Pokes) still reflects original snapshotted rates and services.
	sentRes := client.ActingAs(&enjoyerMulti).
		Get("/pokes").
		AssertOK().
		AssertInertia("Enjoyer/Pokes").
		AssertPropCount("pokes", 1)
	assertBundleProps(sentRes, "pokes.0.service_bundle")

	// Incoming Pokes (Worker/Pokes) still reflects original snapshotted rates (latest first: multiPoke is index 0, generalPoke is 1, omittedPoke is 2).
	incomingRes := client.ActingAs(&worker).
		Get("/worker/pokes").
		AssertOK().
		AssertInertia("Worker/Pokes").
		AssertPropCount("pokes", 3).
		AssertProp("pokes.1.service_bundle", nil).
		AssertProp("pokes.2.service_bundle", nil)
	assertBundleProps(incomingRes, "pokes.0.service_bundle")

	// Conversation List (Conversations/Index) still reflects original snapshotted bundle.
	convListRes := client.ActingAs(&enjoyerMulti).
		Get("/conversations").
		AssertOK().
		AssertInertia("Conversations/Index").
		AssertPropCount("conversations", 1)
	assertBundleProps(convListRes, "conversations.0.service_bundle")

	// Conversation Show header (Conversations/Show) still reflects original snapshotted bundle.
	convShowRes := client.ActingAs(&worker).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show")
	assertBundleProps(convShowRes, "conversation.poke.service_bundle")
}

func TestWorkerDashboardPendingPokesFilteringOrderingCapHydrationAndPrivacy(t *testing.T) {
	client := tests.New(t)
	now := date.Now(client.Context()).UTC()

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Zuri Dashboard",
		email:       "zuri-dashboard-secret@example.com",
		verified:    true,
		withCover:   true,
		rates: map[string]int{
			"short-time": 3500,
			"1-hour":     5000,
		},
	})
	setWorkerOnlineDirect(t, client, &profile, -1.2921, 36.8219, now)

	otherWorker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Other Worker",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3000},
	})

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}
	oneHour, err := factories.FindServiceBySlug(client.Context(), "1-hour")
	if err != nil {
		t.Fatalf("find 1-hour service: %v", err)
	}

	newestDOB := time.Date(1994, 6, 15, 0, 0, 0, 0, time.UTC)
	otherDOB := time.Date(1992, 3, 21, 0, 0, 0, 0, time.UTC)

	setPokeCreatedAt := func(pokeID int64, createdAt time.Time) {
		t.Helper()
		if _, err := db.Table("pokes").
			WhereEq("id", pokeID).
			Update(client.Context(), db.Values{"created_at": createdAt}); err != nil {
			t.Fatalf("set poke %d created_at: %v", pokeID, err)
		}
	}

	// Create 7 unattended pending non-expired Pokes with strictly increasing CreatedAt timestamps.
	pendingPokes := make([]models.Poke, 0, 7)
	pendingEnjoyers := make([]models.User, 0, 7)
	var newestBundle models.ServiceBundle

	for i := range 7 {
		dob := otherDOB
		displayName := fmt.Sprintf("Enjoyer %d", i)
		if i == 6 {
			dob = newestDOB
			displayName = "Kwame"
		}

		enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
			u.Name = fmt.Sprintf("Private Legal Enjoyer %d", i)
			u.DisplayName = displayName
			u.Email = fmt.Sprintf("enjoyer-dashboard-private-%d@example.com", i)
			u.DateOfBirth = &dob
		})
		pendingEnjoyers = append(pendingEnjoyers, enjoyer)

		pokeFactory := factories.Poke.For(enjoyer, "enjoyer").For(worker, "worker")
		note := fmt.Sprintf("Pending note %d", i)

		if i == 6 {
			// Seed historical Link-Up stats (2 completed, 1 en-route cancellation) and Rating aggregates (avg 4.5, count 2).
			otherBundle := client.Create(factories.ServiceBundleFor(otherWorker, models.ServiceBundleItem{
				ServiceID:     shortTime.ID,
				ListedRateKES: 3000,
			}))
			histConv := client.Create(factories.Conversation.For(otherWorker, "worker").For(enjoyer, "enjoyer").State(factories.ClosedConversation))

			completed1 := client.Create(
				factories.LinkUp.For(histConv).For(enjoyer, "proposer").For(otherWorker, "worker").For(enjoyer, "enjoyer").For(otherBundle).State(factories.CompletedLinkUp),
			)
			completed2 := client.Create(
				factories.LinkUp.For(histConv).For(enjoyer, "proposer").For(otherWorker, "worker").For(enjoyer, "enjoyer").For(otherBundle).State(factories.CompletedLinkUp),
			)
			client.Create(
				factories.LinkUp.For(histConv).For(enjoyer, "proposer").For(otherWorker, "worker").For(enjoyer, "enjoyer").For(otherBundle).State(factories.CancelledLinkUp),
				func(l *models.LinkUp) {
					l.CancelledWhileEnRoute = true
					cancelledBy := enjoyer.ID
					l.CancelledByID = &cancelledBy
				},
			)
			client.Create(factories.Rating.For(completed1).For(otherWorker, "rater").For(enjoyer, "ratee"), func(r *models.Rating) {
				r.Score = 5
			})
			client.Create(factories.Rating.For(completed2).For(otherWorker, "rater").For(enjoyer, "ratee"), func(r *models.Rating) {
				r.Score = 4
			})

			newestBundle = client.Create(factories.ServiceBundleFor(
				worker,
				models.ServiceBundleItem{ServiceID: shortTime.ID, ListedRateKES: 3500},
				models.ServiceBundleItem{ServiceID: oneHour.ID, ListedRateKES: 5000},
			))
			pokeFactory = pokeFactory.State(factories.WithServiceBundle(newestBundle))
			note = "Looking forward to meeting"
		}

		poke := client.Create(pokeFactory, func(p *models.Poke) {
			p.Status = models.PokePending
			p.Note = note
			p.ExpiresAt = now.Add(25 * time.Minute)
		})
		setPokeCreatedAt(poke.ID, now.Add(-time.Duration(10-i)*time.Minute))
		pendingPokes = append(pendingPokes, poke)
	}

	// Create excluded Pokes with NEWER CreatedAt timestamps than the 7 valid ones so any missing filter would surface them.
	excludedCreatedAt := now.Add(-30 * time.Second)
	createExcludedEnjoyer := func(suffix string) models.User {
		t.Helper()
		return client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
			u.Name = "Excluded Legal " + suffix
			u.DisplayName = "Excluded " + suffix
			u.Email = fmt.Sprintf("excluded-%s@example.com", suffix)
		})
	}

	acceptedEnjoyer := createExcludedEnjoyer("accepted")
	acceptedPoke := client.Create(factories.Poke.For(acceptedEnjoyer, "enjoyer").For(worker, "worker").State(factories.AcceptedPoke), func(p *models.Poke) {
		p.ExpiresAt = now.Add(25 * time.Minute)
	})
	setPokeCreatedAt(acceptedPoke.ID, excludedCreatedAt)

	declinedEnjoyer := createExcludedEnjoyer("declined")
	declinedPoke := client.Create(factories.Poke.For(declinedEnjoyer, "enjoyer").For(worker, "worker").State(factories.DeclinedPoke), func(p *models.Poke) {
		p.ExpiresAt = now.Add(25 * time.Minute)
	})
	setPokeCreatedAt(declinedPoke.ID, excludedCreatedAt)

	withdrawnEnjoyer := createExcludedEnjoyer("withdrawn")
	withdrawnAt := now.Add(-15 * time.Second)
	withdrawnPoke := client.Create(factories.Poke.For(withdrawnEnjoyer, "enjoyer").For(worker, "worker"), func(p *models.Poke) {
		p.Status = models.PokeWithdrawn
		p.RespondedAt = &withdrawnAt
		p.ExpiresAt = now.Add(25 * time.Minute)
	})
	setPokeCreatedAt(withdrawnPoke.ID, excludedCreatedAt)

	// Expired pending Poke (still status='pending' in DB, expires_at in the past).
	expiredEnjoyer := createExcludedEnjoyer("expired")
	expiredPendingPoke := client.Create(factories.Poke.For(expiredEnjoyer, "enjoyer").For(worker, "worker"), func(p *models.Poke) {
		p.Status = models.PokePending
		p.ExpiresAt = now.Add(-time.Minute)
	})
	setPokeCreatedAt(expiredPendingPoke.ID, excludedCreatedAt)

	// Pending Pokes with mutual blocks in both directions (worker blocked enjoyer, enjoyer blocked worker).
	blockedByWorkerEnjoyer := createExcludedEnjoyer("blocked-by-worker")
	blockedByWorkerPoke := client.Create(factories.Poke.For(blockedByWorkerEnjoyer, "enjoyer").For(worker, "worker"), func(p *models.Poke) {
		p.Status = models.PokePending
		p.ExpiresAt = now.Add(25 * time.Minute)
	})
	setPokeCreatedAt(blockedByWorkerPoke.ID, excludedCreatedAt)
	client.Create(factories.Block.For(worker, "blocker").For(blockedByWorkerEnjoyer, "blocked"))

	blockedWorkerEnjoyer := createExcludedEnjoyer("blocked-worker")
	blockedWorkerPoke := client.Create(factories.Poke.For(blockedWorkerEnjoyer, "enjoyer").For(worker, "worker"), func(p *models.Poke) {
		p.Status = models.PokePending
		p.ExpiresAt = now.Add(25 * time.Minute)
	})
	setPokeCreatedAt(blockedWorkerPoke.ID, excludedCreatedAt)
	client.Create(factories.Block.For(blockedWorkerEnjoyer, "blocker").For(worker, "blocked"))

	res := client.ActingAs(&worker).
		Get("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertPropCount("pendingPokes", actions.DashboardRecentPokesLimit).
		AssertProp("pendingPokesCount", 7)

	// Strictly the 5 newest unattended pending Pokes in newest-first order.
	wantIDs := []int64{
		pendingPokes[6].ID,
		pendingPokes[5].ID,
		pendingPokes[4].ID,
		pendingPokes[3].ID,
		pendingPokes[2].ID,
	}
	for idx, wantID := range wantIDs {
		res.AssertProp(fmt.Sprintf("pendingPokes.%d.id", idx), float64(wantID))
	}

	// Verify hydrated fields on the newest Poke (with ServiceBundle, rating aggregates, and Link-Up stats).
	res.AssertProp("pendingPokes.0.enjoyer_id", float64(pendingEnjoyers[6].ID)).
		AssertProp("pendingPokes.0.display_name", "Kwame").
		AssertProp("pendingPokes.0.age", models.AgeAt(newestDOB, now)).
		AssertProp("pendingPokes.0.rating_average", 4.5).
		AssertProp("pendingPokes.0.rating_count", 2).
		AssertProp("pendingPokes.0.completed_link_ups_count", 2).
		AssertProp("pendingPokes.0.en_route_cancellations_count", 1).
		AssertProp("pendingPokes.0.note", "Looking forward to meeting").
		AssertProp("pendingPokes.0.status", string(models.PokePending)).
		AssertProp("pendingPokes.0.service_bundle.id", float64(newestBundle.ID)).
		AssertProp("pendingPokes.0.service_bundle.listed_total_kes", float64(8500)).
		AssertPropCount("pendingPokes.0.service_bundle.items", 2).
		AssertProp("pendingPokes.0.service_bundle.items.0.service_id", float64(shortTime.ID)).
		AssertProp("pendingPokes.0.service_bundle.items.0.service_name", shortTime.Name).
		AssertProp("pendingPokes.0.service_bundle.items.0.listed_rate_kes", float64(3500)).
		AssertProp("pendingPokes.0.service_bundle.items.1.service_id", float64(oneHour.ID)).
		AssertProp("pendingPokes.0.service_bundle.items.1.service_name", oneHour.Name).
		AssertProp("pendingPokes.0.service_bundle.items.1.listed_rate_kes", float64(5000)).
		AssertPropMissing("pendingPokes.0.email").
		AssertPropMissing("pendingPokes.0.name").
		AssertPropMissing("pendingPokes.0.date_of_birth")

	// Verify defaults on a pending Poke without a bundle or prior ratings/link-ups.
	res.AssertProp("pendingPokes.1.enjoyer_id", float64(pendingEnjoyers[5].ID)).
		AssertProp("pendingPokes.1.display_name", "Enjoyer 5").
		AssertProp("pendingPokes.1.rating_average", nil).
		AssertProp("pendingPokes.1.rating_count", 0).
		AssertProp("pendingPokes.1.completed_link_ups_count", 0).
		AssertProp("pendingPokes.1.en_route_cancellations_count", 0).
		AssertProp("pendingPokes.1.service_bundle", nil)

	// Privacy invariant (ADR-0003): no private enjoyer PII, DOBs, or worker GPS coordinates in raw response.
	forbiddenSubstrings := []string{
		"Private Legal Enjoyer",
		"Excluded Legal",
		"Excluded accepted",
		"Excluded declined",
		"Excluded withdrawn",
		"Excluded expired",
		"Excluded blocked-by-worker",
		"Excluded blocked-worker",
		"enjoyer-dashboard-private-",
		"excluded-",
		"zuri-dashboard-secret@example.com",
		"1994-06-15",
		"1992-03-21",
		"presence_lat",
		"presence_lng",
		"-1.2921",
		"36.8219",
	}
	for _, secret := range forbiddenSubstrings {
		if strings.Contains(res.Body, secret) {
			t.Fatalf("GET /worker response leaked forbidden value %q", secret)
		}
	}
}

func TestWorkerDashboardDeclinePokeRedirectsBackAndUpdatesPendingPokes(t *testing.T) {
	client := tests.New(t)
	now := date.Now(client.Context()).UTC()

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Nia Dashboard",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	setWorkerOnlineDirect(t, client, &profile, -1.2921, 36.8219, now)

	// Seed 6 unattended pending Pokes so declining the newest backfills the 6th into the 5 displayed items.
	pendingPokes := make([]models.Poke, 0, 6)
	for i := range 6 {
		enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
			u.DisplayName = fmt.Sprintf("Guest %d", i)
		})
		poke := client.Create(factories.Poke.For(enjoyer, "enjoyer").For(worker, "worker"), func(p *models.Poke) {
			p.Status = models.PokePending
			p.ExpiresAt = now.Add(25 * time.Minute)
		})
		if _, err := db.Table("pokes").
			WhereEq("id", poke.ID).
			Update(client.Context(), db.Values{"created_at": now.Add(-time.Duration(10-i) * time.Minute)}); err != nil {
			t.Fatalf("set poke %d created_at: %v", poke.ID, err)
		}
		pendingPokes = append(pendingPokes, poke)
	}

	// Confirm initial dashboard state: 5 newest displayed out of 6 total (pendingPokes[0] is outside top 5).
	initialRes := client.ActingAs(&worker).
		Get("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertPropCount("pendingPokes", actions.DashboardRecentPokesLimit).
		AssertProp("pendingPokesCount", 6)
	for idx, wantID := range []int64{pendingPokes[5].ID, pendingPokes[4].ID, pendingPokes[3].ID, pendingPokes[2].ID, pendingPokes[1].ID} {
		initialRes.AssertProp(fmt.Sprintf("pendingPokes.%d.id", idx), float64(wantID))
	}

	// Declining from /worker redirects back to /worker with flash status "Poke declined.".
	client.ActingAs(&worker).
		WithHeader("Referer", "http://example.test/worker").
		Post(fmt.Sprintf("/worker/pokes/%d/decline", pendingPokes[5].ID), nil).
		AssertRedirect("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertProp("flash.status", "Poke declined.")

	declined := pendingPokes[5]
	client.Refresh(&declined)
	if declined.Status != models.PokeDeclined || declined.RespondedAt == nil {
		t.Fatalf("declined poke status=%q responded_at=%v, want declined with responded_at", declined.Status, declined.RespondedAt)
	}

	// Follow-up GET /worker shows pendingPokesCount decremented to 5, declined Poke removed, and oldest Poke backfilled.
	afterRes := client.ActingAs(&worker).
		Get("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertPropCount("pendingPokes", actions.DashboardRecentPokesLimit).
		AssertProp("pendingPokesCount", 5)

	wantAfterIDs := []int64{
		pendingPokes[4].ID,
		pendingPokes[3].ID,
		pendingPokes[2].ID,
		pendingPokes[1].ID,
		pendingPokes[0].ID,
	}
	for idx, wantID := range wantAfterIDs {
		afterRes.AssertProp(fmt.Sprintf("pendingPokes.%d.id", idx), float64(wantID))
	}
}
