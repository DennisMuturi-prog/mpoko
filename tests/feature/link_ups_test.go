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

	"app/actions"
	"app/database/factories"
	"app/events"
	"app/jobs"
	"app/models"
)

func openConversationFixture(
	t *testing.T,
	client *laraveltest.Client,
	worker models.User,
	enjoyer models.User,
	serviceID *int64,
) models.Conversation {
	t.Helper()

	var bundleID *int64
	if serviceID != nil {
		bundle, _, err := actions.CreateServiceBundle(client.Context(), worker.ID, []int64{*serviceID})
		if err != nil {
			b := client.Create(factories.ServiceBundle.For(worker, "worker"), func(sb *models.ServiceBundle) {
				sb.ListedTotalKES = 0
			})
			client.Create(factories.ServiceBundleItem.For(b), func(item *models.ServiceBundleItem) {
				item.ServiceID = *serviceID
				item.ListedRateKES = 0
			})
			bundle = b
		}
		id := bundle.ID
		bundleID = &id
	}

	poke := client.Create(
		factories.Poke.For(enjoyer, "enjoyer").For(worker, "worker").State(factories.AcceptedPoke),
		func(p *models.Poke) {
			p.ServiceBundleID = bundleID
		},
	)

	return client.Create(
		factories.Conversation.For(poke).For(worker, "worker").For(enjoyer, "enjoyer"),
	)
}

func TestLinkUpProposalsCounterProposalsDeclineWithdrawAndAuthorization(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)

	worker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Nia",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000, "overnight": 15000},
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Tarek"
	})
	outsider := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Outsider"
	})

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}
	overnight, err := factories.FindServiceBySlug(client.Context(), "overnight")
	if err != nil {
		t.Fatalf("find overnight service: %v", err)
	}
	inactiveSvc := client.Create(factories.Service.State(factories.InactiveService))

	conv := openConversationFixture(t, client, worker, enjoyer, &shortTime.ID)

	// Unauthenticated requests redirect to /login.
	client.Post(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), url.Values{
		"service_ids[]":   {fmt.Sprint(shortTime.ID)},
		"agreed_rate_kes": {"4000"},
	}).AssertRedirect("/login")

	// Non-participant cannot propose in someone else's Conversation.
	client.ActingAs(&outsider).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"service_ids":     []int64{shortTime.ID},
			"agreed_rate_kes": 4000,
		}).
		AssertForbidden()

	// Validation: inactive service, non-positive rate, >500-rune note rejected.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"service_ids":     []int64{inactiveSvc.ID},
			"agreed_rate_kes": 4000,
		}).
		AssertUnprocessable().
		AssertInvalid("service_ids")

	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"service_ids":     []int64{shortTime.ID},
			"agreed_rate_kes": 0,
		}).
		AssertUnprocessable().
		AssertInvalid("agreed_rate_kes")

	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"service_ids":     []int64{shortTime.ID},
			"agreed_rate_kes": 4000,
			"meeting_note":    strings.Repeat("x", 501),
		}).
		AssertUnprocessable().
		AssertInvalid("meeting_note")

	// Sex Enjoyer proposes a Link-Up with exact 500 UTF-8 runes.
	exactNote := strings.Repeat("é", 500)
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"4000"},
			"meeting_note":    {exactNote},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	firstProposal, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv.ID).
		OrderByDesc("id").
		First(client.Context())
	if err != nil {
		t.Fatalf("load first proposal: %v", err)
	}
	if firstProposal.Status != models.LinkUpProposed || firstProposal.ProposerID != enjoyer.ID || firstProposal.AgreedRateKES != 4000 {
		t.Fatalf("unexpected first proposal: %+v", firstProposal)
	}

	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		payload := b.Payload()
		return !b.Queued &&
			e.ID == firstProposal.ID &&
			e.Status == models.LinkUpProposed &&
			e.ServiceBundle.ID == firstProposal.ServiceBundleID &&
			e.ServiceBundle.ListedTotalKES == 4000 &&
			len(e.ServiceBundle.Items) == 1 &&
			e.ServiceBundle.Items[0].ServiceID == shortTime.ID &&
			e.ServiceBundle.Items[0].ServiceName == shortTime.Name &&
			e.ServiceBundle.Items[0].ListedRateKES == 4000 &&
			e.AgreedRateKES == 4000 &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", conv.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", worker.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", enjoyer.ID))) &&
			payload["live_lat"] == nil &&
			payload["live_lng"] == nil &&
			payload["fallback_pin_lat"] == nil &&
			payload["fallback_pin_lng"] == nil
	})

	// Authorization boundaries on proposed Link-Up:
	// Proposer cannot confirm or decline their own proposal.
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/confirmation", firstProposal.ID), nil).
		AssertForbidden()
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/decline", firstProposal.ID), nil).
		AssertForbidden()
	// Recipient (non-proposer) cannot withdraw.
	client.ActingAs(&worker).
		Delete(fmt.Sprintf("/link-ups/%d", firstProposal.ID)).
		AssertForbidden()
	// Outsider cannot confirm, decline, or withdraw.
	client.ActingAs(&outsider).
		Post(fmt.Sprintf("/link-ups/%d/confirmation", firstProposal.ID), nil).
		AssertForbidden()
	client.ActingAs(&outsider).
		Post(fmt.Sprintf("/link-ups/%d/decline", firstProposal.ID), nil).
		AssertForbidden()
	client.ActingAs(&outsider).
		Delete(fmt.Sprintf("/link-ups/%d", firstProposal.ID)).
		AssertForbidden()

	// Counter-proposal by Sex Worker atomically withdraws firstProposal and inserts the new proposal.
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(overnight.ID)},
			"agreed_rate_kes": {"14000"},
			"meeting_note":    {"Can do overnight for 14k"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.Refresh(&firstProposal)
	if firstProposal.Status != models.LinkUpWithdrawn {
		t.Fatalf("first proposal status = %q, want withdrawn after counter-proposal", firstProposal.Status)
	}

	secondProposal, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv.ID).
		WhereEq("status", models.LinkUpProposed).
		First(client.Context())
	if err != nil {
		t.Fatalf("load counter-proposal: %v", err)
	}
	if secondProposal.ProposerID != worker.ID || secondProposal.ServiceBundleID == firstProposal.ServiceBundleID || secondProposal.AgreedRateKES != 14000 {
		t.Fatalf("unexpected counter-proposal: %+v", secondProposal)
	}

	// Both the auto-withdrawn proposal and new counter-proposal broadcast with their own Service Bundles.
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == firstProposal.ID &&
			e.Status == models.LinkUpWithdrawn &&
			e.ServiceBundle.ID == firstProposal.ServiceBundleID &&
			len(e.ServiceBundle.Items) == 1 &&
			e.ServiceBundle.Items[0].ServiceID == shortTime.ID &&
			e.AgreedRateKES == 4000
	})
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == secondProposal.ID &&
			e.Status == models.LinkUpProposed &&
			e.ServiceBundle.ID == secondProposal.ServiceBundleID &&
			e.ServiceBundle.ListedTotalKES == 15000 &&
			len(e.ServiceBundle.Items) == 1 &&
			e.ServiceBundle.Items[0].ServiceID == overnight.ID &&
			e.AgreedRateKES == 14000
	})

	// Sex Enjoyer declines the counter-proposal.
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/decline", secondProposal.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.Refresh(&secondProposal)
	if secondProposal.Status != models.LinkUpDeclined {
		t.Fatalf("second proposal status = %q, want declined", secondProposal.Status)
	}

	// Sex Enjoyer proposes again, then withdraws their own proposal.
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"4500"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	thirdProposal, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv.ID).
		WhereEq("status", models.LinkUpProposed).
		First(client.Context())
	if err != nil {
		t.Fatalf("load third proposal: %v", err)
	}

	client.ActingAs(&enjoyer).
		Delete(fmt.Sprintf("/link-ups/%d", thirdProposal.ID)).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.Refresh(&thirdProposal)
	if thirdProposal.Status != models.LinkUpWithdrawn {
		t.Fatalf("third proposal status = %q, want withdrawn", thirdProposal.Status)
	}

	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == thirdProposal.ID &&
			e.Status == models.LinkUpWithdrawn &&
			e.ServiceBundle.ID == thirdProposal.ServiceBundleID &&
			e.AgreedRateKES == 4500
	})

	// Propose once more, then close Conversation -> proposed Link-Up is atomically withdrawn.
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"4200"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	fourthProposal, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv.ID).
		WhereEq("status", models.LinkUpProposed).
		First(client.Context())
	if err != nil {
		t.Fatalf("load fourth proposal: %v", err)
	}

	client.ActingAs(&worker).
		Post(fmt.Sprintf("/conversations/%d/close", conv.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.Refresh(&fourthProposal)
	if fourthProposal.Status != models.LinkUpWithdrawn {
		t.Fatalf("fourth proposal status = %q, want withdrawn when conversation closes", fourthProposal.Status)
	}

	// Proposing in a closed Conversation is rejected.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"service_ids":     []int64{shortTime.ID},
			"agreed_rate_kes": 4200,
		}).
		AssertUnprocessable().
		AssertInvalid("link_up")
}

func TestLinkUpConfirmationConcurrencyBusySideEffectsAndPokeExpiryWithoutCooldown(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)
	now := date.Now(client.Context()).UTC()

	workerA, profileA := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Zuri A",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	workerB, profileB := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Lina B",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	setWorkerOnlineDirect(t, client, &profileA, -1.2921, 36.8219, now)
	// Intentionally leave workerB Offline to prove confirming works even from Offline!

	enjoyer1 := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Enjoyer One"
	})
	enjoyer2 := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Enjoyer Two"
	})
	enjoyer3 := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Enjoyer Three"
	})

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	// Open conversations:
	// - convA1: workerA <-> enjoyer1 (has a stale grace_closes_at to verify confirmation clears it)
	// - convA2: workerA <-> enjoyer2 (for testing worker concurrency lock)
	// - convB1: workerB <-> enjoyer1 (for testing enjoyer concurrency lock)
	convA1 := openConversationFixture(t, client, workerA, enjoyer1, &shortTime.ID)
	priorGrace := now.Add(12 * time.Hour)
	if err := model.Update(client.Context(), &convA1, db.Values{
		"grace_closes_at": &priorGrace,
	}); err != nil {
		t.Fatalf("set prior grace_closes_at: %v", err)
	}
	convA2 := openConversationFixture(t, client, workerA, enjoyer2, &shortTime.ID)
	convB1 := openConversationFixture(t, client, workerB, enjoyer1, &shortTime.ID)

	// Enjoyer3 sends a pending Poke to workerA while workerA is Online.
	client.ActingAs(&enjoyer3).
		Post(fmt.Sprintf("/workers/%d/pokes", workerA.ID), url.Values{
			"service_ids[]": {fmt.Sprint(shortTime.ID)},
			"note":          {"Are you free now?"},
		}).
		AssertRedirect("/pokes")

	pendingPoke, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyer3.ID).
		WhereEq("worker_id", workerA.ID).
		First(client.Context())
	if err != nil {
		t.Fatalf("load pending poke: %v", err)
	}

	// Propose in all three conversations.
	client.ActingAs(&enjoyer1).
		Post(fmt.Sprintf("/conversations/%d/link-ups", convA1.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"3500"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", convA1.ID))

	client.ActingAs(&enjoyer2).
		Post(fmt.Sprintf("/conversations/%d/link-ups", convA2.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"3500"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", convA2.ID))

	client.ActingAs(&enjoyer1).
		Post(fmt.Sprintf("/conversations/%d/link-ups", convB1.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"4000"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", convB1.ID))

	linkUpA1, err := model.Query[models.LinkUp]().WhereEq("conversation_id", convA1.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load linkUpA1: %v", err)
	}
	linkUpA2, err := model.Query[models.LinkUp]().WhereEq("conversation_id", convA2.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load linkUpA2: %v", err)
	}
	linkUpB1, err := model.Query[models.LinkUp]().WhereEq("conversation_id", convB1.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load linkUpB1: %v", err)
	}

	// WorkerA confirms linkUpA1!
	client.ActingAs(&workerA).
		Post(fmt.Sprintf("/link-ups/%d/confirmation", linkUpA1.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", convA1.ID))

	client.Refresh(&linkUpA1)
	client.Refresh(&profileA)
	client.Refresh(&convA1)
	client.Refresh(&pendingPoke)

	if linkUpA1.Status != models.LinkUpConfirmed || linkUpA1.ConfirmedAt == nil {
		t.Fatalf("linkUpA1 not confirmed: %+v", linkUpA1)
	}
	if profileA.Availability != models.AvailabilityBusy {
		t.Fatalf("workerA availability = %q, want busy", profileA.Availability)
	}
	if profileA.PresenceLat != nil || profileA.PresenceLng != nil || profileA.LastSeenAt != nil {
		t.Fatalf("expected workerA presence coords and last_seen_at cleared on Busy, got lat=%v lng=%v seen=%v",
			profileA.PresenceLat, profileA.PresenceLng, profileA.LastSeenAt)
	}
	if convA1.GraceClosesAt != nil {
		t.Fatalf("expected convA1.grace_closes_at cleared on confirmation, got %v", convA1.GraceClosesAt)
	}
	if pendingPoke.Status != models.PokeExpired || pendingPoke.RespondedAt == nil {
		t.Fatalf("expected enjoyer3's pending poke expired, got status=%q responded_at=%v", pendingPoke.Status, pendingPoke.RespondedAt)
	}

	// Broadcast assertions: LinkUpUpdated + PokeUpdated(expired).
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == linkUpA1.ID &&
			e.Status == models.LinkUpConfirmed &&
			e.ServiceBundle.ID == linkUpA1.ServiceBundleID &&
			e.ServiceBundle.ListedTotalKES == 3500 &&
			len(e.ServiceBundle.Items) == 1 &&
			e.ServiceBundle.Items[0].ServiceID == shortTime.ID &&
			e.AgreedRateKES == 3500 &&
			e.WorkerAvailability == models.AvailabilityBusy &&
			e.ConversationGraceClosesAt == nil
	})
	broadcasts.AssertBroadcasted(func(e events.PokeUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == pendingPoke.ID &&
			e.Status == models.PokeExpired &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", workerA.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", enjoyer3.ID)))
	})

	// WorkerA is hidden from Scan while Busy.
	client.ActingAs(&enjoyer3).
		Get("/scan?lat=-1.2921&lng=36.8219&radius_km=10").
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertPropCount("results", 0)

	// WorkerA manual availability toggle is locked while Busy, and Worker Dashboard links to convA1.
	client.ActingAs(&workerA).
		PutJSON("/worker/availability", map[string]any{"availability": "offline"}).
		AssertUnprocessable().
		AssertInvalid("availability")

	client.ActingAs(&workerA).
		Get("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertProp("profile.availability", "busy").
		AssertProp("activeLinkUpConversationId", float64(convA1.ID))

	// Concurrency guard 1: WorkerA cannot confirm linkUpA2 while already in active linkUpA1.
	client.ActingAs(&workerA).
		PostJSON(fmt.Sprintf("/link-ups/%d/confirmation", linkUpA2.ID), nil).
		AssertUnprocessable().
		AssertInvalid("link_up")

	// Concurrency guard 2: WorkerB cannot confirm linkUpB1 because enjoyer1 is already in active linkUpA1.
	client.ActingAs(&workerB).
		PostJSON(fmt.Sprintf("/link-ups/%d/confirmation", linkUpB1.ID), nil).
		AssertUnprocessable().
		AssertInvalid("link_up")

	// Finish linkUpA1 (cancel) so workerA returns Offline, then workerA goes Online again.
	// Prove enjoyer3 can IMMEDIATELY poke workerA again (no 24h decline cooldown!).
	client.ActingAs(&workerA).
		Post(fmt.Sprintf("/link-ups/%d/cancellation", linkUpA1.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", convA1.ID))

	client.Refresh(&profileA)
	if profileA.Availability != models.AvailabilityOffline {
		t.Fatalf("workerA availability = %q after cancel, want offline", profileA.Availability)
	}

	setWorkerOnlineDirect(t, client, &profileA, -1.2921, 36.8219, date.Now(client.Context()).UTC())
	client.ActingAs(&enjoyer3).
		Get(fmt.Sprintf("/workers/%d", workerA.ID)).
		AssertOK().
		AssertProp("pokeEligibility.can_poke", true)

	client.ActingAs(&enjoyer3).
		Post(fmt.Sprintf("/workers/%d/pokes", workerA.ID), url.Values{
			"service_ids[]": {fmt.Sprint(shortTime.ID)},
			"note":          {"Poking again after you finished!"},
		}).
		AssertRedirect("/pokes")

	// Prove confirming a Link-Up also transitions an OFFLINE Sex Worker (workerB) to Busy!
	client.Refresh(&profileB)
	if profileB.Availability != models.AvailabilityOffline {
		t.Fatalf("expected workerB to start offline, got %q", profileB.Availability)
	}

	client.ActingAs(&workerB).
		Post(fmt.Sprintf("/link-ups/%d/confirmation", linkUpB1.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", convB1.ID))

	client.Refresh(&profileB)
	if profileB.Availability != models.AvailabilityBusy {
		t.Fatalf("workerB availability = %q after confirming from offline, want busy", profileB.Availability)
	}
}

func TestLinkUpFullLifecycleInvalidTransitionsCloseGuardAndCancellationMetrics(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)
	now := date.Now(client.Context()).UTC()

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Amina",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 5000},
	})
	setWorkerOnlineDirect(t, client, &profile, -1.2921, 36.8219, now)

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "David"
	})

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	// --- Scenario 1: Happy path Proposed -> Confirmed -> En Route -> Arrived -> Completed ---
	conv1 := openConversationFixture(t, client, worker, enjoyer, &shortTime.ID)

	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv1.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"5000"},
			"meeting_note":    {"Apt 4B, ring bell"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	linkUp1, err := model.Query[models.LinkUp]().WhereEq("conversation_id", conv1.ID).First(client.Context())
	if err != nil {
		t.Fatalf("load linkUp1: %v", err)
	}

	// Invalid jump: Proposed -> En Route rejected.
	client.ActingAs(&worker).
		PostJSON(fmt.Sprintf("/link-ups/%d/en-route", linkUp1.ID), nil).
		AssertUnprocessable().
		AssertInvalid("link_up")

	// Confirm by Sex Worker.
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/confirmation", linkUp1.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	// Conversations/Show reflects active Link-Up and blocks closing Conversation.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/conversations/%d", conv1.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("hasActiveLinkUp", true).
		AssertProp("activeOrLatestLinkUp.status", "confirmed")

	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/close", conv1.ID), nil).
		AssertUnprocessable().
		AssertInvalid("conversation")

	// Cannot propose a second Link-Up while an active Link-Up exists in the Conversation.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv1.ID), map[string]any{
			"service_ids":     []int64{shortTime.ID},
			"agreed_rate_kes": 6000,
		}).
		AssertUnprocessable().
		AssertInvalid("link_up")

	// Role guard: Sex Enjoyer CANNOT mark Confirmed -> En Route (403).
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/en-route", linkUp1.ID), nil).
		AssertForbidden()

	// Invalid jumps from Confirmed: -> Arrived and -> Completed rejected.
	client.ActingAs(&worker).
		PostJSON(fmt.Sprintf("/link-ups/%d/arrival", linkUp1.ID), nil).
		AssertUnprocessable().
		AssertInvalid("link_up")
	client.ActingAs(&worker).
		PostJSON(fmt.Sprintf("/link-ups/%d/completion", linkUp1.ID), nil).
		AssertUnprocessable().
		AssertInvalid("link_up")

	// Cannot mark En Route until Sex Enjoyer shares live location or drops a static pin.
	client.ActingAs(&worker).
		PostJSON(fmt.Sprintf("/link-ups/%d/en-route", linkUp1.ID), nil).
		AssertUnprocessable().
		AssertInvalid("link_up")

	// Sex Enjoyer shares live location, then Sex Worker marks En Route.
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp1.ID), map[string]any{
			"lat": -1.2855,
			"lng": 36.8172,
		}).
		AssertOK()
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp1.ID), map[string]any{
			"lat": -1.2855,
			"lng": 36.8172,
		}).
		AssertOK()

	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/en-route", linkUp1.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	client.Refresh(&linkUp1)
	if linkUp1.Status != models.LinkUpEnRoute || linkUp1.EnRouteAt == nil {
		t.Fatalf("expected linkUp1 en_route, got %+v", linkUp1)
	}
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == linkUp1.ID &&
			e.Status == models.LinkUpEnRoute &&
			e.ServiceBundle.ID == linkUp1.ServiceBundleID &&
			e.ServiceBundle.ListedTotalKES == 5000 &&
			e.AgreedRateKES == 5000
	})

	// Sex Enjoyer marks Arrived -> clears all ephemeral location fields!
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/arrival", linkUp1.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	client.Refresh(&linkUp1)
	if linkUp1.Status != models.LinkUpArrived || linkUp1.ArrivedAt == nil {
		t.Fatalf("expected linkUp1 arrived, got %+v", linkUp1)
	}
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == linkUp1.ID &&
			e.Status == models.LinkUpArrived &&
			e.ServiceBundle.ID == linkUp1.ServiceBundleID &&
			e.AgreedRateKES == 5000
	})
	if linkUp1.LocationSharingActive || linkUp1.LocationSharingStartedAt != nil ||
		linkUp1.LiveLat != nil || linkUp1.LiveLng != nil || linkUp1.LiveUpdatedAt != nil ||
		linkUp1.FallbackPinLat != nil || linkUp1.FallbackPinLng != nil {
		t.Fatalf("expected ephemeral location fields cleared on arrival, got %+v", linkUp1)
	}

	// Invalid jump: Arrived -> Cancelled is rejected.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/link-ups/%d/cancellation", linkUp1.ID), nil).
		AssertUnprocessable().
		AssertInvalid("link_up")

	// Still cannot close Conversation while Arrived.
	client.ActingAs(&worker).
		PostJSON(fmt.Sprintf("/conversations/%d/close", conv1.ID), nil).
		AssertUnprocessable().
		AssertInvalid("conversation")

	// Sex Worker marks Completed -> returns Sex Worker to Offline (never Online) and sets 24h grace window.
	completeTime := date.Now(client.Context()).UTC()
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/completion", linkUp1.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	client.Refresh(&linkUp1)
	client.Refresh(&profile)
	client.Refresh(&conv1)
	if linkUp1.Status != models.LinkUpCompleted || linkUp1.CompletedAt == nil {
		t.Fatalf("expected linkUp1 completed, got %+v", linkUp1)
	}
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == linkUp1.ID &&
			e.Status == models.LinkUpCompleted &&
			e.ServiceBundle.ID == linkUp1.ServiceBundleID &&
			e.AgreedRateKES == 5000
	})
	if profile.Availability != models.AvailabilityOffline {
		t.Fatalf("expected worker offline after completion, got %q", profile.Availability)
	}
	if conv1.GraceClosesAt == nil || conv1.GraceClosesAt.Before(completeTime.Add(23*time.Hour+59*time.Minute)) {
		t.Fatalf("expected conv1.grace_closes_at ~24h from completion, got %v", conv1.GraceClosesAt)
	}

	// Invalid jump: Completed -> Cancelled rejected.
	client.ActingAs(&worker).
		PostJSON(fmt.Sprintf("/link-ups/%d/cancellation", linkUp1.ID), nil).
		AssertUnprocessable().
		AssertInvalid("link_up")

	// --- Scenario 2: Enjoyer cancels while Confirmed (before En Route) -> cancelled_while_en_route = false ---
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv1.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"5000"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	linkUp2, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv1.ID).
		WhereEq("status", models.LinkUpProposed).
		First(client.Context())
	if err != nil {
		t.Fatalf("load linkUp2: %v", err)
	}

	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/confirmation", linkUp2.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/cancellation", linkUp2.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	client.Refresh(&linkUp2)
	if linkUp2.Status != models.LinkUpCancelled || linkUp2.CancelledWhileEnRoute {
		t.Fatalf("confirmed cancel by enjoyer should have cancelled_while_en_route=false, got %+v", linkUp2)
	}

	// --- Scenario 3: Worker cancels while En Route -> cancelled_while_en_route = false ---
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv1.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"5000"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	linkUp3, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv1.ID).
		WhereEq("status", models.LinkUpProposed).
		First(client.Context())
	if err != nil {
		t.Fatalf("load linkUp3: %v", err)
	}

	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/confirmation", linkUp3.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))
	// Dropping a static meeting-point pin also unlocks En Route; stopping location locks it again.
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp3.ID), map[string]any{
			"lat": -1.2855,
			"lng": 36.8172,
		}).
		AssertOK()
	client.ActingAs(&enjoyer).
		DeleteJSON(fmt.Sprintf("/link-ups/%d/location", linkUp3.ID)).
		AssertOK()
	client.ActingAs(&worker).
		PostJSON(fmt.Sprintf("/link-ups/%d/en-route", linkUp3.ID), nil).
		AssertUnprocessable().
		AssertInvalid("link_up")
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/fallback-pin", linkUp3.ID), map[string]any{
			"lat": -1.2855,
			"lng": 36.8172,
		}).
		AssertOK()
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/en-route", linkUp3.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/cancellation", linkUp3.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	client.Refresh(&linkUp3)
	if linkUp3.Status != models.LinkUpCancelled || linkUp3.CancelledWhileEnRoute {
		t.Fatalf("en_route cancel by worker should have cancelled_while_en_route=false, got %+v", linkUp3)
	}

	// --- Scenario 4: Enjoyer cancels while En Route -> cancelled_while_en_route = true + wipes ephemeral location ---
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv1.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(shortTime.ID)},
			"agreed_rate_kes": {"5000"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	linkUp4, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv1.ID).
		WhereEq("status", models.LinkUpProposed).
		First(client.Context())
	if err != nil {
		t.Fatalf("load linkUp4: %v", err)
	}

	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/confirmation", linkUp4.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))
	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp4.ID), map[string]any{
			"lat": -1.2855,
			"lng": 36.8172,
		}).
		AssertOK()
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/en-route", linkUp4.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/cancellation", linkUp4.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv1.ID))

	client.Refresh(&linkUp4)
	client.Refresh(&profile)
	if linkUp4.Status != models.LinkUpCancelled || !linkUp4.CancelledWhileEnRoute || linkUp4.CancelledByID == nil || *linkUp4.CancelledByID != enjoyer.ID {
		t.Fatalf("en_route cancel by enjoyer should set cancelled_while_en_route=true, got %+v", linkUp4)
	}
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == linkUp4.ID &&
			e.Status == models.LinkUpCancelled &&
			e.ServiceBundle.ID == linkUp4.ServiceBundleID &&
			e.AgreedRateKES == 5000
	})
	if linkUp4.LocationSharingActive || linkUp4.LiveLat != nil || linkUp4.LiveLng != nil {
		t.Fatalf("expected ephemeral location fields cleared on cancel, got %+v", linkUp4)
	}
	if profile.Availability != models.AvailabilityOffline {
		t.Fatalf("expected worker offline after cancel, got %q", profile.Availability)
	}

	// Close conv1 so enjoyer can send a fresh Poke to another Online Sex Worker and verify metrics!
	worker2, profile2 := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Zainab",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4500},
	})
	setWorkerOnlineDirect(t, client, &profile2, -1.2921, 36.8219, date.Now(client.Context()).UTC())

	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/workers/%d/pokes", worker2.ID), url.Values{
			"service_ids[]": {fmt.Sprint(shortTime.ID)},
			"note":          {"Hello Zainab"},
		}).
		AssertRedirect("/pokes")

	// Assert PokeCreated broadcast carries completed_link_ups_count=1 and en_route_cancellations_count=1!
	broadcasts.AssertBroadcasted(func(e events.PokeCreated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.WorkerID == worker2.ID &&
			e.CompletedLinkUpsCount == 1 &&
			e.EnRouteCancellationsCount == 1
	})

	// Assert Worker/Pokes Inertia props carry the exact same metrics!
	client.ActingAs(&worker2).
		Get("/worker/pokes").
		AssertOK().
		AssertInertia("Worker/Pokes").
		AssertPropCount("pokes", 1).
		AssertProp("pokes.0.completed_link_ups_count", float64(1)).
		AssertProp("pokes.0.en_route_cancellations_count", float64(1))
}

func TestAutoCompleteArrivedLinkUpsAndCloseGraceConversationsJobs(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)
	start := date.Now(client.Context()).UTC()

	workerDue, profileDue := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Worker Due",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	workerFresh, profileFresh := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Worker Fresh",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	enjoyerDue := client.Create(factories.User.State(factories.SexEnjoyer))
	enjoyerFresh := client.Create(factories.User.State(factories.SexEnjoyer))

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	convDue := openConversationFixture(t, client, workerDue, enjoyerDue, &shortTime.ID)
	convFresh := openConversationFixture(t, client, workerFresh, enjoyerFresh, &shortTime.ID)

	// Put both workers in Busy state with Arrived Link-Ups at different times.
	if err := model.Update(client.Context(), &profileDue, db.Values{
		"availability": models.AvailabilityBusy,
	}); err != nil {
		t.Fatalf("set profileDue busy: %v", err)
	}
	if err := model.Update(client.Context(), &profileFresh, db.Values{
		"availability": models.AvailabilityBusy,
	}); err != nil {
		t.Fatalf("set profileFresh busy: %v", err)
	}

	arrivedAtDue := start
	arrivedAtFresh := start.Add(2 * time.Hour)

	bundleDue := client.Create(factories.ServiceBundleFor(workerDue, models.ServiceBundleItem{
		ServiceID:     shortTime.ID,
		ListedRateKES: 3500,
	}))
	bundleFresh := client.Create(factories.ServiceBundleFor(workerFresh, models.ServiceBundleItem{
		ServiceID:     shortTime.ID,
		ListedRateKES: 3500,
	}))

	linkUpDue := client.Create(
		factories.LinkUp.For(convDue).For(enjoyerDue, "proposer").For(workerDue, "worker").For(enjoyerDue, "enjoyer").For(bundleDue).State(factories.ArrivedLinkUp),
		func(l *models.LinkUp) {
			l.ArrivedAt = &arrivedAtDue
		},
	)
	linkUpFresh := client.Create(
		factories.LinkUp.For(convFresh).For(enjoyerFresh, "proposer").For(workerFresh, "worker").For(enjoyerFresh, "enjoyer").For(bundleFresh).State(factories.ArrivedLinkUp),
		func(l *models.LinkUp) {
			l.ArrivedAt = &arrivedAtFresh
		},
	)

	// Travel 5h59m: neither should auto-complete yet.
	client.Travel(5*time.Hour + 59*time.Minute)
	client.Attempt(jobs.AutoCompleteArrivedLinkUps{}).AssertSucceeded()

	client.Refresh(&linkUpDue)
	client.Refresh(&linkUpFresh)
	if linkUpDue.Status != models.LinkUpArrived || linkUpFresh.Status != models.LinkUpArrived {
		t.Fatalf("expected neither arrived link-up to auto-complete before 6h: due=%q fresh=%q", linkUpDue.Status, linkUpFresh.Status)
	}

	// Travel +2m (now 6h01m after linkUpDue arrived, 4h01m after linkUpFresh arrived).
	client.Travel(2 * time.Minute)
	autoCompleteNow := date.Now(client.Context()).UTC()
	client.Attempt(jobs.AutoCompleteArrivedLinkUps{}).AssertSucceeded()

	client.Refresh(&linkUpDue)
	client.Refresh(&profileDue)
	client.Refresh(&convDue)
	client.Refresh(&linkUpFresh)
	client.Refresh(&profileFresh)

	if linkUpDue.Status != models.LinkUpCompleted || linkUpDue.CompletedAt == nil {
		t.Fatalf("expected linkUpDue auto-completed after 6h, got %+v", linkUpDue)
	}
	if profileDue.Availability != models.AvailabilityOffline {
		t.Fatalf("expected profileDue offline after auto-complete, got %q", profileDue.Availability)
	}
	if convDue.GraceClosesAt == nil || convDue.GraceClosesAt.Before(autoCompleteNow.Add(23*time.Hour+59*time.Minute)) {
		t.Fatalf("expected convDue.grace_closes_at ~24h after auto-complete, got %v", convDue.GraceClosesAt)
	}
	if linkUpFresh.Status != models.LinkUpArrived || profileFresh.Availability != models.AvailabilityBusy {
		t.Fatalf("expected linkUpFresh (<6h) untouched, got status=%q avail=%q", linkUpFresh.Status, profileFresh.Availability)
	}

	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == linkUpDue.ID &&
			e.Status == models.LinkUpCompleted &&
			e.WorkerAvailability == models.AvailabilityOffline &&
			e.ConversationGraceClosesAt != nil
	})

	// Also set a grace_closes_at in the future (48h) on a third conversation to verify only due ones close.
	convLater := openConversationFixture(t, client, workerDue, enjoyerFresh, &shortTime.ID)
	laterGrace := autoCompleteNow.Add(48 * time.Hour)
	if err := model.Update(client.Context(), &convLater, db.Values{
		"grace_closes_at": &laterGrace,
	}); err != nil {
		t.Fatalf("set later grace: %v", err)
	}

	// Travel 23h59m: convDue is still inside its 24h grace window -> stays open.
	client.Travel(23*time.Hour + 59*time.Minute)
	client.Attempt(jobs.CloseGraceConversations{}).AssertSucceeded()

	client.Refresh(&convDue)
	client.Refresh(&convLater)
	if convDue.Status != models.ConversationOpen || convLater.Status != models.ConversationOpen {
		t.Fatalf("expected conversations still inside grace window to stay open: due=%q later=%q", convDue.Status, convLater.Status)
	}

	// Travel +2m (past 24h grace window for convDue, still before 48h for convLater).
	client.Travel(2 * time.Minute)
	client.Attempt(jobs.CloseGraceConversations{}).AssertSucceeded()

	client.Refresh(&convDue)
	client.Refresh(&convLater)
	if convDue.Status != models.ConversationClosed || convDue.ClosedAt == nil {
		t.Fatalf("expected convDue closed after 24h grace window, got %+v", convDue)
	}
	if convLater.Status != models.ConversationOpen {
		t.Fatalf("expected convLater to remain open inside its grace window, got %q", convLater.Status)
	}

	broadcasts.AssertBroadcasted(func(e events.ConversationClosed, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ConversationID == convDue.ID &&
			e.Status == models.ConversationClosed &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", convDue.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", workerDue.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", enjoyerDue.ID)))
	})
}

func TestLinkUpMultiServiceBundleProposalsValidationAndCounterProposalImmutability(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Sanaa",
		verified:    true,
		withCover:   true,
		rates: map[string]int{
			"short-time": 3500,
			"1-hour":     5000,
			"overnight":  12000,
		},
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Kofi"
	})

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
	unoffered, err := factories.FindServiceBySlug(client.Context(), "dinner-companion")
	if err != nil {
		// Fall back to creating an active catalog Service not offered by this Sex Worker.
		unoffered = client.Create(factories.Service)
	}
	disabledOnProfile := client.Create(factories.Service)
	client.Create(factories.WorkerService.For(profile).For(disabledOnProfile), func(ws *models.WorkerService) {
		ws.Active = false
		ws.RateKES = 6000
	})
	inactiveCatalogSvc := client.Create(factories.Service.State(factories.InactiveService))

	conv := openConversationFixture(t, client, worker, enjoyer, &shortTime.ID)
	poke, err := model.Find[models.Poke](client.Context(), conv.PokeID)
	if err != nil {
		t.Fatalf("load poke: %v", err)
	}
	if poke.ServiceBundleID == nil {
		t.Fatal("expected poke to have a service_bundle_id")
	}
	pokeBundleID := *poke.ServiceBundleID

	bundlesBeforeValidation, err := model.Query[models.ServiceBundle]().Count(client.Context())
	if err != nil {
		t.Fatalf("count service bundles before validation: %v", err)
	}
	itemsBeforeValidation, err := model.Query[models.ServiceBundleItem]().Count(client.Context())
	if err != nil {
		t.Fatalf("count service bundle items before validation: %v", err)
	}

	// 1. Validation rejections on "service_ids" leave zero orphan service_bundles rows.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"agreed_rate_kes": 5000,
		}).
		AssertUnprocessable().
		AssertInvalid("service_ids")

	invalidPayloads := []struct {
		name       string
		serviceIDs []int64
	}{
		{name: "empty", serviceIDs: []int64{}},
		{name: "duplicate", serviceIDs: []int64{shortTime.ID, shortTime.ID}},
		{name: "zero id", serviceIDs: []int64{0}},
		{name: "negative id", serviceIDs: []int64{-3}},
		{name: "inactive catalog service", serviceIDs: []int64{inactiveCatalogSvc.ID}},
		{name: "disabled on worker profile", serviceIDs: []int64{disabledOnProfile.ID}},
		{name: "unoffered active catalog service", serviceIDs: []int64{unoffered.ID}},
		{name: "mix of offered and unoffered", serviceIDs: []int64{shortTime.ID, unoffered.ID}},
	}
	for _, tc := range invalidPayloads {
		t.Run(tc.name, func(t *testing.T) {
			client.ActingAs(&enjoyer).
				PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
					"service_ids":     tc.serviceIDs,
					"agreed_rate_kes": 5000,
				}).
				AssertUnprocessable().
				AssertInvalid("service_ids")
		})
	}
	client.AssertDatabaseCount("service_bundles", int(bundlesBeforeValidation))
	client.AssertDatabaseCount("service_bundle_items", int(itemsBeforeValidation))

	// 2. Multi-Service Link-Up proposal submitted out of sort order with custom lump-sum agreed_rate_kes != listed_total_kes.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"service_ids":     []int64{overnight.ID, shortTime.ID, oneHour.ID},
			"agreed_rate_kes": 18000,
			"meeting_note":    "Bundle lump sum offer",
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	firstLinkUp, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv.ID).
		OrderByDesc("id").
		First(client.Context())
	if err != nil {
		t.Fatalf("load first multi-service link-up: %v", err)
	}
	if firstLinkUp.ServiceBundleID == pokeBundleID {
		t.Fatal("first link-up reused poke service_bundle_id; want a fresh immutable service bundle")
	}

	wantFirstTotal := 3500 + 5000 + 12000
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == firstLinkUp.ID &&
			e.Status == models.LinkUpProposed &&
			e.AgreedRateKES == 18000 &&
			e.ServiceBundle.ID == firstLinkUp.ServiceBundleID &&
			e.ServiceBundle.ListedTotalKES == wantFirstTotal &&
			len(e.ServiceBundle.Items) == 3 &&
			e.ServiceBundle.Items[0].ServiceID == shortTime.ID &&
			e.ServiceBundle.Items[0].ListedRateKES == 3500 &&
			e.ServiceBundle.Items[1].ServiceID == oneHour.ID &&
			e.ServiceBundle.Items[1].ListedRateKES == 5000 &&
			e.ServiceBundle.Items[2].ServiceID == overnight.ID &&
			e.ServiceBundle.Items[2].ListedRateKES == 12000
	})

	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("activeOrLatestLinkUp.id", firstLinkUp.ID).
		AssertProp("activeOrLatestLinkUp.agreed_rate_kes", float64(18000)).
		AssertProp("activeOrLatestLinkUp.service_bundle.id", float64(firstLinkUp.ServiceBundleID)).
		AssertProp("activeOrLatestLinkUp.service_bundle.listed_total_kes", float64(wantFirstTotal)).
		AssertPropCount("activeOrLatestLinkUp.service_bundle.items", 3).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.0.service_id", float64(shortTime.ID)).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.1.service_id", float64(oneHour.ID)).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.2.service_id", float64(overnight.ID))

	// 3. Counter-proposal via auto-withdrawal creates a distinct Service Bundle without mutating Poke's or firstLinkUp's bundle.
	client.ActingAs(&worker).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"service_ids":     []int64{oneHour.ID, shortTime.ID},
			"agreed_rate_kes": 7500,
			"meeting_note":    "Two services for 7.5k",
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.Refresh(&firstLinkUp)
	if firstLinkUp.Status != models.LinkUpWithdrawn {
		t.Fatalf("firstLinkUp status = %q, want withdrawn", firstLinkUp.Status)
	}

	secondLinkUp, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv.ID).
		WhereEq("status", models.LinkUpProposed).
		First(client.Context())
	if err != nil {
		t.Fatalf("load second link-up: %v", err)
	}
	if secondLinkUp.ServiceBundleID == firstLinkUp.ServiceBundleID || secondLinkUp.ServiceBundleID == pokeBundleID {
		t.Fatal("counter-proposal must create a distinct Service Bundle")
	}

	// Auto-withdrawn broadcast carries firstLinkUp's OWN 3-service bundle; new proposal carries 2-service bundle.
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == firstLinkUp.ID &&
			e.Status == models.LinkUpWithdrawn &&
			e.ServiceBundle.ID == firstLinkUp.ServiceBundleID &&
			e.ServiceBundle.ListedTotalKES == wantFirstTotal &&
			len(e.ServiceBundle.Items) == 3 &&
			e.AgreedRateKES == 18000
	})
	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == secondLinkUp.ID &&
			e.Status == models.LinkUpProposed &&
			e.ServiceBundle.ID == secondLinkUp.ServiceBundleID &&
			e.ServiceBundle.ListedTotalKES == 8500 &&
			len(e.ServiceBundle.Items) == 2 &&
			e.ServiceBundle.Items[0].ServiceID == shortTime.ID &&
			e.ServiceBundle.Items[1].ServiceID == oneHour.ID &&
			e.AgreedRateKES == 7500
	})

	// 4. Decline secondLinkUp, then counter-propose again -> third Link-Up gets yet another immutable bundle.
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/decline", secondLinkUp.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"service_ids":     []int64{overnight.ID},
			"agreed_rate_kes": 11500,
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	thirdLinkUp, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv.ID).
		WhereEq("status", models.LinkUpProposed).
		First(client.Context())
	if err != nil {
		t.Fatalf("load third link-up: %v", err)
	}
	if thirdLinkUp.ServiceBundleID == secondLinkUp.ServiceBundleID || thirdLinkUp.ServiceBundleID == firstLinkUp.ServiceBundleID || thirdLinkUp.ServiceBundleID == pokeBundleID {
		t.Fatal("third proposal after decline must create a distinct Service Bundle")
	}

	// Verify Poke's bundle and all three Link-Ups' bundles remain completely intact and unmutated on Conversations/Show.
	client.ActingAs(&worker).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("conversation.poke.service_bundle.id", float64(pokeBundleID)).
		AssertProp("conversation.poke.service_bundle.listed_total_kes", float64(3500)).
		AssertPropCount("conversation.poke.service_bundle.items", 1).
		AssertPropCount("linkUps", 3).
		AssertProp("linkUps.0.id", thirdLinkUp.ID).
		AssertProp("linkUps.0.service_bundle.id", float64(thirdLinkUp.ServiceBundleID)).
		AssertProp("linkUps.0.service_bundle.listed_total_kes", float64(12000)).
		AssertProp("linkUps.0.agreed_rate_kes", float64(11500)).
		AssertProp("linkUps.1.id", secondLinkUp.ID).
		AssertProp("linkUps.1.service_bundle.id", float64(secondLinkUp.ServiceBundleID)).
		AssertProp("linkUps.1.service_bundle.listed_total_kes", float64(8500)).
		AssertPropCount("linkUps.1.service_bundle.items", 2).
		AssertProp("linkUps.2.id", firstLinkUp.ID).
		AssertProp("linkUps.2.service_bundle.id", float64(firstLinkUp.ServiceBundleID)).
		AssertProp("linkUps.2.service_bundle.listed_total_kes", float64(wantFirstTotal)).
		AssertPropCount("linkUps.2.service_bundle.items", 3)
}

func TestLinkUpMidConversationServiceChangesAndHistoricalReadability(t *testing.T) {
	client, _ := newReverbTestClient(t)

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Zahara",
		verified:    true,
		withCover:   true,
		rates: map[string]int{
			"short-time": 3500,
			"1-hour":     5000,
			"overnight":  12000,
		},
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Rami"
	})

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

	// Open Conversation from a multi-Service Poke (short-time + 1-hour).
	pokeBundle, _, err := actions.CreateServiceBundle(client.Context(), worker.ID, []int64{shortTime.ID, oneHour.ID})
	if err != nil {
		t.Fatalf("create poke bundle: %v", err)
	}
	poke := client.Create(
		factories.Poke.For(enjoyer, "enjoyer").For(worker, "worker").State(factories.AcceptedPoke, factories.WithServiceBundle(pokeBundle)),
	)
	conv := client.Create(
		factories.Conversation.For(poke).For(worker, "worker").For(enjoyer, "enjoyer"),
	)

	// Mid-Conversation: Sex Worker raises short-time rate to 4800, disables 1-hour, and keeps overnight at 12000.
	if _, err := db.Table("worker_services").
		WhereEq("sex_worker_profile_id", profile.ID).
		WhereEq("service_id", shortTime.ID).
		Update(client.Context(), db.Values{"rate_kes": 4800}); err != nil {
		t.Fatalf("update short-time rate: %v", err)
	}
	if _, err := db.Table("worker_services").
		WhereEq("sex_worker_profile_id", profile.ID).
		WhereEq("service_id", oneHour.ID).
		Update(client.Context(), db.Values{"active": false}); err != nil {
		t.Fatalf("disable 1-hour service: %v", err)
	}

	// GET /conversations/{id} keeps conversation.poke.service_bundle frozen at original rates/services,
	// while updating services prop to ONLY currently active worker services at current listed rates.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("conversation.poke.service_bundle.id", float64(pokeBundle.ID)).
		AssertProp("conversation.poke.service_bundle.listed_total_kes", float64(8500)).
		AssertPropCount("conversation.poke.service_bundle.items", 2).
		AssertProp("conversation.poke.service_bundle.items.0.service_id", float64(shortTime.ID)).
		AssertProp("conversation.poke.service_bundle.items.0.listed_rate_kes", float64(3500)).
		AssertProp("conversation.poke.service_bundle.items.1.service_id", float64(oneHour.ID)).
		AssertProp("conversation.poke.service_bundle.items.1.listed_rate_kes", float64(5000)).
		AssertPropCount("services", 2).
		AssertProp("services.0.id", float64(shortTime.ID)).
		AssertProp("services.0.listed_rate_kes", float64(4800)).
		AssertProp("services.1.id", float64(overnight.ID)).
		AssertProp("services.1.listed_rate_kes", float64(12000))

	// Proposing a Link-Up referencing the now-disabled 1-hour Service is rejected.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"service_ids":     []int64{shortTime.ID, oneHour.ID},
			"agreed_rate_kes": 9000,
		}).
		AssertUnprocessable().
		AssertInvalid("service_ids")

	// Proposing with currently active services snapshots the updated 4800 + 12000 = 16800 total.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"service_ids":     []int64{shortTime.ID, overnight.ID},
			"agreed_rate_kes": 15000,
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	linkUp, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv.ID).
		OrderByDesc("id").
		First(client.Context())
	if err != nil {
		t.Fatalf("load link-up: %v", err)
	}

	// Now Sex Worker disables ALL services on their profile.
	if _, err := db.Table("worker_services").
		WhereEq("sex_worker_profile_id", profile.ID).
		Update(client.Context(), db.Values{"active": false}); err != nil {
		t.Fatalf("disable all worker services: %v", err)
	}

	// GET /conversations/{id} returns empty services [] while keeping Poke & historical Link-Up readable at snapshotted rates.
	client.ActingAs(&worker).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("services", []any{}).
		AssertProp("conversation.poke.service_bundle.listed_total_kes", float64(8500)).
		AssertProp("activeOrLatestLinkUp.id", linkUp.ID).
		AssertProp("activeOrLatestLinkUp.agreed_rate_kes", float64(15000)).
		AssertProp("activeOrLatestLinkUp.service_bundle.id", float64(linkUp.ServiceBundleID)).
		AssertProp("activeOrLatestLinkUp.service_bundle.listed_total_kes", float64(16800)).
		AssertPropCount("activeOrLatestLinkUp.service_bundle.items", 2).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.0.service_id", float64(shortTime.ID)).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.0.service_name", shortTime.Name).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.0.listed_rate_kes", float64(4800)).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.1.service_id", float64(overnight.ID)).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.1.service_name", overnight.Name).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.1.listed_rate_kes", float64(12000))

	// Any further proposal fails cleanly on "service_ids".
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), map[string]any{
			"service_ids":     []int64{shortTime.ID},
			"agreed_rate_kes": 4800,
		}).
		AssertUnprocessable().
		AssertInvalid("service_ids")
}

func TestEnjoyerCompletingLinkUpReleasesWorkerFromBusyAndUpdatesDashboard(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)
	now := date.Now(client.Context()).UTC()

	worker, profile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Wanjiku",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	setWorkerOnlineDirect(t, client, &profile, -1.2921, 36.8219, now)

	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Brian"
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
		t.Fatalf("load link-up: %v", err)
	}

	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/confirmation", linkUp.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.Refresh(&profile)
	if profile.Availability != models.AvailabilityBusy {
		t.Fatalf("availability after confirmation = %q, want busy", profile.Availability)
	}

	client.ActingAs(&enjoyer).
		PutJSON(fmt.Sprintf("/link-ups/%d/location", linkUp.ID), map[string]any{
			"lat": -1.2855,
			"lng": 36.8172,
		}).
		AssertOK()

	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/en-route", linkUp.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/arrival", linkUp.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	// Sex Enjoyer marks the Link-Up Completed.
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/completion", linkUp.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.Refresh(&linkUp)
	client.Refresh(&profile)
	if linkUp.Status != models.LinkUpCompleted || linkUp.CompletedAt == nil {
		t.Fatalf("link-up status = %q completed_at = %v, want completed", linkUp.Status, linkUp.CompletedAt)
	}
	if profile.Availability != models.AvailabilityOffline {
		t.Fatalf("availability after enjoyer completion = %q, want offline", profile.Availability)
	}

	broadcasts.AssertBroadcasted(func(e events.LinkUpUpdated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.ID == linkUp.ID &&
			e.Status == models.LinkUpCompleted &&
			e.WorkerAvailability == models.AvailabilityOffline &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", worker.ID))) &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("conversations.%d", conv.ID)))
	})

	client.ActingAs(&worker).
		Get("/worker").
		AssertOK().
		AssertInertia("Worker/Dashboard").
		AssertProp("profile.availability", "offline").
		AssertProp("activeLinkUpConversationId", nil)

	client.ActingAs(&worker).
		PutJSON("/worker/availability", map[string]any{
			"availability": "online",
			"lat":          -1.2921,
			"lng":          36.8219,
		}).
		AssertRedirectToRoute("worker.dashboard")

	client.Refresh(&profile)
	if profile.Availability != models.AvailabilityOnline {
		t.Fatalf("availability after re-going online = %q, want online", profile.Availability)
	}
}
