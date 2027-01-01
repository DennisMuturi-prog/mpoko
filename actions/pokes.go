package actions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/events"
	"app/models"
)

const (
	PokeExpiryDuration        = 30 * time.Minute
	PokeDeclineCooldown       = 24 * time.Hour
	MaxPokeNoteRunes          = 200
	DashboardRecentPokesLimit = 5
)

type IncomingPokeItem struct {
	ID                        int64                        `json:"id"`
	EnjoyerID                 int64                        `json:"enjoyer_id"`
	DisplayName               string                       `json:"display_name"`
	Age                       int                          `json:"age"`
	RatingAverage             *float64                     `json:"rating_average"`
	RatingCount               int                          `json:"rating_count"`
	CompletedLinkUpsCount     int                          `json:"completed_link_ups_count"`
	EnRouteCancellationsCount int                          `json:"en_route_cancellations_count"`
	ServiceBundle             *models.ServiceBundleSummary `json:"service_bundle"`
	Note                      string                       `json:"note"`
	Status                    models.PokeStatus            `json:"status"`
	ExpiresAt                 time.Time                    `json:"expires_at"`
	RespondedAt               *time.Time                   `json:"responded_at"`
	CreatedAt                 time.Time                    `json:"created_at"`
	ConversationID            *int64                       `json:"conversation_id"`
}

type incomingPokeRow struct {
	ID              int64             `db:"id"`
	EnjoyerID       int64             `db:"enjoyer_id"`
	DisplayName     string            `db:"display_name"`
	DateOfBirth     *time.Time        `db:"date_of_birth"`
	ServiceBundleID *int64            `db:"service_bundle_id"`
	Note            string            `db:"note"`
	Status          models.PokeStatus `db:"status"`
	ExpiresAt       time.Time         `db:"expires_at"`
	RespondedAt     *time.Time        `db:"responded_at"`
	CreatedAt       time.Time         `db:"created_at"`
	ConversationID  *int64            `db:"conversation_id"`
}

var (
	ErrPokeNoteTooLong         = errors.New("pokes: note exceeds 200 characters")
	ErrTargetWorkerNotFound    = errors.New("pokes: target sex worker not found")
	ErrTargetWorkerUnavailable = errors.New("pokes: target sex worker is not online")
	ErrDuplicatePendingPoke    = errors.New("pokes: an active pending poke already exists")
	ErrOpenConversationExists  = errors.New("pokes: an open conversation already exists")
	ErrPokeDeclineCooldown     = errors.New("pokes: 24-hour cooldown active after decline")
	ErrPokeNotFound            = errors.New("pokes: poke not found")
	ErrPokeForbidden           = errors.New("pokes: not authorized to modify this poke")
	ErrPokeNotPending          = errors.New("pokes: poke is no longer pending")
	ErrPokeExpired             = errors.New("pokes: poke has expired")
)

type PokeEligibility struct {
	CanPoke                bool       `json:"can_poke"`
	Code                   string     `json:"code"`
	Reason                 string     `json:"reason"`
	ExistingConversationID *int64     `json:"existing_conversation_id"`
	PendingPokeID          *int64     `json:"pending_poke_id"`
	CooldownEndsAt         *time.Time `json:"cooldown_ends_at"`
}

func CheckPokeEligibility(ctx context.Context, enjoyerID, workerUserID int64, workerAvailability models.WorkerAvailability) (PokeEligibility, error) {
	blocked, err := IsBlockedBetween(ctx, enjoyerID, workerUserID)
	if err != nil {
		return PokeEligibility{}, err
	}
	if blocked {
		return PokeEligibility{
			CanPoke: false,
			Code:    "blocked",
			Reason:  "You cannot send a Poke to this user.",
		}, nil
	}

	now := date.Now(ctx).UTC()

	openConv, err := model.Query[models.Conversation]().
		WhereEq("enjoyer_id", enjoyerID).
		WhereEq("worker_id", workerUserID).
		WhereEq("status", models.ConversationOpen).
		OrderByDesc("id").
		First(ctx)
	if err == nil {
		return PokeEligibility{
			CanPoke:                false,
			Code:                   "open_conversation",
			Reason:                 "You already have an open Conversation with this Sex Worker.",
			ExistingConversationID: &openConv.ID,
		}, nil
	} else if !db.IsNotFound(err) {
		return PokeEligibility{}, fmt.Errorf("check open conversation eligibility: %w", err)
	}

	pendingPoke, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyerID).
		WhereEq("worker_id", workerUserID).
		WhereEq("status", models.PokePending).
		WhereGt("expires_at", now).
		OrderByDesc("id").
		First(ctx)
	if err == nil {
		return PokeEligibility{
			CanPoke:       false,
			Code:          "pending_poke",
			Reason:        "You already have a pending Poke waiting for a response.",
			PendingPokeID: &pendingPoke.ID,
		}, nil
	} else if !db.IsNotFound(err) {
		return PokeEligibility{}, fmt.Errorf("check pending poke eligibility: %w", err)
	}

	cooldownCutoff := now.Add(-PokeDeclineCooldown)
	declinedPoke, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyerID).
		WhereEq("worker_id", workerUserID).
		WhereEq("status", models.PokeDeclined).
		WhereGt("responded_at", cooldownCutoff).
		OrderByDesc("responded_at").
		First(ctx)
	if err == nil {
		var endsAt *time.Time
		if declinedPoke.RespondedAt != nil {
			t := declinedPoke.RespondedAt.UTC().Add(PokeDeclineCooldown)
			endsAt = &t
		}

		return PokeEligibility{
			CanPoke:        false,
			Code:           "decline_cooldown",
			Reason:         "Your previous Poke was declined. You can send another Poke after the 24-hour cooldown.",
			CooldownEndsAt: endsAt,
		}, nil
	} else if !db.IsNotFound(err) {
		return PokeEligibility{}, fmt.Errorf("check decline cooldown eligibility: %w", err)
	}

	if workerAvailability != models.AvailabilityOnline {
		reason := "This Sex Worker is currently Offline and not accepting new Pokes."
		if workerAvailability == models.AvailabilityBusy {
			reason = "This Sex Worker is currently Busy in a Link-Up and not accepting new Pokes."
		}

		return PokeEligibility{
			CanPoke: false,
			Code:    "worker_unavailable",
			Reason:  reason,
		}, nil
	}

	return PokeEligibility{
		CanPoke: true,
		Code:    "ready",
		Reason:  "",
	}, nil
}

// CheckPokeEligibilityForOnlineWorkers evaluates Poke eligibility in bulk for already-filtered Online, unblocked Sex Workers.
func CheckPokeEligibilityForOnlineWorkers(ctx context.Context, enjoyerID int64, workerIDs []int64) (map[int64]PokeEligibility, error) {
	eligibility := make(map[int64]PokeEligibility, len(workerIDs))
	for _, workerID := range workerIDs {
		eligibility[workerID] = PokeEligibility{
			CanPoke: true,
			Code:    "ready",
			Reason:  "",
		}
	}

	if enjoyerID <= 0 || len(workerIDs) == 0 {
		return eligibility, nil
	}

	now := date.Now(ctx).UTC()

	openConvs, err := model.Query[models.Conversation]().
		WhereEq("enjoyer_id", enjoyerID).
		WhereIn("worker_id", workerIDs).
		WhereEq("status", models.ConversationOpen).
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("check batch open conversation eligibility: %w", err)
	}
	for _, conv := range openConvs {
		if current := eligibility[conv.WorkerID]; current.CanPoke {
			id := conv.ID
			eligibility[conv.WorkerID] = PokeEligibility{
				CanPoke:                false,
				Code:                   "open_conversation",
				Reason:                 "You already have an open Conversation with this Sex Worker.",
				ExistingConversationID: &id,
			}
		}
	}

	pendingPokes, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyerID).
		WhereIn("worker_id", workerIDs).
		WhereEq("status", models.PokePending).
		WhereGt("expires_at", now).
		OrderByDesc("id").
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("check batch pending poke eligibility: %w", err)
	}
	for _, poke := range pendingPokes {
		if current := eligibility[poke.WorkerID]; current.CanPoke {
			id := poke.ID
			eligibility[poke.WorkerID] = PokeEligibility{
				CanPoke:       false,
				Code:          "pending_poke",
				Reason:        "You already have a pending Poke waiting for a response.",
				PendingPokeID: &id,
			}
		}
	}

	cooldownCutoff := now.Add(-PokeDeclineCooldown)
	declinedPokes, err := model.Query[models.Poke]().
		WhereEq("enjoyer_id", enjoyerID).
		WhereIn("worker_id", workerIDs).
		WhereEq("status", models.PokeDeclined).
		WhereGt("responded_at", cooldownCutoff).
		OrderByDesc("responded_at").
		Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("check batch decline cooldown eligibility: %w", err)
	}
	for _, poke := range declinedPokes {
		if current := eligibility[poke.WorkerID]; current.CanPoke {
			var endsAt *time.Time
			if poke.RespondedAt != nil {
				t := poke.RespondedAt.UTC().Add(PokeDeclineCooldown)
				endsAt = &t
			}
			eligibility[poke.WorkerID] = PokeEligibility{
				CanPoke:        false,
				Code:           "decline_cooldown",
				Reason:         "Your previous Poke was declined. You can send another Poke after the 24-hour cooldown.",
				CooldownEndsAt: endsAt,
			}
		}
	}

	return eligibility, nil
}

func SendPoke(ctx context.Context, enjoyer *models.User, workerUserID int64, serviceIDs []int64, note string) (models.Poke, error) {
	if enjoyer == nil || !enjoyer.IsSexEnjoyer() || enjoyer.IsSuspended() {
		return models.Poke{}, ErrPokeForbidden
	}

	trimmedNote := strings.TrimSpace(note)
	if utf8.RuneCountInString(trimmedNote) > MaxPokeNoteRunes {
		return models.Poke{}, ErrPokeNoteTooLong
	}

	target, err := model.Find[models.User](ctx, workerUserID)
	if err != nil {
		if db.IsNotFound(err) {
			return models.Poke{}, ErrTargetWorkerNotFound
		}

		return models.Poke{}, fmt.Errorf("load target sex worker: %w", err)
	}
	if !target.IsSexWorker() || target.IsSuspended() {
		return models.Poke{}, ErrTargetWorkerNotFound
	}

	blocked, err := IsBlockedBetween(ctx, enjoyer.ID, target.ID)
	if err != nil {
		return models.Poke{}, err
	}
	if blocked {
		return models.Poke{}, ErrUserBlocked
	}

	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", target.ID).
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return models.Poke{}, ErrTargetWorkerNotFound
		}

		return models.Poke{}, fmt.Errorf("load target sex worker profile: %w", err)
	}
	if profile.VerificationStatus != models.VerificationVerified || profile.VerificationLockedUnderage {
		return models.Poke{}, ErrTargetWorkerNotFound
	}
	if profile.Availability != models.AvailabilityOnline {
		return models.Poke{}, ErrTargetWorkerUnavailable
	}

	var created models.Poke
	var createdEvt events.PokeCreated
	err = db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx).UTC()

		blocked, err := IsBlockedBetween(ctx, enjoyer.ID, target.ID)
		if err != nil {
			return err
		}
		if blocked {
			return ErrUserBlocked
		}

		if _, err := db.Table("pokes").
			WhereEq("enjoyer_id", enjoyer.ID).
			WhereEq("worker_id", target.ID).
			WhereEq("status", models.PokePending).
			WhereLe("expires_at", now).
			Update(ctx, db.Values{
				"status":       models.PokeExpired,
				"responded_at": now,
				"updated_at":   now,
			}); err != nil {
			return fmt.Errorf("expire stale pending pokes: %w", err)
		}

		hasPending, err := model.Query[models.Poke]().
			WhereEq("enjoyer_id", enjoyer.ID).
			WhereEq("worker_id", target.ID).
			WhereEq("status", models.PokePending).
			WhereGt("expires_at", now).
			Exists(ctx)
		if err != nil {
			return fmt.Errorf("check active pending poke: %w", err)
		}
		if hasPending {
			return ErrDuplicatePendingPoke
		}

		hasOpenConv, err := model.Query[models.Conversation]().
			WhereEq("enjoyer_id", enjoyer.ID).
			WhereEq("worker_id", target.ID).
			WhereEq("status", models.ConversationOpen).
			Exists(ctx)
		if err != nil {
			return fmt.Errorf("check open conversation: %w", err)
		}
		if hasOpenConv {
			return ErrOpenConversationExists
		}

		inCooldown, err := model.Query[models.Poke]().
			WhereEq("enjoyer_id", enjoyer.ID).
			WhereEq("worker_id", target.ID).
			WhereEq("status", models.PokeDeclined).
			WhereGt("responded_at", now.Add(-PokeDeclineCooldown)).
			Exists(ctx)
		if err != nil {
			return fmt.Errorf("check decline cooldown: %w", err)
		}
		if inCooldown {
			return ErrPokeDeclineCooldown
		}

		var serviceBundleID *int64
		var serviceBundle *models.ServiceBundleSummary
		if len(serviceIDs) > 0 {
			bundle, summary, err := CreateServiceBundle(ctx, target.ID, serviceIDs)
			if err != nil {
				return err
			}
			id := bundle.ID
			serviceBundleID = &id
			serviceBundle = &summary
		}

		created = models.Poke{
			EnjoyerID:       enjoyer.ID,
			WorkerID:        target.ID,
			ServiceBundleID: serviceBundleID,
			Note:            trimmedNote,
			Status:          models.PokePending,
			ExpiresAt:       now.Add(PokeExpiryDuration),
		}
		if err := model.Create(ctx, &created); err != nil {
			return fmt.Errorf("create poke: %w", err)
		}

		statsMap, err := EnjoyerLinkUpStatsFor(ctx, []int64{enjoyer.ID})
		if err != nil {
			return err
		}
		stats := statsMap[enjoyer.ID]

		ratingsMap, err := RatingAggregatesForUsers(ctx, []int64{enjoyer.ID})
		if err != nil {
			return err
		}
		ratingAgg := ratingsMap[enjoyer.ID]

		createdEvt = events.PokeCreated{
			ID:                        created.ID,
			WorkerID:                  created.WorkerID,
			EnjoyerID:                 created.EnjoyerID,
			DisplayName:               enjoyer.DisplayName,
			Age:                       enjoyer.Age(now),
			RatingAverage:             ratingAgg.Average,
			RatingCount:               ratingAgg.Count,
			CompletedLinkUpsCount:     stats.CompletedLinkUpsCount,
			EnRouteCancellationsCount: stats.EnRouteCancellationsCount,
			ServiceBundle:             serviceBundle,
			Note:                      created.Note,
			Status:                    created.Status,
			ExpiresAt:                 created.ExpiresAt,
			CreatedAt:                 created.CreatedAt,
		}

		return nil
	})
	if err != nil {
		return models.Poke{}, err
	}

	if err := event.Dispatch(ctx, createdEvt); err != nil {
		return created, fmt.Errorf("dispatch poke created event: %w", err)
	}

	return created, nil
}

func WithdrawPoke(ctx context.Context, enjoyer *models.User, pokeID int64) (models.Poke, error) {
	if enjoyer == nil || !enjoyer.IsSexEnjoyer() || enjoyer.IsSuspended() {
		return models.Poke{}, ErrPokeForbidden
	}

	var poke models.Poke
	var updatedEvt events.PokeUpdated
	var expired bool

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		poke, err = model.Find[models.Poke](ctx, pokeID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrPokeNotFound
			}

			return fmt.Errorf("load poke: %w", err)
		}

		if poke.EnjoyerID != enjoyer.ID {
			return ErrPokeForbidden
		}
		if poke.Status != models.PokePending {
			return ErrPokeNotPending
		}

		now := date.Now(ctx).UTC()
		if !poke.ExpiresAt.After(now) {
			if err := model.Update(ctx, &poke, db.Values{
				"status":       models.PokeExpired,
				"responded_at": &now,
			}); err != nil {
				return fmt.Errorf("mark poke expired: %w", err)
			}
			expired = true
			updatedEvt = events.PokeUpdated{
				ID:          poke.ID,
				WorkerID:    poke.WorkerID,
				EnjoyerID:   poke.EnjoyerID,
				Status:      poke.Status,
				RespondedAt: poke.RespondedAt,
			}

			return nil
		}

		if err := model.Update(ctx, &poke, db.Values{
			"status":       models.PokeWithdrawn,
			"responded_at": &now,
		}); err != nil {
			return fmt.Errorf("withdraw poke: %w", err)
		}

		updatedEvt = events.PokeUpdated{
			ID:          poke.ID,
			WorkerID:    poke.WorkerID,
			EnjoyerID:   poke.EnjoyerID,
			Status:      poke.Status,
			RespondedAt: poke.RespondedAt,
		}

		return nil
	})
	if err != nil {
		return models.Poke{}, err
	}

	if err := event.Dispatch(ctx, updatedEvt); err != nil {
		return poke, fmt.Errorf("dispatch poke updated event: %w", err)
	}
	if expired {
		return poke, ErrPokeExpired
	}

	return poke, nil
}

func AcceptPoke(ctx context.Context, worker *models.User, pokeID int64) (models.Poke, models.Conversation, error) {
	if worker == nil || !worker.IsSexWorker() || worker.IsSuspended() {
		return models.Poke{}, models.Conversation{}, ErrPokeForbidden
	}

	var poke models.Poke
	var conv models.Conversation
	var updatedEvt events.PokeUpdated
	var expired bool

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		poke, err = model.Find[models.Poke](ctx, pokeID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrPokeNotFound
			}

			return fmt.Errorf("load poke: %w", err)
		}

		if poke.WorkerID != worker.ID {
			return ErrPokeForbidden
		}
		blocked, err := IsBlockedBetween(ctx, poke.WorkerID, poke.EnjoyerID)
		if err != nil {
			return err
		}
		if blocked {
			return ErrUserBlocked
		}
		if poke.Status != models.PokePending {
			return ErrPokeNotPending
		}

		now := date.Now(ctx).UTC()
		if !poke.ExpiresAt.After(now) {
			if err := model.Update(ctx, &poke, db.Values{
				"status":       models.PokeExpired,
				"responded_at": &now,
			}); err != nil {
				return fmt.Errorf("mark poke expired: %w", err)
			}
			expired = true
			updatedEvt = events.PokeUpdated{
				ID:          poke.ID,
				WorkerID:    poke.WorkerID,
				EnjoyerID:   poke.EnjoyerID,
				Status:      poke.Status,
				RespondedAt: poke.RespondedAt,
			}

			return nil
		}

		if err := model.Update(ctx, &poke, db.Values{
			"status":       models.PokeAccepted,
			"responded_at": &now,
		}); err != nil {
			return fmt.Errorf("accept poke: %w", err)
		}

		conv = models.Conversation{
			PokeID:    poke.ID,
			WorkerID:  poke.WorkerID,
			EnjoyerID: poke.EnjoyerID,
			Status:    models.ConversationOpen,
		}
		if err := model.Create(ctx, &conv); err != nil {
			return fmt.Errorf("create conversation: %w", err)
		}

		convID := conv.ID
		updatedEvt = events.PokeUpdated{
			ID:             poke.ID,
			WorkerID:       poke.WorkerID,
			EnjoyerID:      poke.EnjoyerID,
			Status:         poke.Status,
			ConversationID: &convID,
			RespondedAt:    poke.RespondedAt,
		}

		return nil
	})
	if err != nil {
		return models.Poke{}, models.Conversation{}, err
	}

	if err := event.Dispatch(ctx, updatedEvt); err != nil {
		return poke, conv, fmt.Errorf("dispatch poke updated event: %w", err)
	}
	if expired {
		return poke, models.Conversation{}, ErrPokeExpired
	}

	return poke, conv, nil
}

func DeclinePoke(ctx context.Context, worker *models.User, pokeID int64) (models.Poke, error) {
	if worker == nil || !worker.IsSexWorker() || worker.IsSuspended() {
		return models.Poke{}, ErrPokeForbidden
	}

	var poke models.Poke
	var updatedEvt events.PokeUpdated
	var expired bool

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		poke, err = model.Find[models.Poke](ctx, pokeID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrPokeNotFound
			}

			return fmt.Errorf("load poke: %w", err)
		}

		if poke.WorkerID != worker.ID {
			return ErrPokeForbidden
		}
		blocked, err := IsBlockedBetween(ctx, poke.WorkerID, poke.EnjoyerID)
		if err != nil {
			return err
		}
		if blocked {
			return ErrUserBlocked
		}
		if poke.Status != models.PokePending {
			return ErrPokeNotPending
		}

		now := date.Now(ctx).UTC()
		if !poke.ExpiresAt.After(now) {
			if err := model.Update(ctx, &poke, db.Values{
				"status":       models.PokeExpired,
				"responded_at": &now,
			}); err != nil {
				return fmt.Errorf("mark poke expired: %w", err)
			}
			expired = true
			updatedEvt = events.PokeUpdated{
				ID:          poke.ID,
				WorkerID:    poke.WorkerID,
				EnjoyerID:   poke.EnjoyerID,
				Status:      poke.Status,
				RespondedAt: poke.RespondedAt,
			}

			return nil
		}

		if err := model.Update(ctx, &poke, db.Values{
			"status":       models.PokeDeclined,
			"responded_at": &now,
		}); err != nil {
			return fmt.Errorf("decline poke: %w", err)
		}

		updatedEvt = events.PokeUpdated{
			ID:          poke.ID,
			WorkerID:    poke.WorkerID,
			EnjoyerID:   poke.EnjoyerID,
			Status:      poke.Status,
			RespondedAt: poke.RespondedAt,
		}

		return nil
	})
	if err != nil {
		return models.Poke{}, err
	}

	if err := event.Dispatch(ctx, updatedEvt); err != nil {
		return poke, fmt.Errorf("dispatch poke updated event: %w", err)
	}
	if expired {
		return poke, ErrPokeExpired
	}

	return poke, nil
}

func ExpirePendingPokes(ctx context.Context) (int64, error) {
	now := date.Now(ctx).UTC()
	var expiredEvents []events.PokeUpdated
	var affected int64

	err := db.Transaction(ctx, func(ctx context.Context) error {
		overdue, err := model.Query[models.Poke]().
			WhereEq("status", models.PokePending).
			WhereLe("expires_at", now).
			Get(ctx)
		if err != nil {
			return fmt.Errorf("load overdue pending pokes: %w", err)
		}
		if len(overdue) == 0 {
			return nil
		}

		ids := make([]int64, 0, len(overdue))
		for _, p := range overdue {
			ids = append(ids, p.ID)
		}

		affected, err = db.Table("pokes").
			WhereEq("status", models.PokePending).
			WhereIn("id", ids).
			Update(ctx, db.Values{
				"status":       models.PokeExpired,
				"responded_at": now,
				"updated_at":   now,
			})
		if err != nil {
			return fmt.Errorf("expire pending pokes: %w", err)
		}

		expiredAt := now
		expiredEvents = make([]events.PokeUpdated, 0, len(overdue))
		for _, p := range overdue {
			expiredEvents = append(expiredEvents, events.PokeUpdated{
				ID:          p.ID,
				WorkerID:    p.WorkerID,
				EnjoyerID:   p.EnjoyerID,
				Status:      models.PokeExpired,
				RespondedAt: &expiredAt,
			})
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	for _, evt := range expiredEvents {
		if err := event.Dispatch(ctx, evt); err != nil {
			return affected, fmt.Errorf("dispatch expired poke event: %w", err)
		}
	}

	return affected, nil
}

func ListIncomingPokes(ctx context.Context, workerID int64) ([]IncomingPokeItem, error) {
	now := date.Now(ctx).UTC()

	rows, err := selectIncomingPokeColumns(baseIncomingPokesQuery(workerID)).
		OrderByDesc("p.created_at").
		OrderByDesc("p.id").
		Get[incomingPokeRow](ctx)
	if err != nil {
		return nil, fmt.Errorf("list incoming pokes: %w", err)
	}

	return hydrateIncomingPokes(ctx, rows, now)
}

func ListUnattendedIncomingPokes(ctx context.Context, workerID int64, limit int) ([]IncomingPokeItem, int, error) {
	if limit <= 0 {
		limit = DashboardRecentPokesLimit
	}

	now := date.Now(ctx).UTC()
	pending := baseIncomingPokesQuery(workerID).
		WhereEq("p.status", models.PokePending).
		WhereGt("p.expires_at", now)

	totalCount, err := pending.Count(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("count unattended incoming pokes: %w", err)
	}
	if totalCount == 0 {
		return []IncomingPokeItem{}, 0, nil
	}

	rows, err := selectIncomingPokeColumns(pending).
		OrderByDesc("p.created_at").
		OrderByDesc("p.id").
		Limit(limit).
		Get[incomingPokeRow](ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("list unattended incoming pokes: %w", err)
	}

	items, err := hydrateIncomingPokes(ctx, rows, now)
	if err != nil {
		return nil, 0, err
	}

	return items, totalCount, nil
}

func baseIncomingPokesQuery(workerID int64) *db.Query {
	return db.Table("pokes as p").
		Join("users as e", "e.id", "=", "p.enjoyer_id").
		LeftJoin("conversations as c", "c.poke_id", "=", "p.id").
		WhereEq("p.worker_id", workerID).
		WhereNotExists(
			db.Table("blocks as b").
				WhereGroup(func(q *db.Query) *db.Query {
					return q.WhereEq("b.blocker_id", workerID).WhereColumn("b.blocked_id", "=", "p.enjoyer_id")
				}).
				OrWhereGroup(func(q *db.Query) *db.Query {
					return q.WhereColumn("b.blocker_id", "=", "p.enjoyer_id").WhereEq("b.blocked_id", workerID)
				}),
		)
}

func selectIncomingPokeColumns(q *db.Query) *db.Query {
	return q.Select(
		"p.id as id",
		"p.enjoyer_id as enjoyer_id",
		"e.display_name as display_name",
		"e.date_of_birth as date_of_birth",
		"p.service_bundle_id as service_bundle_id",
		"p.note as note",
		"p.status as status",
		"p.expires_at as expires_at",
		"p.responded_at as responded_at",
		"p.created_at as created_at",
		"c.id as conversation_id",
	)
}

func hydrateIncomingPokes(ctx context.Context, rows []incomingPokeRow, now time.Time) ([]IncomingPokeItem, error) {
	if len(rows) == 0 {
		return []IncomingPokeItem{}, nil
	}

	enjoyerIDs := make([]int64, 0, len(rows))
	bundleIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		enjoyerIDs = append(enjoyerIDs, row.EnjoyerID)
		if row.ServiceBundleID != nil {
			bundleIDs = append(bundleIDs, *row.ServiceBundleID)
		}
	}

	statsMap, err := EnjoyerLinkUpStatsFor(ctx, enjoyerIDs)
	if err != nil {
		return nil, err
	}

	ratingsMap, err := RatingAggregatesForUsers(ctx, enjoyerIDs)
	if err != nil {
		return nil, err
	}

	bundlesMap, err := LoadServiceBundlesByID(ctx, bundleIDs)
	if err != nil {
		return nil, err
	}

	items := make([]IncomingPokeItem, 0, len(rows))
	for _, row := range rows {
		status := row.Status
		if status == models.PokePending && !row.ExpiresAt.After(now) {
			status = models.PokeExpired
		}

		age := 0
		if row.DateOfBirth != nil {
			age = models.AgeAt(*row.DateOfBirth, now)
		}

		stats := statsMap[row.EnjoyerID]
		ratingAgg := ratingsMap[row.EnjoyerID]
		items = append(items, IncomingPokeItem{
			ID:                        row.ID,
			EnjoyerID:                 row.EnjoyerID,
			DisplayName:               row.DisplayName,
			Age:                       age,
			RatingAverage:             ratingAgg.Average,
			RatingCount:               ratingAgg.Count,
			CompletedLinkUpsCount:     stats.CompletedLinkUpsCount,
			EnRouteCancellationsCount: stats.EnRouteCancellationsCount,
			ServiceBundle:             OptionalServiceBundle(bundlesMap, row.ServiceBundleID),
			Note:                      row.Note,
			Status:                    status,
			ExpiresAt:                 row.ExpiresAt,
			RespondedAt:               row.RespondedAt,
			CreatedAt:                 row.CreatedAt,
			ConversationID:            row.ConversationID,
		})
	}

	return items, nil
}
