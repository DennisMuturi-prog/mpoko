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
	"go.laravel.com/str"

	"app/events"
	"app/models"
)

const (
	MinServiceNameRunes    = 2
	MaxServiceNameRunes    = 80
	MaxResolutionNoteRunes = 1000
	MinReviewNoteRunes     = 1
	MaxReviewNoteRunes     = 500
)

var (
	ErrAdminForbidden              = errors.New("admin: actor is not authorized")
	ErrServiceNameInvalid          = errors.New("admin: service name must be 2 to 80 characters")
	ErrServiceNameTaken            = errors.New("admin: service name or slug already exists")
	ErrServiceNotFound             = errors.New("admin: service not found")
	ErrReportNotFound              = errors.New("admin: report not found")
	ErrInvalidReportStatus         = errors.New("admin: report status must be resolved or dismissed")
	ErrResolutionNoteTooLong       = errors.New("admin: resolution note exceeds 1000 characters")
	ErrCannotSuspendSelf           = errors.New("admin: cannot suspend your own account")
	ErrVerificationNotInReview     = errors.New("admin: verification profile is not in needs_review state")
	ErrInvalidVerificationDecision = errors.New("admin: verification decision must be verified or rejected")
	ErrReviewNoteRequired          = errors.New("admin: verification review note is required")
	ErrReviewNoteTooLong           = errors.New("admin: verification review note exceeds 500 characters")
)

func AdminCreateService(ctx context.Context, name string) (models.Service, error) {
	trimmedName, slug, err := normalizeServiceNameAndSlug(name)
	if err != nil {
		return models.Service{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Service, error) {
		taken, err := serviceNameOrSlugTaken(ctx, trimmedName, slug, nil)
		if err != nil {
			return models.Service{}, err
		}
		if taken {
			return models.Service{}, ErrServiceNameTaken
		}

		maxOrder, err := db.Table("services").Max[*int](ctx, "sort_order")
		if err != nil {
			return models.Service{}, fmt.Errorf("query max service sort order: %w", err)
		}

		nextOrder := 1
		if maxOrder != nil {
			nextOrder = *maxOrder + 1
		}

		service := models.Service{
			Name:      trimmedName,
			Slug:      slug,
			Active:    true,
			SortOrder: nextOrder,
		}
		if err := model.Create(ctx, &service); err != nil {
			return models.Service{}, fmt.Errorf("create service: %w", err)
		}

		return service, nil
	})
}

func AdminUpdateService(ctx context.Context, serviceID int64, name string, active bool) (models.Service, error) {
	trimmedName, slug, err := normalizeServiceNameAndSlug(name)
	if err != nil {
		return models.Service{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Service, error) {
		service, err := model.Find[models.Service](ctx, serviceID)
		if err != nil {
			if db.IsNotFound(err) {
				return models.Service{}, ErrServiceNotFound
			}

			return models.Service{}, fmt.Errorf("load service %d: %w", serviceID, err)
		}

		taken, err := serviceNameOrSlugTaken(ctx, trimmedName, slug, &service.ID)
		if err != nil {
			return models.Service{}, err
		}
		if taken {
			return models.Service{}, ErrServiceNameTaken
		}

		if err := model.Update(ctx, &service, db.Values{
			"name":   trimmedName,
			"slug":   slug,
			"active": active,
		}); err != nil {
			return models.Service{}, fmt.Errorf("update service %d: %w", serviceID, err)
		}

		if !active {
			now := date.Now(ctx).UTC()
			coverSub := db.Table("gallery_photos as gp").
				WhereColumn("gp.sex_worker_profile_id", "=", "sex_worker_profiles.id").
				WhereEq("gp.is_cover", true)
			activeServiceSub := db.Table("worker_services as ws").
				Join("services as s", "s.id", "=", "ws.service_id").
				WhereColumn("ws.sex_worker_profile_id", "=", "sex_worker_profiles.id").
				WhereEq("ws.active", true).
				WhereGt("ws.rate_kes", 0).
				WhereEq("s.active", true)

			if _, err := db.Table("sex_worker_profiles").
				WhereEq("availability", models.AvailabilityOnline).
				WhereGroup(func(q *db.Query) *db.Query {
					return q.WhereNotExists(coverSub).
						OrWhereGroup(func(inner *db.Query) *db.Query {
							return inner.WhereNotExists(activeServiceSub)
						})
				}).
				Update(ctx, db.Values{
					"availability": models.AvailabilityOffline,
					"presence_lat": nil,
					"presence_lng": nil,
					"last_seen_at": nil,
					"updated_at":   now,
				}); err != nil {
				return models.Service{}, fmt.Errorf("flip incomplete online sex workers offline: %w", err)
			}
		}

		return service, nil
	})
}

func AdminReviewReport(
	ctx context.Context,
	admin *models.User,
	reportID int64,
	status models.ReportStatus,
	resolutionNote string,
) (models.Report, error) {
	if admin == nil || !admin.IsAdmin || admin.IsSuspended() {
		return models.Report{}, ErrAdminForbidden
	}
	if status != models.ReportStatusResolved && status != models.ReportStatusDismissed {
		return models.Report{}, ErrInvalidReportStatus
	}

	trimmedNote := strings.TrimSpace(resolutionNote)
	if utf8.RuneCountInString(trimmedNote) > MaxResolutionNoteRunes {
		return models.Report{}, ErrResolutionNoteTooLong
	}

	report, err := model.Find[models.Report](ctx, reportID)
	if err != nil {
		if db.IsNotFound(err) {
			return models.Report{}, ErrReportNotFound
		}

		return models.Report{}, fmt.Errorf("load report %d: %w", reportID, err)
	}

	now := date.Now(ctx).UTC()
	reviewerID := admin.ID
	if err := model.Update(ctx, &report, db.Values{
		"status":          status,
		"reviewed_by_id":  &reviewerID,
		"reviewed_at":     &now,
		"resolution_note": trimmedNote,
	}); err != nil {
		return models.Report{}, fmt.Errorf("update report %d review: %w", reportID, err)
	}

	return report, nil
}

func AdminSuspendUser(ctx context.Context, admin *models.User, targetUserID int64) (models.User, error) {
	if admin == nil || !admin.IsAdmin || admin.IsSuspended() {
		return models.User{}, ErrAdminForbidden
	}
	if admin.ID == targetUserID {
		return models.User{}, ErrCannotSuspendSelf
	}

	var target models.User
	var locationStoppedEvents []events.LinkUpLocationStopped
	var linkUpUpdatedEvents []events.LinkUpUpdated
	var pokeUpdatedEvents []events.PokeUpdated

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		target, err = model.Find[models.User](ctx, targetUserID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrNotFound
			}

			return fmt.Errorf("load target user %d for suspension: %w", targetUserID, err)
		}

		now := date.Now(ctx).UTC()
		adminID := admin.ID

		if err := model.Update(ctx, &target, db.Values{
			"suspended_at": &now,
		}); err != nil {
			return fmt.Errorf("suspend user %d: %w", targetUserID, err)
		}

		if _, err := db.Table("sex_worker_profiles").
			WhereEq("user_id", targetUserID).
			Update(ctx, db.Values{
				"availability": models.AvailabilityOffline,
				"presence_lat": nil,
				"presence_lng": nil,
				"last_seen_at": nil,
				"updated_at":   now,
			}); err != nil {
			return fmt.Errorf("force suspended sex worker %d offline: %w", targetUserID, err)
		}

		cancellableStatuses := []models.LinkUpStatus{
			models.LinkUpProposed,
			models.LinkUpConfirmed,
			models.LinkUpEnRoute,
			models.LinkUpArrived,
		}

		linkUps, err := model.Query[models.LinkUp]().
			WhereGroup(func(q *model.Builder[models.LinkUp]) *model.Builder[models.LinkUp] {
				return q.WhereEq("worker_id", targetUserID).OrWhereEq("enjoyer_id", targetUserID)
			}).
			WhereIn("status", cancellableStatuses).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return fmt.Errorf("load link-ups for suspension cascade: %w", err)
		}

		cancelledLinkUps := make([]models.LinkUp, 0, len(linkUps))
		for _, lu := range linkUps {
			wasActive := lu.IsActive()
			hadLocation := hasEphemeralLocation(lu)

			updates := db.Values{
				"status":          models.LinkUpCancelled,
				"cancelled_by_id": &adminID,
				"cancelled_at":    &now,
			}
			maps.Copy(updates, clearEphemeralLocationFields())
			if err := model.Update(ctx, &lu, updates); err != nil {
				return fmt.Errorf("cancel link-up %d on suspension: %w", lu.ID, err)
			}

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
				return fmt.Errorf("release busy sex worker %d on suspension: %w", lu.WorkerID, err)
			}

			if wasActive || hadLocation {
				locationStoppedEvents = append(locationStoppedEvents, events.LinkUpLocationStopped{
					LinkUpID:       lu.ID,
					ConversationID: lu.ConversationID,
					Reason:         "suspended",
				})
			}

			cancelledLinkUps = append(cancelledLinkUps, lu)
		}

		for _, lu := range cancelledLinkUps {
			evt, err := loadLinkUpUpdatedEvent(ctx, lu)
			if err != nil {
				return err
			}
			linkUpUpdatedEvents = append(linkUpUpdatedEvents, evt)
		}

		pendingPokes, err := model.Query[models.Poke]().
			WhereGroup(func(q *model.Builder[models.Poke]) *model.Builder[models.Poke] {
				return q.WhereEq("worker_id", targetUserID).OrWhereEq("enjoyer_id", targetUserID)
			}).
			WhereEq("status", models.PokePending).
			OrderBy("id").
			Get(ctx)
		if err != nil {
			return fmt.Errorf("load pending pokes for suspension cascade: %w", err)
		}

		for _, poke := range pendingPokes {
			if err := model.Update(ctx, &poke, db.Values{
				"status":       models.PokeExpired,
				"responded_at": &now,
			}); err != nil {
				return fmt.Errorf("expire poke %d on suspension: %w", poke.ID, err)
			}

			pokeUpdatedEvents = append(pokeUpdatedEvents, events.PokeUpdated{
				ID:          poke.ID,
				WorkerID:    poke.WorkerID,
				EnjoyerID:   poke.EnjoyerID,
				Status:      models.PokeExpired,
				RespondedAt: poke.RespondedAt,
			})
		}

		if _, err := db.Table("sessions").WhereEq("user_id", targetUserID).Delete(ctx); err != nil {
			return fmt.Errorf("clear sessions for suspended user %d: %w", targetUserID, err)
		}

		return nil
	})
	if err != nil {
		return models.User{}, err
	}

	for _, evt := range locationStoppedEvents {
		if err := event.Dispatch(ctx, evt); err != nil {
			return target, fmt.Errorf("dispatch link-up location stopped on suspension: %w", err)
		}
	}
	for _, evt := range linkUpUpdatedEvents {
		if err := event.Dispatch(ctx, evt); err != nil {
			return target, fmt.Errorf("dispatch link-up updated on suspension: %w", err)
		}
	}
	for _, evt := range pokeUpdatedEvents {
		if err := event.Dispatch(ctx, evt); err != nil {
			return target, fmt.Errorf("dispatch poke updated on suspension: %w", err)
		}
	}

	return target, nil
}

func AdminUnsuspendUser(ctx context.Context, admin *models.User, targetUserID int64) (models.User, error) {
	if admin == nil || !admin.IsAdmin || admin.IsSuspended() {
		return models.User{}, ErrAdminForbidden
	}

	target, err := model.Find[models.User](ctx, targetUserID)
	if err != nil {
		if db.IsNotFound(err) {
			return models.User{}, ErrNotFound
		}

		return models.User{}, fmt.Errorf("load target user %d for unsuspension: %w", targetUserID, err)
	}

	if err := model.Update(ctx, &target, db.Values{
		"suspended_at": nil,
	}); err != nil {
		return models.User{}, fmt.Errorf("unsuspend user %d: %w", targetUserID, err)
	}

	return target, nil
}

func AdminReviewVerification(
	ctx context.Context,
	admin *models.User,
	profileID int64,
	decision models.VerificationStatus,
	note string,
) (models.VerificationReview, error) {
	if admin == nil || !admin.IsAdmin || admin.IsSuspended() {
		return models.VerificationReview{}, ErrAdminForbidden
	}
	if decision != models.VerificationVerified && decision != models.VerificationRejected {
		return models.VerificationReview{}, ErrInvalidVerificationDecision
	}

	trimmedNote := strings.TrimSpace(note)
	noteRunes := utf8.RuneCountInString(trimmedNote)
	if noteRunes < MinReviewNoteRunes {
		return models.VerificationReview{}, ErrReviewNoteRequired
	}
	if noteRunes > MaxReviewNoteRunes {
		return models.VerificationReview{}, ErrReviewNoteTooLong
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.VerificationReview, error) {
		profile, err := model.Find[models.SexWorkerProfile](ctx, profileID)
		if err != nil {
			if db.IsNotFound(err) {
				return models.VerificationReview{}, ErrVerificationProfileNotFound
			}

			return models.VerificationReview{}, fmt.Errorf("load sex worker profile %d: %w", profileID, err)
		}

		if profile.VerificationStatus != models.VerificationNeedsReview || profile.VerificationLockedUnderage {
			return models.VerificationReview{}, ErrVerificationNotInReview
		}

		now := date.Now(ctx).UTC()
		updates := db.Values{
			"verification_status": decision,
		}
		if decision == models.VerificationVerified {
			updates["verified_at"] = &now
		}

		if err := model.Update(ctx, &profile, updates); err != nil {
			return models.VerificationReview{}, fmt.Errorf("update sex worker profile %d verification: %w", profileID, err)
		}

		review := models.VerificationReview{
			SexWorkerProfileID: profile.ID,
			ReviewerID:         admin.ID,
			Decision:           decision,
			Note:               trimmedNote,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		if err := model.Create(ctx, &review); err != nil {
			return models.VerificationReview{}, fmt.Errorf("create verification review for profile %d: %w", profileID, err)
		}

		return review, nil
	})
}

func normalizeServiceNameAndSlug(name string) (string, string, error) {
	trimmed := strings.TrimSpace(name)
	length := utf8.RuneCountInString(trimmed)
	if length < MinServiceNameRunes || length > MaxServiceNameRunes {
		return "", "", ErrServiceNameInvalid
	}

	slug := str.Slug(str.ASCII(trimmed))
	if slug == "" {
		return "", "", ErrServiceNameInvalid
	}

	return trimmed, slug, nil
}

func serviceNameOrSlugTaken(ctx context.Context, name, slug string, excludeID *int64) (bool, error) {
	query := db.Table("services").
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereRaw("lower(name) = ?", strings.ToLower(name)).OrWhereEq("slug", slug)
		})
	if excludeID != nil {
		query = query.WhereNe("id", *excludeID)
	}

	exists, err := query.Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("check duplicate service name or slug: %w", err)
	}

	return exists, nil
}
