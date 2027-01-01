package feature_test

import (
	"errors"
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
	"app/models"
	"app/tests"
)

func completedLinkUpFixture(
	t *testing.T,
	client *laraveltest.Client,
	worker models.User,
	enjoyer models.User,
	serviceID int64,
) (models.Conversation, models.LinkUp) {
	t.Helper()

	conv := openConversationFixture(t, client, worker, enjoyer, &serviceID)
	bundle := client.Create(factories.ServiceBundleFor(worker, models.ServiceBundleItem{
		ServiceID:     serviceID,
		ListedRateKES: 4000,
	}))
	linkUp := client.Create(
		factories.LinkUp.
			For(conv).
			For(enjoyer, "proposer").
			For(worker, "worker").
			For(enjoyer, "enjoyer").
			For(bundle).
			State(factories.CompletedLinkUp),
	)

	return conv, linkUp
}

func TestMutualRatingsSubmissionAndConversationProps(t *testing.T) {
	client := tests.New(t)

	worker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Zuri",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Kofi"
	})

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	conv, linkUp := completedLinkUpFixture(t, client, worker, enjoyer, shortTime.ID)

	// Unauthenticated requests redirect to /login (web) or 401 (JSON).
	client.Post(fmt.Sprintf("/link-ups/%d/ratings", linkUp.ID), url.Values{
		"score": {"5"},
	}).AssertRedirect("/login")

	client.PostJSON(fmt.Sprintf("/link-ups/%d/ratings", linkUp.ID), map[string]any{
		"score": 5,
	}).AssertUnauthorized()

	// Before rating: both participants see can_rate = true, my_rating = nil, and populated service_bundle.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("activeOrLatestLinkUp.id", linkUp.ID).
		AssertProp("activeOrLatestLinkUp.status", string(models.LinkUpCompleted)).
		AssertProp("activeOrLatestLinkUp.service_bundle.id", float64(linkUp.ServiceBundleID)).
		AssertProp("activeOrLatestLinkUp.service_bundle.listed_total_kes", float64(4000)).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.0.service_id", float64(shortTime.ID)).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.0.service_name", shortTime.Name).
		AssertProp("activeOrLatestLinkUp.can_rate", true).
		AssertProp("activeOrLatestLinkUp.my_rating", nil)

	client.ActingAs(&worker).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("activeOrLatestLinkUp.can_rate", true).
		AssertProp("activeOrLatestLinkUp.my_rating", nil)

	// Sex Enjoyer submits a 5-star Rating with an exact 500-rune UTF-8 comment.
	exactComment := strings.Repeat("é", 500)
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/ratings", linkUp.ID), url.Values{
			"score":   {"5"},
			"comment": {exactComment},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.AssertDatabaseHas("ratings", db.Values{
		"link_up_id": linkUp.ID,
		"rater_id":   enjoyer.ID,
		"ratee_id":   worker.ID,
		"score":      5,
		"comment":    exactComment,
	})

	// After Sex Enjoyer rates: Enjoyer sees can_rate = false + my_rating populated;
	// Sex Worker still sees can_rate = true + my_rating = nil.
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("activeOrLatestLinkUp.can_rate", false).
		AssertProp("activeOrLatestLinkUp.my_rating.score", 5).
		AssertProp("activeOrLatestLinkUp.my_rating.comment", exactComment)

	client.ActingAs(&worker).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("activeOrLatestLinkUp.can_rate", true).
		AssertProp("activeOrLatestLinkUp.my_rating", nil)

	// Sex Worker submits a 1-star Rating with no comment (boundary check for score 1 & optional comment).
	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/ratings", linkUp.ID), url.Values{
			"score":   {"1"},
			"comment": {""},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.AssertDatabaseHas("ratings", db.Values{
		"link_up_id": linkUp.ID,
		"rater_id":   worker.ID,
		"ratee_id":   enjoyer.ID,
		"score":      1,
		"comment":    "",
	})
	client.AssertDatabaseCount("ratings", 2)

	// Now Sex Worker also sees can_rate = false and my_rating populated.
	client.ActingAs(&worker).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("activeOrLatestLinkUp.can_rate", false).
		AssertProp("activeOrLatestLinkUp.my_rating.score", 1).
		AssertProp("activeOrLatestLinkUp.my_rating.comment", "")
}

func TestRatingGuardsStatusesAuthorizationDuplicatesAndValidation(t *testing.T) {
	client := tests.New(t)

	worker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Amara",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Darius"
	})
	outsider := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Outsider"
	})

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	// 1. Reject rating on every non-completed Link-Up status.
	nonCompletedStatuses := []models.LinkUpStatus{
		models.LinkUpProposed,
		models.LinkUpConfirmed,
		models.LinkUpEnRoute,
		models.LinkUpArrived,
		models.LinkUpCancelled,
		models.LinkUpDeclined,
		models.LinkUpWithdrawn,
	}

	for _, status := range nonCompletedStatuses {
		tcWorker := client.Create(factories.User.State(factories.SexWorker))
		tcEnjoyer := client.Create(factories.User.State(factories.SexEnjoyer))
		conv := openConversationFixture(t, client, tcWorker, tcEnjoyer, &shortTime.ID)
		bundle := client.Create(factories.ServiceBundleFor(tcWorker, models.ServiceBundleItem{
			ServiceID:     shortTime.ID,
			ListedRateKES: 4000,
		}))
		linkUp := client.Create(
			factories.LinkUp.
				For(conv).
				For(tcEnjoyer, "proposer").
				For(tcWorker, "worker").
				For(tcEnjoyer, "enjoyer").
				For(bundle),
			func(l *models.LinkUp) {
				l.Status = status
			},
		)

		client.ActingAs(&tcEnjoyer).
			PostJSON(fmt.Sprintf("/link-ups/%d/ratings", linkUp.ID), map[string]any{
				"score":   5,
				"comment": "Trying before completion",
			}).
			AssertUnprocessable().
			AssertInvalid("rating")

		// Conversations/Show sets can_rate = false on non-completed Link-Ups.
		client.ActingAs(&tcEnjoyer).
			Get(fmt.Sprintf("/conversations/%d", conv.ID)).
			AssertOK().
			AssertInertia("Conversations/Show").
			AssertProp("activeOrLatestLinkUp.can_rate", false).
			AssertProp("activeOrLatestLinkUp.my_rating", nil)
	}

	client.AssertDatabaseCount("ratings", 0)

	// 2. Completed Link-Up for authorization, validation, and duplicate checks.
	_, completed := completedLinkUpFixture(t, client, worker, enjoyer, shortTime.ID)

	// Non-participant receives 403; missing Link-Up receives 404.
	client.ActingAs(&outsider).
		PostJSON(fmt.Sprintf("/link-ups/%d/ratings", completed.ID), map[string]any{
			"score": 5,
		}).
		AssertForbidden()

	client.ActingAs(&enjoyer).
		PostJSON("/link-ups/999999/ratings", map[string]any{
			"score": 5,
		}).
		AssertNotFound()

	// Score bounds: 0, 6, -1 rejected.
	for _, invalidScore := range []int{0, 6, -1} {
		client.ActingAs(&enjoyer).
			PostJSON(fmt.Sprintf("/link-ups/%d/ratings", completed.ID), map[string]any{
				"score": invalidScore,
			}).
			AssertUnprocessable().
			AssertInvalid("score")
	}

	// Comment max length (>500 runes) rejected.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/link-ups/%d/ratings", completed.ID), map[string]any{
			"score":   4,
			"comment": strings.Repeat("a", 501),
		}).
		AssertUnprocessable().
		AssertInvalid("comment")

	// First valid submission succeeds.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/link-ups/%d/ratings", completed.ID), map[string]any{
			"score":   4,
			"comment": "Punctual and respectful.",
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", completed.ConversationID))

	// Duplicate submission by the same participant is rejected via HTTP and action.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/link-ups/%d/ratings", completed.ID), map[string]any{
			"score":   5,
			"comment": "Second attempt",
		}).
		AssertUnprocessable().
		AssertInvalid("rating")

	if _, err := actions.SubmitRating(client.Context(), &enjoyer, completed.ID, 5, "Second attempt"); !errors.Is(err, actions.ErrRatingAlreadySubmitted) {
		t.Fatalf("expected ErrRatingAlreadySubmitted, got %v", err)
	}

	// Database unique constraint on (link_up_id, rater_id) enforces no duplicate rows even on direct insert.
	duplicateRow := models.Rating{
		LinkUpID: completed.ID,
		RaterID:  enjoyer.ID,
		RateeID:  worker.ID,
		Score:    5,
		Comment:  "Direct DB duplicate",
	}
	if err := model.Create(client.Context(), &duplicateRow); !db.IsUniqueViolation(err) {
		t.Fatalf("expected DB unique violation on duplicate (link_up_id, rater_id), got %v", err)
	}

	client.AssertDatabaseCount("ratings", 1)
}

func TestRatingAggregatesAcrossScanWorkerProfileAndPokes(t *testing.T) {
	client, broadcasts := newReverbTestClient(t)
	now := date.Now(client.Context()).UTC()

	// Create two Online verified Sex Workers: one with ratings, one with zero ratings.
	ratedWorker, ratedProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Nia Star",
		bio:         "Reliable outcall companion.",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	setWorkerOnlineDirect(t, client, &ratedProfile, -1.2921, 36.8219, now)

	unratedWorker, unratedProfile := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Lina New",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 3500},
	})
	setWorkerOnlineDirect(t, client, &unratedProfile, -1.2930, 36.8225, now)

	// Create three Sex Enjoyers (with private emails & real names that must NEVER leak).
	enjoyerA := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.Name = "Secret Legal Alpha"
		u.Email = "secret.alpha@example.com"
		u.DisplayName = "AlphaGuest"
	})
	enjoyerB := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.Name = "Secret Legal Beta"
		u.Email = "secret.beta@example.com"
		u.DisplayName = "BetaGuest"
	})
	enjoyerC := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.Name = "Secret Legal Gamma"
		u.Email = "secret.gamma@example.com"
		u.DisplayName = "GammaGuest"
	})

	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	// Create 3 completed Link-Ups with ratedWorker; submit scores 5, 4, 4 -> avg = 4.333... -> 4.3, count = 3.
	// Also rate enjoyerA from two different completed Link-Ups with scores 5 and 4 -> avg = 4.5, count = 2.
	_, lu1 := completedLinkUpFixture(t, client, ratedWorker, enjoyerA, shortTime.ID)
	if _, err := actions.SubmitRating(client.Context(), &enjoyerA, lu1.ID, 5, "First wonderful meetup"); err != nil {
		t.Fatalf("submit rating 1: %v", err)
	}
	if _, err := actions.SubmitRating(client.Context(), &ratedWorker, lu1.ID, 5, "Polite enjoyer"); err != nil {
		t.Fatalf("submit worker rating 1: %v", err)
	}

	client.Travel(1 * time.Hour)

	_, lu2 := completedLinkUpFixture(t, client, ratedWorker, enjoyerB, shortTime.ID)
	if _, err := actions.SubmitRating(client.Context(), &enjoyerB, lu2.ID, 4, "Very punctual"); err != nil {
		t.Fatalf("submit rating 2: %v", err)
	}

	// Second completed Link-Up for enjoyerA (with another worker) so enjoyerA gets a 4-star rating -> avg 4.5 (2).
	otherWorker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Sora",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	_, luEnjoyerA2 := completedLinkUpFixture(t, client, otherWorker, enjoyerA, shortTime.ID)
	if _, err := actions.SubmitRating(client.Context(), &otherWorker, luEnjoyerA2.ID, 4, "Respectful"); err != nil {
		t.Fatalf("submit worker rating 2: %v", err)
	}

	client.Travel(1 * time.Hour)

	_, lu3 := completedLinkUpFixture(t, client, ratedWorker, enjoyerC, shortTime.ID)
	if _, err := actions.SubmitRating(client.Context(), &enjoyerC, lu3.ID, 4, "Great communication"); err != nil {
		t.Fatalf("submit rating 3: %v", err)
	}

	// Refresh online timestamps after time travel so both workers remain fresh in Scan.
	freshNow := date.Now(client.Context()).UTC()
	setWorkerOnlineDirect(t, client, &ratedProfile, -1.2921, 36.8219, freshNow)
	setWorkerOnlineDirect(t, client, &unratedProfile, -1.2930, 36.8225, freshNow)

	// 1. Verify GET /scan populates real rating_average and rating_count on ScanResultCard.
	viewer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Scanner"
	})

	client.ActingAs(&viewer).
		Get("/scan?lat=-1.292100&lng=36.821900&radius_km=10").
		AssertOK().
		AssertInertia("Enjoyer/Scan").
		AssertPropCount("results", 2).
		AssertProp("results.0.worker_id", ratedWorker.ID).
		AssertProp("results.0.rating_average", 4.3).
		AssertProp("results.0.rating_count", 3).
		AssertProp("results.1.worker_id", unratedWorker.ID).
		AssertProp("results.1.rating_average", nil).
		AssertProp("results.1.rating_count", 0)

	// 2. Verify GET /workers/{user} populates rating_average, rating_count, and newest-first recent ratings
	// with rater Display Name only (never legal name or email).
	profileRes := client.ActingAs(&viewer).
		Get(fmt.Sprintf("/workers/%d?lat=-1.292100&lng=36.821900", ratedWorker.ID)).
		AssertOK().
		AssertInertia("Enjoyer/WorkerProfile").
		AssertProp("worker.rating_average", 4.3).
		AssertProp("worker.rating_count", 3).
		AssertPropCount("worker.ratings", 3).
		AssertProp("worker.ratings.0.rater_display_name", "GammaGuest").
		AssertProp("worker.ratings.0.score", 4).
		AssertProp("worker.ratings.0.comment", "Great communication").
		AssertProp("worker.ratings.1.rater_display_name", "BetaGuest").
		AssertProp("worker.ratings.1.score", 4).
		AssertProp("worker.ratings.1.comment", "Very punctual").
		AssertProp("worker.ratings.2.rater_display_name", "AlphaGuest").
		AssertProp("worker.ratings.2.score", 5).
		AssertProp("worker.ratings.2.comment", "First wonderful meetup")

	for _, leaked := range []string{
		"Secret Legal Alpha",
		"secret.alpha@example.com",
		"Secret Legal Beta",
		"secret.beta@example.com",
		"Secret Legal Gamma",
		"secret.gamma@example.com",
	} {
		if strings.Contains(profileRes.Body, leaked) {
			t.Errorf("/workers/{user} leaked private rater PII %q", leaked)
		}
	}

	// 3. Verify Sex Enjoyer's aggregate rating (4.5, count 2) appears on BOTH
	// events.PokeCreated broadcast payload AND GET /worker/pokes page props.
	client.ActingAs(&enjoyerA).
		Post(fmt.Sprintf("/workers/%d/pokes", unratedWorker.ID), url.Values{
			"service_ids[]": {fmt.Sprint(shortTime.ID)},
			"note":          {"Hello, free tonight?"},
		}).
		AssertRedirect("/pokes")

	broadcasts.AssertBroadcasted(func(e events.PokeCreated, b broadcasttest.Broadcast) bool {
		return !b.Queued &&
			e.DisplayName == "AlphaGuest" &&
			e.RatingAverage != nil && *e.RatingAverage == 4.5 &&
			e.RatingCount == 2 &&
			slices.Contains(b.Channels, broadcast.Private(fmt.Sprintf("users.%d", unratedWorker.ID)))
	})

	client.ActingAs(&unratedWorker).
		Get("/worker/pokes").
		AssertOK().
		AssertInertia("Worker/Pokes").
		AssertPropCount("pokes", 1).
		AssertProp("pokes.0.display_name", "AlphaGuest").
		AssertProp("pokes.0.rating_average", 4.5).
		AssertProp("pokes.0.rating_count", 2)
}

func TestBlockedUsersCannotSubmitRatingsOnCompletedLinkUp(t *testing.T) {
	client := tests.New(t)

	worker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Asha",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000},
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Tariq"
	})
	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}

	conv, completed := completedLinkUpFixture(t, client, worker, enjoyer, shortTime.ID)

	// Enjoyer blocks Sex Worker after Link-Up completion.
	client.ActingAs(&enjoyer).
		Post("/blocks", url.Values{"blocked_user_id": {fmt.Sprint(worker.ID)}}).
		AssertRedirect("/scan")

	// Neither blocker nor blocked user can submit a Rating on the previously Completed Link-Up.
	client.ActingAs(&enjoyer).
		PostJSON(fmt.Sprintf("/link-ups/%d/ratings", completed.ID), map[string]any{
			"score":   1,
			"comment": "Blocked after completion",
		}).
		AssertForbidden()

	client.ActingAs(&worker).
		PostJSON(fmt.Sprintf("/link-ups/%d/ratings", completed.ID), map[string]any{
			"score":   1,
			"comment": "Retaliatory rating",
		}).
		AssertForbidden()

	if _, err := actions.SubmitRating(client.Context(), &enjoyer, completed.ID, 5, ""); !errors.Is(err, actions.ErrUserBlocked) {
		t.Fatalf("expected ErrUserBlocked, got %v", err)
	}

	client.AssertDatabaseCount("ratings", 0)

	// Conversations/Show sets can_rate = false and unratedCompletedLinkUp = nil for both participants.
	for _, actor := range []*models.User{&enjoyer, &worker} {
		client.ActingAs(actor).
			Get(fmt.Sprintf("/conversations/%d", conv.ID)).
			AssertOK().
			AssertInertia("Conversations/Show").
			AssertProp("activeOrLatestLinkUp.can_rate", false).
			AssertProp("unratedCompletedLinkUp", nil)
	}
}

func TestUnratedCompletedLinkUpRemainsRateableAfterNewerDeclinedProposal(t *testing.T) {
	client := tests.New(t)

	worker, _ := createSexWorkerFixture(t, client, workerFixtureOptions{
		displayName: "Zahara",
		verified:    true,
		withCover:   true,
		rates:       map[string]int{"short-time": 4000, "1-hour": 7000},
	})
	enjoyer := client.Create(factories.User.State(factories.SexEnjoyer), func(u *models.User) {
		u.DisplayName = "Juma"
	})
	shortTime, err := factories.FindServiceBySlug(client.Context(), "short-time")
	if err != nil {
		t.Fatalf("find short-time service: %v", err)
	}
	oneHour, err := factories.FindServiceBySlug(client.Context(), "1-hour")
	if err != nil {
		t.Fatalf("find 1-hour service: %v", err)
	}

	conv, completed := completedLinkUpFixture(t, client, worker, enjoyer, shortTime.ID)

	// During the 24h grace window, enjoyer proposes a second Link-Up and worker declines it.
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/conversations/%d/link-ups", conv.ID), url.Values{
			"service_ids[]":   {fmt.Sprint(oneHour.ID)},
			"agreed_rate_kes": {"7000"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	secondLinkUp, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conv.ID).
		OrderByDesc("id").
		First(client.Context())
	if err != nil {
		t.Fatalf("load second link-up: %v", err)
	}

	client.ActingAs(&worker).
		Post(fmt.Sprintf("/link-ups/%d/decline", secondLinkUp.ID), nil).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	// Conversations/Show displays the latest declined Link-Up as activeOrLatestLinkUp,
	// while still exposing the unrated Completed Link-Up via unratedCompletedLinkUp!
	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertInertia("Conversations/Show").
		AssertProp("activeOrLatestLinkUp.id", secondLinkUp.ID).
		AssertProp("activeOrLatestLinkUp.status", string(models.LinkUpDeclined)).
		AssertProp("activeOrLatestLinkUp.service_bundle.id", float64(secondLinkUp.ServiceBundleID)).
		AssertProp("activeOrLatestLinkUp.service_bundle.items.0.service_id", float64(oneHour.ID)).
		AssertProp("activeOrLatestLinkUp.can_rate", false).
		AssertProp("unratedCompletedLinkUp.id", completed.ID).
		AssertProp("unratedCompletedLinkUp.service_bundle.id", float64(completed.ServiceBundleID)).
		AssertProp("unratedCompletedLinkUp.service_bundle.items.0.service_id", float64(shortTime.ID)).
		AssertProp("unratedCompletedLinkUp.can_rate", true)

	// Enjoyer submits their Rating on the completed Link-Up -> unratedCompletedLinkUp clears for Enjoyer
	// while remaining available for the Sex Worker.
	client.ActingAs(&enjoyer).
		Post(fmt.Sprintf("/link-ups/%d/ratings", completed.ID), url.Values{
			"score":   {"5"},
			"comment": {"Great first Link-Up!"},
		}).
		AssertRedirect(fmt.Sprintf("/conversations/%d", conv.ID))

	client.ActingAs(&enjoyer).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertProp("unratedCompletedLinkUp", nil)

	client.ActingAs(&worker).
		Get(fmt.Sprintf("/conversations/%d", conv.ID)).
		AssertOK().
		AssertProp("unratedCompletedLinkUp.id", completed.ID).
		AssertProp("unratedCompletedLinkUp.can_rate", true)
}
