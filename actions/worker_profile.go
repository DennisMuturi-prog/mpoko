package actions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"app/models"
)

const MaxServiceNoteLength = 240

var (
	ErrInvalidService     = errors.New("worker services: unknown or inactive service")
	ErrInvalidServiceRate = errors.New("worker services: rate_kes must be a positive integer")
	ErrServiceNoteTooLong = errors.New("worker services: note exceeds maximum length")
)

type ValidationError struct {
	Err    error
	Fields validation.Errors
}

func (e *ValidationError) Error() string {
	return e.Err.Error()
}

func (e *ValidationError) Unwrap() error {
	return e.Err
}

type WorkerServiceItem struct {
	ServiceID int64  `json:"service_id"`
	Enabled   bool   `json:"enabled"`
	RateKES   int    `json:"rate_kes"`
	Note      string `json:"note"`
}

func UpdateWorkerProfile(ctx context.Context, user *models.User, displayName, bio string) (models.SexWorkerProfile, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.SexWorkerProfile, error) {
		profile, err := model.Query[models.SexWorkerProfile]().
			WhereEq("user_id", user.ID).
			First(ctx)
		if err != nil {
			return models.SexWorkerProfile{}, fmt.Errorf("load sex worker profile: %w", err)
		}

		// Keep users.name aligned with display_name so legal names are never stored or exposed.
		if err := model.Update(ctx, user, db.Values{
			"name":         displayName,
			"display_name": displayName,
		}); err != nil {
			return models.SexWorkerProfile{}, fmt.Errorf("update user display name: %w", err)
		}

		if err := model.Update(ctx, &profile, db.Values{
			"bio": bio,
		}); err != nil {
			return models.SexWorkerProfile{}, fmt.Errorf("update sex worker bio: %w", err)
		}

		return profile, nil
	})
}

func SyncWorkerServices(ctx context.Context, profile *models.SexWorkerProfile, items []WorkerServiceItem) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		activeServices, err := model.Query[models.Service]().
			WhereEq("active", true).
			Get(ctx)
		if err != nil {
			return fmt.Errorf("load active services: %w", err)
		}

		allowed := make(map[int64]struct{}, len(activeServices))
		for _, svc := range activeServices {
			allowed[svc.ID] = struct{}{}
		}

		var invalid validation.Errors
		var firstErr error
		seen := make(map[int64]struct{}, len(items))
		enabledItems := make([]WorkerServiceItem, 0, len(items))

		recordErr := func(sentinel error, field, message string) {
			if firstErr == nil {
				firstErr = sentinel
			}
			invalid.Add(field, message)
		}

		for i, item := range items {
			if _, ok := allowed[item.ServiceID]; !ok {
				recordErr(ErrInvalidService, fmt.Sprintf("services.%d.service_id", i), "Selected Service is unavailable.")
				continue
			}

			if _, dup := seen[item.ServiceID]; dup {
				recordErr(ErrInvalidService, fmt.Sprintf("services.%d.service_id", i), "Each Service can only be listed once.")
				continue
			}
			seen[item.ServiceID] = struct{}{}

			if !item.Enabled {
				continue
			}

			if item.RateKES <= 0 {
				recordErr(ErrInvalidServiceRate, fmt.Sprintf("services.%d.rate_kes", i), "Rate must be a positive KES amount.")
			}

			note := strings.TrimSpace(item.Note)
			if utf8.RuneCountInString(note) > MaxServiceNoteLength {
				recordErr(ErrServiceNoteTooLong, fmt.Sprintf("services.%d.note", i), fmt.Sprintf("Note may not exceed %d characters.", MaxServiceNoteLength))
			}

			item.Note = note
			enabledItems = append(enabledItems, item)
		}

		if len(invalid) > 0 {
			return &ValidationError{Err: firstErr, Fields: invalid}
		}

		enabledIDs := make([]int64, 0, len(enabledItems))
		for _, item := range enabledItems {
			enabledIDs = append(enabledIDs, item.ServiceID)
			_, _, err := model.UpdateOrCreate[models.WorkerService](ctx,
				db.Values{
					"sex_worker_profile_id": profile.ID,
					"service_id":            item.ServiceID,
				},
				db.Values{
					"rate_kes": item.RateKES,
					"note":     item.Note,
					"active":   true,
				},
			)
			if err != nil {
				return fmt.Errorf("upsert worker service %d: %w", item.ServiceID, err)
			}
		}

		deleteQuery := model.Query[models.WorkerService]().
			WhereEq("sex_worker_profile_id", profile.ID)
		if len(enabledIDs) > 0 {
			deleteQuery = deleteQuery.WhereNotIn("service_id", enabledIDs)
		}

		if _, err := deleteQuery.Delete(ctx); err != nil {
			return fmt.Errorf("remove disabled worker services: %w", err)
		}

		if err := enforceOnlineProfileCompletenessInTx(ctx, profile.ID); err != nil {
			return err
		}

		return nil
	})
}
