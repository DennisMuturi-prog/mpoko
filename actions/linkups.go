package actions

import (
	"context"
	"errors"
	"fmt"
	"maps"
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
	MaxLinkUpMeetingNoteRunes = 500
	LinkUpAutoCompleteAfter   = 6 * time.Hour
	ConversationGraceDuration = 24 * time.Hour
)

var (
	ErrLinkUpNotFound              = errors.New("link_ups: link-up not found")
	ErrLinkUpForbidden             = errors.New("link_ups: not authorized for this link-up")
	ErrLinkUpInvalidTransition     = errors.New("link_ups: invalid link-up status transition")
	ErrLinkUpLocationRequired      = errors.New("link_ups: sex enjoyer must share location before marking en route")
	ErrLinkUpRateInvalid           = errors.New("link_ups: agreed KES rate must be positive")
	ErrLinkUpMeetingNoteTooLong    = errors.New("link_ups: arrival note exceeds 500 characters")
	ErrConversationHasActiveLinkUp = errors.New("link_ups: conversation has an active link-up")
	ErrActiveLinkUpConflict        = errors.New("link_ups: participant already has an active link-up")
)

type EnjoyerLinkUpStats struct {
	CompletedLinkUpsCount     int
	EnRouteCancellationsCount int
}

type enjoyerLinkUpStatsRow struct {
	EnjoyerID                 int64 `db:"enjoyer_id"`
	CompletedLinkUpsCount     int   `db:"completed_link_ups_count"`
	EnRouteCancellationsCount int   `db:"en_route_cancellations_count"`
}

func EnjoyerLinkUpStatsFor(ctx context.Context, enjoyerIDs []int64) (map[int64]EnjoyerLinkUpStats, error) {
	result := make(map[int64]EnjoyerLinkUpStats, len(enjoyerIDs))
	if len(enjoyerIDs) == 0 {
		return result, nil
	}

	uniqueIDs := make([]int64, 0, len(enjoyerIDs))
	seen := make(map[int64]struct{}, len(enjoyerIDs))
	for _, id := range enjoyerIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}

	rows, err := db.Select[enjoyerLinkUpStatsRow](ctx, `
		select
			enjoyer_id,
			coalesce(sum(case when status = ? then 1 else 0 end), 0) as completed_link_ups_count,
			coalesce(sum(case when status = ? and cancelled_while_en_route = true then 1 else 0 end), 0) as en_route_cancellations_count
		from link_ups
		where enjoyer_id in (?)
		group by enjoyer_id
	`, models.LinkUpCompleted, models.LinkUpCancelled, db.In(uniqueIDs))
	if err != nil {
		return nil, fmt.Errorf("load enjoyer link-up stats: %w", err)
	}

	for _, row := range rows {
		result[row.EnjoyerID] = EnjoyerLinkUpStats{
			CompletedLinkUpsCount:     row.CompletedLinkUpsCount,
			EnRouteCancellationsCount: row.EnRouteCancellationsCount,
		}
	}

	return result, nil
}

func ProposeLinkUp(
	ctx context.Context,
	proposer *models.User,
	conversationID int64,
	serviceIDs []int64,
	agreedRateKES int,
	meetingNote string,
) (models.LinkUp, error) {
	if proposer == nil || proposer.IsSuspended() {
		return models.LinkUp{}, ErrLinkUpForbidden
	}
	if agreedRateKES <= 0 {
		return models.LinkUp{}, ErrLinkUpRateInvalid
	}

	trimmedNote := strings.TrimSpace(meetingNote)
	if utf8.RuneCountInString(trimmedNote) > MaxLinkUpMeetingNoteRunes {
		return models.LinkUp{}, ErrLinkUpMeetingNoteTooLong
	}

	var created models.LinkUp
	var evt events.LinkUpUpdated
	var withdrawnEvents []events.LinkUpUpdated

	err := db.Transaction(ctx, func(ctx context.Context) error {
		conv, err := model.Find[models.Conversation](ctx, conversationID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrConversationNotFound
			}

			return fmt.Errorf("load conversation: %w", err)
		}

		if !conv.IsParticipant(proposer.ID) {
			return ErrLinkUpForbidden
		}
		blocked, err := IsBlockedBetween(ctx, conv.WorkerID, conv.EnjoyerID)
		if err != nil {
			return err
		}
		if blocked || conv.Status == models.ConversationBlocked {
			return ErrUserBlocked
		}
		if conv.Status != models.ConversationOpen {
			return ErrConversationClosed
		}

		hasActive, err := conversationHasActiveLinkUp(ctx, conv.ID)
		if err != nil {
			return err
		}
		if hasActive {
			return ErrConversationHasActiveLinkUp
		}

		bundle, bundleSummary, err := CreateServiceBundle(ctx, conv.WorkerID, serviceIDs)
		if err != nil {
			return err
		}

		now := date.Now(ctx).UTC()
		priorProposed, err := model.Query[models.LinkUp]().
			WhereEq("conversation_id", conv.ID).
			WhereEq("status", models.LinkUpProposed).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return fmt.Errorf("load prior proposed link-up: %w", err)
		}

		for i := range priorProposed {
			if err := model.Update(ctx, &priorProposed[i], db.Values{
				"status":     models.LinkUpWithdrawn,
				"updated_at": now,
			}); err != nil {
				return fmt.Errorf("withdraw prior proposed link-up: %w", err)
			}
		}

		created = models.LinkUp{
			ConversationID:  conv.ID,
			ProposerID:      proposer.ID,
			WorkerID:        conv.WorkerID,
			EnjoyerID:       conv.EnjoyerID,
			ServiceBundleID: bundle.ID,
			AgreedRateKES:   agreedRateKES,
			MeetingNote:     trimmedNote,
			Status:          models.LinkUpProposed,
		}
		if err := model.Create(ctx, &created); err != nil {
			return fmt.Errorf("create proposed link-up: %w", err)
		}

		if err := model.Update(ctx, &conv, db.Values{
			"updated_at": now,
		}); err != nil {
			return fmt.Errorf("touch conversation timestamp: %w", err)
		}

		workerAvailability, err := workerAvailabilityFor(ctx, conv.WorkerID)
		if err != nil {
			return err
		}

		withdrawnEvents, err = buildLinkUpUpdatedEvents(ctx, priorProposed, &workerAvailability, conv.GraceClosesAt)
		if err != nil {
			return err
		}

		evt = buildLinkUpUpdatedEvent(created, bundleSummary, workerAvailability, conv.GraceClosesAt)

		return nil
	})
	if err != nil {
		return models.LinkUp{}, err
	}

	for _, withdrawnEvt := range withdrawnEvents {
		if err := event.Dispatch(ctx, withdrawnEvt); err != nil {
			return created, fmt.Errorf("dispatch auto-withdrawn link-up event: %w", err)
		}
	}

	if err := event.Dispatch(ctx, evt); err != nil {
		return created, fmt.Errorf("dispatch link-up proposed event: %w", err)
	}

	return created, nil
}

func WithdrawLinkUp(ctx context.Context, actor *models.User, linkUpID int64) (models.LinkUp, error) {
	if actor == nil || actor.IsSuspended() {
		return models.LinkUp{}, ErrLinkUpForbidden
	}

	var linkUp models.LinkUp
	var evt events.LinkUpUpdated

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		linkUp, err = model.Find[models.LinkUp](ctx, linkUpID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrLinkUpNotFound
			}

			return fmt.Errorf("load link-up: %w", err)
		}

		if linkUp.ProposerID != actor.ID {
			return ErrLinkUpForbidden
		}
		if linkUp.Status != models.LinkUpProposed {
			return ErrLinkUpInvalidTransition
		}

		if err := model.Update(ctx, &linkUp, db.Values{
			"status": models.LinkUpWithdrawn,
		}); err != nil {
			return fmt.Errorf("withdraw link-up: %w", err)
		}

		evt, err = loadLinkUpUpdatedEvent(ctx, linkUp)

		return err
	})
	if err != nil {
		return models.LinkUp{}, err
	}

	if err := event.Dispatch(ctx, evt); err != nil {
		return linkUp, fmt.Errorf("dispatch link-up withdrawn event: %w", err)
	}

	return linkUp, nil
}

func DeclineLinkUp(ctx context.Context, actor *models.User, linkUpID int64) (models.LinkUp, error) {
	if actor == nil || actor.IsSuspended() {
		return models.LinkUp{}, ErrLinkUpForbidden
	}

	var linkUp models.LinkUp
	var evt events.LinkUpUpdated

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		linkUp, err = model.Find[models.LinkUp](ctx, linkUpID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrLinkUpNotFound
			}

			return fmt.Errorf("load link-up: %w", err)
		}

		if !linkUp.IsParticipant(actor.ID) || actor.ID == linkUp.ProposerID {
			return ErrLinkUpForbidden
		}
		if linkUp.Status != models.LinkUpProposed {
			return ErrLinkUpInvalidTransition
		}

		if err := model.Update(ctx, &linkUp, db.Values{
			"status": models.LinkUpDeclined,
		}); err != nil {
			return fmt.Errorf("decline link-up: %w", err)
		}

		evt, err = loadLinkUpUpdatedEvent(ctx, linkUp)

		return err
	})
	if err != nil {
		return models.LinkUp{}, err
	}

	if err := event.Dispatch(ctx, evt); err != nil {
		return linkUp, fmt.Errorf("dispatch link-up declined event: %w", err)
	}

	return linkUp, nil
}

func ConfirmLinkUp(ctx context.Context, actor *models.User, linkUpID int64) (models.LinkUp, error) {
	if actor == nil || actor.IsSuspended() {
		return models.LinkUp{}, ErrLinkUpForbidden
	}

	var linkUp models.LinkUp
	var linkUpEvt events.LinkUpUpdated
	var expiredPokeEvents []events.PokeUpdated

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		linkUp, err = model.Find[models.LinkUp](ctx, linkUpID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrLinkUpNotFound
			}

			return fmt.Errorf("load link-up: %w", err)
		}

		if !linkUp.IsParticipant(actor.ID) || actor.ID == linkUp.ProposerID {
			return ErrLinkUpForbidden
		}
		if linkUp.Status != models.LinkUpProposed {
			return ErrLinkUpInvalidTransition
		}

		conv, err := model.Find[models.Conversation](ctx, linkUp.ConversationID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrConversationNotFound
			}

			return fmt.Errorf("load conversation: %w", err)
		}
		blocked, err := IsBlockedBetween(ctx, conv.WorkerID, conv.EnjoyerID)
		if err != nil {
			return err
		}
		if blocked || conv.Status == models.ConversationBlocked {
			return ErrUserBlocked
		}
		if conv.Status != models.ConversationOpen {
			return ErrConversationClosed
		}

		workerBusy, err := model.Query[models.LinkUp]().
			WhereEq("worker_id", linkUp.WorkerID).
			WhereIn("status", models.ActiveLinkUpStatuses).
			Exists(ctx)
		if err != nil {
			return fmt.Errorf("check worker active link-up: %w", err)
		}
		if workerBusy {
			return ErrActiveLinkUpConflict
		}

		enjoyerBusy, err := model.Query[models.LinkUp]().
			WhereEq("enjoyer_id", linkUp.EnjoyerID).
			WhereIn("status", models.ActiveLinkUpStatuses).
			Exists(ctx)
		if err != nil {
			return fmt.Errorf("check enjoyer active link-up: %w", err)
		}
		if enjoyerBusy {
			return ErrActiveLinkUpConflict
		}

		now := date.Now(ctx).UTC()
		if err := model.Update(ctx, &linkUp, db.Values{
			"status":       models.LinkUpConfirmed,
			"confirmed_at": &now,
		}); err != nil {
			if db.IsUniqueViolation(err) {
				return ErrActiveLinkUpConflict
			}

			return fmt.Errorf("confirm link-up: %w", err)
		}

		if _, err := db.Table("sex_worker_profiles").
			WhereEq("user_id", linkUp.WorkerID).
			Update(ctx, db.Values{
				"availability": models.AvailabilityBusy,
				"presence_lat": nil,
				"presence_lng": nil,
				"last_seen_at": nil,
				"updated_at":   now,
			}); err != nil {
			return fmt.Errorf("set sex worker busy: %w", err)
		}

		if err := model.Update(ctx, &conv, db.Values{
			"grace_closes_at": nil,
			"updated_at":      now,
		}); err != nil {
			return fmt.Errorf("clear conversation grace window: %w", err)
		}

		pendingPokes, err := model.Query[models.Poke]().
			WhereEq("worker_id", linkUp.WorkerID).
			WhereEq("status", models.PokePending).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return fmt.Errorf("load pending pokes for busy sex worker: %w", err)
		}

		if len(pendingPokes) > 0 {
			pokeIDs := make([]int64, 0, len(pendingPokes))
			for _, p := range pendingPokes {
				pokeIDs = append(pokeIDs, p.ID)
			}

			if _, err := db.Table("pokes").
				WhereIn("id", pokeIDs).
				Update(ctx, db.Values{
					"status":       models.PokeExpired,
					"responded_at": now,
					"updated_at":   now,
				}); err != nil {
				return fmt.Errorf("expire pending pokes on link-up confirmation: %w", err)
			}

			expiredAt := now
			expiredPokeEvents = make([]events.PokeUpdated, 0, len(pendingPokes))
			for _, p := range pendingPokes {
				expiredPokeEvents = append(expiredPokeEvents, events.PokeUpdated{
					ID:          p.ID,
					WorkerID:    p.WorkerID,
					EnjoyerID:   p.EnjoyerID,
					Status:      models.PokeExpired,
					RespondedAt: &expiredAt,
				})
			}
		}

		serviceBundle, err := LoadServiceBundle(ctx, linkUp.ServiceBundleID)
		if err != nil {
			return err
		}

		linkUpEvt = buildLinkUpUpdatedEvent(linkUp, serviceBundle, models.AvailabilityBusy, nil)

		return nil
	})
	if err != nil {
		return models.LinkUp{}, err
	}

	if err := event.Dispatch(ctx, linkUpEvt); err != nil {
		return linkUp, fmt.Errorf("dispatch link-up confirmed event: %w", err)
	}
	for _, pokeEvt := range expiredPokeEvents {
		if err := event.Dispatch(ctx, pokeEvt); err != nil {
			return linkUp, fmt.Errorf("dispatch expired poke event: %w", err)
		}
	}

	return linkUp, nil
}

func MarkLinkUpEnRoute(ctx context.Context, worker *models.User, linkUpID int64) (models.LinkUp, error) {
	if worker == nil || worker.IsSuspended() {
		return models.LinkUp{}, ErrLinkUpForbidden
	}

	var linkUp models.LinkUp
	var evt events.LinkUpUpdated

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		linkUp, err = model.Find[models.LinkUp](ctx, linkUpID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrLinkUpNotFound
			}

			return fmt.Errorf("load link-up: %w", err)
		}

		if linkUp.WorkerID != worker.ID {
			return ErrLinkUpForbidden
		}
		if linkUp.Status != models.LinkUpConfirmed {
			return ErrLinkUpInvalidTransition
		}
		if !linkUp.LocationSharingActive ||
			((linkUp.LiveLat == nil || linkUp.LiveLng == nil) &&
				(linkUp.FallbackPinLat == nil || linkUp.FallbackPinLng == nil)) {
			return ErrLinkUpLocationRequired
		}

		now := date.Now(ctx).UTC()
		if err := model.Update(ctx, &linkUp, db.Values{
			"status":      models.LinkUpEnRoute,
			"en_route_at": &now,
		}); err != nil {
			return fmt.Errorf("mark link-up en route: %w", err)
		}

		evt, err = loadLinkUpUpdatedEvent(ctx, linkUp)

		return err
	})
	if err != nil {
		return models.LinkUp{}, err
	}

	if err := event.Dispatch(ctx, evt); err != nil {
		return linkUp, fmt.Errorf("dispatch link-up en route event: %w", err)
	}

	return linkUp, nil
}

func MarkLinkUpArrived(ctx context.Context, actor *models.User, linkUpID int64) (models.LinkUp, error) {
	if actor == nil || actor.IsSuspended() {
		return models.LinkUp{}, ErrLinkUpForbidden
	}

	var linkUp models.LinkUp
	var evt events.LinkUpUpdated
	var stoppedEvt *events.LinkUpLocationStopped

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		linkUp, err = model.Find[models.LinkUp](ctx, linkUpID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrLinkUpNotFound
			}

			return fmt.Errorf("load link-up: %w", err)
		}

		if !linkUp.IsParticipant(actor.ID) {
			return ErrLinkUpForbidden
		}
		if linkUp.Status != models.LinkUpEnRoute {
			return ErrLinkUpInvalidTransition
		}

		hadLocation := hasEphemeralLocation(linkUp)
		now := date.Now(ctx).UTC()
		updates := db.Values{
			"status":     models.LinkUpArrived,
			"arrived_at": &now,
		}
		maps.Copy(updates, clearEphemeralLocationFields())
		if err := model.Update(ctx, &linkUp, updates); err != nil {
			return fmt.Errorf("mark link-up arrived: %w", err)
		}

		if hadLocation {
			stoppedEvt = &events.LinkUpLocationStopped{
				LinkUpID:       linkUp.ID,
				ConversationID: linkUp.ConversationID,
				Reason:         "arrived",
			}
		}

		evt, err = loadLinkUpUpdatedEvent(ctx, linkUp)

		return err
	})
	if err != nil {
		return models.LinkUp{}, err
	}

	if stoppedEvt != nil {
		if err := event.Dispatch(ctx, *stoppedEvt); err != nil {
			return linkUp, fmt.Errorf("dispatch link-up location stopped on arrival: %w", err)
		}
	}

	if err := event.Dispatch(ctx, evt); err != nil {
		return linkUp, fmt.Errorf("dispatch link-up arrived event: %w", err)
	}

	return linkUp, nil
}

func CompleteLinkUp(ctx context.Context, actor *models.User, linkUpID int64) (models.LinkUp, error) {
	if actor == nil || actor.IsSuspended() {
		return models.LinkUp{}, ErrLinkUpForbidden
	}

	var linkUp models.LinkUp
	var evt events.LinkUpUpdated

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		linkUp, err = model.Find[models.LinkUp](ctx, linkUpID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrLinkUpNotFound
			}

			return fmt.Errorf("load link-up: %w", err)
		}

		if !linkUp.IsParticipant(actor.ID) {
			return ErrLinkUpForbidden
		}
		if linkUp.Status != models.LinkUpArrived {
			return ErrLinkUpInvalidTransition
		}

		now := date.Now(ctx).UTC()
		evt, err = completeLinkUpInTx(ctx, &linkUp, now)

		return err
	})
	if err != nil {
		return models.LinkUp{}, err
	}

	if err := event.Dispatch(ctx, evt); err != nil {
		return linkUp, fmt.Errorf("dispatch link-up completed event: %w", err)
	}

	return linkUp, nil
}

func CancelLinkUp(ctx context.Context, actor *models.User, linkUpID int64) (models.LinkUp, error) {
	if actor == nil || actor.IsSuspended() {
		return models.LinkUp{}, ErrLinkUpForbidden
	}

	var linkUp models.LinkUp
	var evt events.LinkUpUpdated
	var stoppedEvt *events.LinkUpLocationStopped

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		linkUp, err = model.Find[models.LinkUp](ctx, linkUpID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrLinkUpNotFound
			}

			return fmt.Errorf("load link-up: %w", err)
		}

		if !linkUp.IsParticipant(actor.ID) {
			return ErrLinkUpForbidden
		}
		if linkUp.Status != models.LinkUpConfirmed && linkUp.Status != models.LinkUpEnRoute {
			return ErrLinkUpInvalidTransition
		}

		hadLocation := hasEphemeralLocation(linkUp)
		now := date.Now(ctx).UTC()
		graceClosesAt := now.Add(ConversationGraceDuration)
		cancelledWhileEnRoute := linkUp.Status == models.LinkUpEnRoute && actor.ID == linkUp.EnjoyerID
		actorID := actor.ID

		updates := db.Values{
			"status":                   models.LinkUpCancelled,
			"cancelled_at":             &now,
			"cancelled_by_id":          &actorID,
			"cancelled_while_en_route": cancelledWhileEnRoute,
		}
		maps.Copy(updates, clearEphemeralLocationFields())
		if err := model.Update(ctx, &linkUp, updates); err != nil {
			return fmt.Errorf("cancel link-up: %w", err)
		}

		if hadLocation {
			stoppedEvt = &events.LinkUpLocationStopped{
				LinkUpID:       linkUp.ID,
				ConversationID: linkUp.ConversationID,
				Reason:         "cancelled",
			}
		}

		if err := releaseWorkerToOfflineInTx(ctx, linkUp.WorkerID, now); err != nil {
			return err
		}

		if _, err := db.Table("conversations").
			WhereEq("id", linkUp.ConversationID).
			Update(ctx, db.Values{
				"grace_closes_at": graceClosesAt,
				"updated_at":      now,
			}); err != nil {
			return fmt.Errorf("set conversation grace window on cancellation: %w", err)
		}

		serviceBundle, err := LoadServiceBundle(ctx, linkUp.ServiceBundleID)
		if err != nil {
			return err
		}

		evt = buildLinkUpUpdatedEvent(linkUp, serviceBundle, models.AvailabilityOffline, &graceClosesAt)

		return nil
	})
	if err != nil {
		return models.LinkUp{}, err
	}

	if stoppedEvt != nil {
		if err := event.Dispatch(ctx, *stoppedEvt); err != nil {
			return linkUp, fmt.Errorf("dispatch link-up location stopped on cancellation: %w", err)
		}
	}

	if err := event.Dispatch(ctx, evt); err != nil {
		return linkUp, fmt.Errorf("dispatch link-up cancelled event: %w", err)
	}

	return linkUp, nil
}

func AutoCompleteArrivedLinkUps(ctx context.Context) (int64, error) {
	now := date.Now(ctx).UTC()
	cutoff := now.Add(-LinkUpAutoCompleteAfter)

	due, err := model.Query[models.LinkUp]().
		WhereEq("status", models.LinkUpArrived).
		WhereNotNull("arrived_at").
		WhereLe("arrived_at", cutoff).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return 0, fmt.Errorf("query arrived link-ups due for auto-completion: %w", err)
	}

	var completed int64
	for _, candidate := range due {
		var evt events.LinkUpUpdated
		var didComplete bool

		err := db.Transaction(ctx, func(ctx context.Context) error {
			linkUp, err := model.Find[models.LinkUp](ctx, candidate.ID)
			if err != nil {
				if db.IsNotFound(err) {
					return nil
				}

				return fmt.Errorf("reload arrived link-up %d: %w", candidate.ID, err)
			}
			if linkUp.Status != models.LinkUpArrived || linkUp.ArrivedAt == nil || linkUp.ArrivedAt.After(cutoff) {
				return nil
			}

			evt, err = completeLinkUpInTx(ctx, &linkUp, now)
			if err != nil {
				return err
			}
			didComplete = true

			return nil
		})
		if err != nil {
			return completed, err
		}

		if didComplete {
			completed++
			if err := event.Dispatch(ctx, evt); err != nil {
				return completed, fmt.Errorf("dispatch auto-completed link-up event: %w", err)
			}
		}
	}

	return completed, nil
}

func CloseGraceConversations(ctx context.Context) (int64, error) {
	now := date.Now(ctx).UTC()

	due, err := model.Query[models.Conversation]().
		WhereEq("status", models.ConversationOpen).
		WhereNotNull("grace_closes_at").
		WhereLe("grace_closes_at", now).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return 0, fmt.Errorf("query conversations past grace window: %w", err)
	}

	var closed int64
	for _, candidate := range due {
		var evt events.ConversationClosed
		var didClose bool

		err := db.Transaction(ctx, func(ctx context.Context) error {
			conv, err := model.Find[models.Conversation](ctx, candidate.ID)
			if err != nil {
				if db.IsNotFound(err) {
					return nil
				}

				return fmt.Errorf("reload grace conversation %d: %w", candidate.ID, err)
			}
			if conv.Status != models.ConversationOpen || conv.GraceClosesAt == nil || conv.GraceClosesAt.After(now) {
				return nil
			}

			hasActive, err := conversationHasActiveLinkUp(ctx, conv.ID)
			if err != nil {
				return err
			}
			if hasActive {
				return nil
			}

			if _, err := db.Table("link_ups").
				WhereEq("conversation_id", conv.ID).
				WhereEq("status", models.LinkUpProposed).
				Update(ctx, db.Values{
					"status":     models.LinkUpWithdrawn,
					"updated_at": now,
				}); err != nil {
				return fmt.Errorf("withdraw proposed link-up during grace close: %w", err)
			}

			if err := model.Update(ctx, &conv, db.Values{
				"status":    models.ConversationClosed,
				"closed_at": &now,
			}); err != nil {
				return fmt.Errorf("close conversation after grace window: %w", err)
			}

			evt = events.ConversationClosed{
				ConversationID: conv.ID,
				WorkerID:       conv.WorkerID,
				EnjoyerID:      conv.EnjoyerID,
				Status:         conv.Status,
				ClosedByID:     conv.ClosedByID,
				ClosedAt:       conv.ClosedAt,
			}
			didClose = true

			return nil
		})
		if err != nil {
			return closed, err
		}

		if didClose {
			closed++
			if err := event.Dispatch(ctx, evt); err != nil {
				return closed, fmt.Errorf("dispatch grace conversation closed event: %w", err)
			}
		}
	}

	return closed, nil
}

func completeLinkUpInTx(ctx context.Context, linkUp *models.LinkUp, now time.Time) (events.LinkUpUpdated, error) {
	graceClosesAt := now.Add(ConversationGraceDuration)

	updates := db.Values{
		"status":       models.LinkUpCompleted,
		"completed_at": &now,
	}
	maps.Copy(updates, clearEphemeralLocationFields())
	if err := model.Update(ctx, linkUp, updates); err != nil {
		return events.LinkUpUpdated{}, fmt.Errorf("complete link-up: %w", err)
	}

	if err := releaseWorkerToOfflineInTx(ctx, linkUp.WorkerID, now); err != nil {
		return events.LinkUpUpdated{}, err
	}

	if _, err := db.Table("conversations").
		WhereEq("id", linkUp.ConversationID).
		Update(ctx, db.Values{
			"grace_closes_at": graceClosesAt,
			"updated_at":      now,
		}); err != nil {
		return events.LinkUpUpdated{}, fmt.Errorf("set conversation grace window on completion: %w", err)
	}

	serviceBundle, err := LoadServiceBundle(ctx, linkUp.ServiceBundleID)
	if err != nil {
		return events.LinkUpUpdated{}, err
	}

	return buildLinkUpUpdatedEvent(*linkUp, serviceBundle, models.AvailabilityOffline, &graceClosesAt), nil
}

func releaseWorkerToOfflineInTx(ctx context.Context, workerID int64, now time.Time) error {
	if _, err := db.Table("sex_worker_profiles").
		WhereEq("user_id", workerID).
		Update(ctx, db.Values{
			"availability": models.AvailabilityOffline,
			"presence_lat": nil,
			"presence_lng": nil,
			"last_seen_at": nil,
			"updated_at":   now,
		}); err != nil {
		return fmt.Errorf("return sex worker to offline: %w", err)
	}

	return nil
}

func conversationHasActiveLinkUp(ctx context.Context, conversationID int64) (bool, error) {
	hasActive, err := model.Query[models.LinkUp]().
		WhereEq("conversation_id", conversationID).
		WhereIn("status", models.ActiveLinkUpStatuses).
		Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("check active link-up in conversation: %w", err)
	}

	return hasActive, nil
}

func loadLinkUpUpdatedEvent(ctx context.Context, linkUp models.LinkUp) (events.LinkUpUpdated, error) {
	serviceBundle, err := LoadServiceBundle(ctx, linkUp.ServiceBundleID)
	if err != nil {
		return events.LinkUpUpdated{}, err
	}

	availability, err := workerAvailabilityFor(ctx, linkUp.WorkerID)
	if err != nil {
		return events.LinkUpUpdated{}, err
	}

	conv, err := model.Find[models.Conversation](ctx, linkUp.ConversationID)
	if err != nil {
		return events.LinkUpUpdated{}, fmt.Errorf("load conversation for link-up event: %w", err)
	}

	return buildLinkUpUpdatedEvent(linkUp, serviceBundle, availability, conv.GraceClosesAt), nil
}

func workerAvailabilityFor(ctx context.Context, workerID int64) (models.WorkerAvailability, error) {
	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", workerID).
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return models.AvailabilityOffline, nil
		}

		return "", fmt.Errorf("load sex worker availability: %w", err)
	}

	return profile.Availability, nil
}

func buildLinkUpUpdatedEvents(
	ctx context.Context,
	linkUps []models.LinkUp,
	workerAvailability *models.WorkerAvailability,
	graceClosesAt *time.Time,
) ([]events.LinkUpUpdated, error) {
	if len(linkUps) == 0 {
		return nil, nil
	}

	bundleIDs := make([]int64, 0, len(linkUps))
	for _, lu := range linkUps {
		bundleIDs = append(bundleIDs, lu.ServiceBundleID)
	}
	bundlesByID, err := LoadServiceBundlesByID(ctx, bundleIDs)
	if err != nil {
		return nil, err
	}

	availByWorker := make(map[int64]models.WorkerAvailability)
	evts := make([]events.LinkUpUpdated, 0, len(linkUps))
	for _, lu := range linkUps {
		serviceBundle, ok := bundlesByID[lu.ServiceBundleID]
		if !ok {
			return nil, fmt.Errorf("service bundle %d not found for link-up %d", lu.ServiceBundleID, lu.ID)
		}

		var availability models.WorkerAvailability
		if workerAvailability != nil {
			availability = *workerAvailability
		} else if cached, ok := availByWorker[lu.WorkerID]; ok {
			availability = cached
		} else {
			loaded, err := workerAvailabilityFor(ctx, lu.WorkerID)
			if err != nil {
				return nil, err
			}
			availByWorker[lu.WorkerID] = loaded
			availability = loaded
		}

		evts = append(evts, buildLinkUpUpdatedEvent(lu, serviceBundle, availability, graceClosesAt))
	}

	return evts, nil
}

func buildLinkUpUpdatedEvent(
	linkUp models.LinkUp,
	serviceBundle models.ServiceBundleSummary,
	workerAvailability models.WorkerAvailability,
	graceClosesAt *time.Time,
) events.LinkUpUpdated {
	return events.LinkUpUpdated{
		ID:                        linkUp.ID,
		ConversationID:            linkUp.ConversationID,
		ProposerID:                linkUp.ProposerID,
		WorkerID:                  linkUp.WorkerID,
		EnjoyerID:                 linkUp.EnjoyerID,
		ServiceBundle:             serviceBundle,
		AgreedRateKES:             linkUp.AgreedRateKES,
		MeetingNote:               linkUp.MeetingNote,
		Status:                    linkUp.Status,
		CancelledByID:             linkUp.CancelledByID,
		CancelledWhileEnRoute:     linkUp.CancelledWhileEnRoute,
		ConfirmedAt:               linkUp.ConfirmedAt,
		EnRouteAt:                 linkUp.EnRouteAt,
		ArrivedAt:                 linkUp.ArrivedAt,
		CompletedAt:               linkUp.CompletedAt,
		CancelledAt:               linkUp.CancelledAt,
		LocationSharingActive:     linkUp.LocationSharingActive,
		LocationSharingStartedAt:  linkUp.LocationSharingStartedAt,
		CreatedAt:                 linkUp.CreatedAt,
		UpdatedAt:                 linkUp.UpdatedAt,
		WorkerAvailability:        workerAvailability,
		ConversationGraceClosesAt: graceClosesAt,
	}
}
