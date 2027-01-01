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
	PokeExpiryDuration  = 30 * time.Minute
	PokeDeclineCooldown = 24 * time.Hour
	MaxPokeNoteRunes    = 200
)

var (
	ErrPokeNoteTooLong         = errors.New("pokes: note exceeds 200 characters")
	ErrTargetWorkerNotFound    = errors.New("pokes: target sex worker not found")
	ErrTargetWorkerUnavailable = errors.New("pokes: target sex worker is not online")
	ErrInvalidWorkerService    = errors.New("pokes: selected service is not offered by this sex worker")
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

type workerServiceNameRow struct {
	Name string `db:"name"`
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

func SendPoke(ctx context.Context, enjoyer *models.User, workerUserID int64, serviceID *int64, note string) (models.Poke, error) {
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

	var serviceName *string
	if serviceID != nil {
		svcRow, err := db.Table("worker_services as ws").
			Join("services as s", "s.id", "=", "ws.service_id").
			Select("s.name as name").
			WhereEq("ws.sex_worker_profile_id", profile.ID).
			WhereEq("ws.service_id", *serviceID).
			WhereEq("ws.active", true).
			WhereGt("ws.rate_kes", 0).
			WhereEq("s.active", true).
			First[workerServiceNameRow](ctx)
		if err != nil {
			if db.IsNotFound(err) {
				return models.Poke{}, ErrInvalidWorkerService
			}

			return models.Poke{}, fmt.Errorf("validate target worker service: %w", err)
		}
		serviceName = &svcRow.Name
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

		created = models.Poke{
			EnjoyerID: enjoyer.ID,
			WorkerID:  target.ID,
			ServiceID: serviceID,
			Note:      trimmedNote,
			Status:    models.PokePending,
			ExpiresAt: now.Add(PokeExpiryDuration),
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
			ServiceID:                 created.ServiceID,
			ServiceName:               serviceName,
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

	affected, err := db.Table("pokes").
		WhereEq("status", models.PokePending).
		WhereLe("expires_at", now).
		Update(ctx, db.Values{
			"status":       models.PokeExpired,
			"responded_at": now,
			"updated_at":   now,
		})
	if err != nil {
		return 0, fmt.Errorf("expire pending pokes: %w", err)
	}

	return affected, nil
}
