package actions

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/events"
	"app/models"
)

const MaxReportDetailsRunes = 2000

var (
	ErrSafetyForbidden      = errors.New("safety: actor is not authorized")
	ErrCannotBlockSelf      = errors.New("safety: cannot block yourself")
	ErrCannotReportSelf     = errors.New("safety: cannot report yourself")
	ErrNotFound             = errors.New("safety: target user not found")
	ErrUserBlocked          = errors.New("safety: interaction is unavailable due to a block")
	ErrInvalidReportReason  = errors.New("safety: invalid report reason")
	ErrReportDetailsTooLong = errors.New("safety: report details exceed 2000 characters")
	ErrReportContextInvalid = errors.New("safety: report conversation or link-up context does not match participants")
)

type CreateReportInput struct {
	ReportedUserID int64
	Reason         models.ReportReason
	Details        string
	ConversationID *int64
	LinkUpID       *int64
	AlsoBlock      bool
}

func IsBlockedBetween(ctx context.Context, userA, userB int64) (bool, error) {
	if userA <= 0 || userB <= 0 || userA == userB {
		return false, nil
	}

	exists, err := db.Table("blocks").
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereEq("blocker_id", userA).WhereEq("blocked_id", userB)
		}).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereEq("blocker_id", userB).WhereEq("blocked_id", userA)
		}).
		Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("check block between users %d and %d: %w", userA, userB, err)
	}

	return exists, nil
}

func BlockUser(ctx context.Context, blocker *models.User, targetUserID int64) error {
	if blocker == nil || blocker.IsSuspended() {
		return ErrSafetyForbidden
	}
	if blocker.ID == targetUserID {
		return ErrCannotBlockSelf
	}

	if _, err := model.Find[models.User](ctx, targetUserID); err != nil {
		if db.IsNotFound(err) {
			return ErrNotFound
		}

		return fmt.Errorf("load target user for block: %w", err)
	}

	var locationStoppedEvents []events.LinkUpLocationStopped
	var linkUpUpdatedEvents []events.LinkUpUpdated
	var conversationClosedEvents []events.ConversationClosed
	var pokeUpdatedEvents []events.PokeUpdated

	err := db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx).UTC()
		blockerID := blocker.ID

		if _, err := db.Table("blocks").InsertOrIgnore(ctx, db.Values{
			"blocker_id": blockerID,
			"blocked_id": targetUserID,
			"created_at": now,
			"updated_at": now,
		}); err != nil {
			return fmt.Errorf("insert block record: %w", err)
		}

		cancellableStatuses := []models.LinkUpStatus{
			models.LinkUpProposed,
			models.LinkUpConfirmed,
			models.LinkUpEnRoute,
			models.LinkUpArrived,
		}

		linkUps, err := model.Query[models.LinkUp]().
			WhereGroup(func(q *model.Builder[models.LinkUp]) *model.Builder[models.LinkUp] {
				return q.WhereGroup(func(inner *model.Builder[models.LinkUp]) *model.Builder[models.LinkUp] {
					return inner.WhereEq("worker_id", blockerID).WhereEq("enjoyer_id", targetUserID)
				}).OrWhereGroup(func(inner *model.Builder[models.LinkUp]) *model.Builder[models.LinkUp] {
					return inner.WhereEq("worker_id", targetUserID).WhereEq("enjoyer_id", blockerID)
				})
			}).
			WhereIn("status", cancellableStatuses).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return fmt.Errorf("load link-ups for block cascade: %w", err)
		}

		cancelledLinkUps := make([]models.LinkUp, 0, len(linkUps))
		for _, lu := range linkUps {
			wasActive := lu.IsActive()
			hadLocation := hasEphemeralLocation(lu)

			updates := db.Values{
				"status":          models.LinkUpCancelled,
				"cancelled_by_id": &blockerID,
				"cancelled_at":    &now,
			}
			maps.Copy(updates, clearEphemeralLocationFields())
			if err := model.Update(ctx, &lu, updates); err != nil {
				return fmt.Errorf("cancel link-up %d on block: %w", lu.ID, err)
			}

			if wasActive {
				if _, err := db.Table("sex_worker_profiles").
					WhereEq("user_id", lu.WorkerID).
					WhereEq("availability", models.AvailabilityBusy).
					Update(ctx, db.Values{
						"availability": models.AvailabilityOffline,
						"presence_lat": nil,
						"presence_lng": nil,
						"last_seen_at": nil,
						"updated_at":   now,
					}); err != nil {
					return fmt.Errorf("return busy sex worker %d offline on block: %w", lu.WorkerID, err)
				}
			}

			if wasActive || hadLocation {
				locationStoppedEvents = append(locationStoppedEvents, events.LinkUpLocationStopped{
					LinkUpID:       lu.ID,
					ConversationID: lu.ConversationID,
					Reason:         "blocked",
				})
			}

			cancelledLinkUps = append(cancelledLinkUps, lu)
		}

		convs, err := model.Query[models.Conversation]().
			WhereGroup(func(q *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
				return q.WhereGroup(func(inner *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
					return inner.WhereEq("worker_id", blockerID).WhereEq("enjoyer_id", targetUserID)
				}).OrWhereGroup(func(inner *model.Builder[models.Conversation]) *model.Builder[models.Conversation] {
					return inner.WhereEq("worker_id", targetUserID).WhereEq("enjoyer_id", blockerID)
				})
			}).
			WhereNe("status", models.ConversationBlocked).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return fmt.Errorf("load conversations for block cascade: %w", err)
		}

		for _, conv := range convs {
			if err := model.Update(ctx, &conv, db.Values{
				"status":          models.ConversationBlocked,
				"closed_by_id":    &blockerID,
				"closed_at":       &now,
				"grace_closes_at": nil,
			}); err != nil {
				return fmt.Errorf("mark conversation %d blocked: %w", conv.ID, err)
			}

			conversationClosedEvents = append(conversationClosedEvents, events.ConversationClosed{
				ConversationID: conv.ID,
				WorkerID:       conv.WorkerID,
				EnjoyerID:      conv.EnjoyerID,
				Status:         models.ConversationBlocked,
				ClosedByID:     conv.ClosedByID,
				ClosedAt:       conv.ClosedAt,
			})
		}

		if len(cancelledLinkUps) > 0 {
			bundleIDs := make([]int64, 0, len(cancelledLinkUps))
			for _, lu := range cancelledLinkUps {
				bundleIDs = append(bundleIDs, lu.ServiceBundleID)
			}
			bundlesByID, err := LoadServiceBundlesByID(ctx, bundleIDs)
			if err != nil {
				return err
			}

			for _, lu := range cancelledLinkUps {
				serviceBundle, ok := bundlesByID[lu.ServiceBundleID]
				if !ok {
					return fmt.Errorf("service bundle %d not found for cancelled link-up %d", lu.ServiceBundleID, lu.ID)
				}
				availability, err := workerAvailabilityFor(ctx, lu.WorkerID)
				if err != nil {
					return err
				}
				linkUpUpdatedEvents = append(linkUpUpdatedEvents, buildLinkUpUpdatedEvent(lu, serviceBundle, availability, nil))
			}
		}

		pendingPokes, err := model.Query[models.Poke]().
			WhereGroup(func(q *model.Builder[models.Poke]) *model.Builder[models.Poke] {
				return q.WhereGroup(func(inner *model.Builder[models.Poke]) *model.Builder[models.Poke] {
					return inner.WhereEq("worker_id", blockerID).WhereEq("enjoyer_id", targetUserID)
				}).OrWhereGroup(func(inner *model.Builder[models.Poke]) *model.Builder[models.Poke] {
					return inner.WhereEq("worker_id", targetUserID).WhereEq("enjoyer_id", blockerID)
				})
			}).
			WhereEq("status", models.PokePending).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return fmt.Errorf("load pending pokes for block cascade: %w", err)
		}

		for _, poke := range pendingPokes {
			if err := model.Update(ctx, &poke, db.Values{
				"status":       models.PokeExpired,
				"responded_at": &now,
			}); err != nil {
				return fmt.Errorf("expire poke %d on block: %w", poke.ID, err)
			}

			pokeUpdatedEvents = append(pokeUpdatedEvents, events.PokeUpdated{
				ID:          poke.ID,
				WorkerID:    poke.WorkerID,
				EnjoyerID:   poke.EnjoyerID,
				Status:      models.PokeExpired,
				RespondedAt: poke.RespondedAt,
			})
		}

		return nil
	})
	if err != nil {
		return err
	}

	for _, evt := range locationStoppedEvents {
		if err := event.Dispatch(ctx, evt); err != nil {
			return fmt.Errorf("dispatch link-up location stopped on block: %w", err)
		}
	}
	for _, evt := range linkUpUpdatedEvents {
		if err := event.Dispatch(ctx, evt); err != nil {
			return fmt.Errorf("dispatch link-up updated on block: %w", err)
		}
	}
	for _, evt := range conversationClosedEvents {
		if err := event.Dispatch(ctx, evt); err != nil {
			return fmt.Errorf("dispatch conversation closed on block: %w", err)
		}
	}
	for _, evt := range pokeUpdatedEvents {
		if err := event.Dispatch(ctx, evt); err != nil {
			return fmt.Errorf("dispatch poke updated on block: %w", err)
		}
	}

	return nil
}

func CreateReport(ctx context.Context, reporter *models.User, input CreateReportInput) (*models.Report, error) {
	if reporter == nil || reporter.IsSuspended() {
		return nil, ErrSafetyForbidden
	}
	if reporter.ID == input.ReportedUserID {
		return nil, ErrCannotReportSelf
	}
	if !models.IsValidReportReason(input.Reason) {
		return nil, ErrInvalidReportReason
	}

	trimmedDetails := strings.TrimSpace(input.Details)
	if utf8.RuneCountInString(trimmedDetails) > MaxReportDetailsRunes {
		return nil, ErrReportDetailsTooLong
	}

	if _, err := model.Find[models.User](ctx, input.ReportedUserID); err != nil {
		if db.IsNotFound(err) {
			return nil, ErrNotFound
		}

		return nil, fmt.Errorf("load reported user: %w", err)
	}

	if input.ConversationID != nil {
		conv, err := model.Find[models.Conversation](ctx, *input.ConversationID)
		if err != nil {
			if db.IsNotFound(err) {
				return nil, ErrReportContextInvalid
			}

			return nil, fmt.Errorf("load report conversation: %w", err)
		}
		if !conv.IsParticipant(reporter.ID) || !conv.IsParticipant(input.ReportedUserID) {
			return nil, ErrReportContextInvalid
		}
	}

	if input.LinkUpID != nil {
		lu, err := model.Find[models.LinkUp](ctx, *input.LinkUpID)
		if err != nil {
			if db.IsNotFound(err) {
				return nil, ErrReportContextInvalid
			}

			return nil, fmt.Errorf("load report link-up: %w", err)
		}
		if !lu.IsParticipant(reporter.ID) || !lu.IsParticipant(input.ReportedUserID) {
			return nil, ErrReportContextInvalid
		}
		if input.ConversationID != nil && lu.ConversationID != *input.ConversationID {
			return nil, ErrReportContextInvalid
		}
	}

	report := models.Report{
		ReporterID:     reporter.ID,
		ReportedID:     input.ReportedUserID,
		ConversationID: input.ConversationID,
		LinkUpID:       input.LinkUpID,
		Reason:         input.Reason,
		Details:        trimmedDetails,
		Status:         models.ReportStatusOpen,
	}
	if err := model.Create(ctx, &report); err != nil {
		return nil, fmt.Errorf("create report: %w", err)
	}

	if input.AlsoBlock {
		if err := BlockUser(ctx, reporter, input.ReportedUserID); err != nil {
			return &report, err
		}
	}

	return &report, nil
}
