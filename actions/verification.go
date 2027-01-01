package actions

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/support/verification"
)

var (
	ErrUnderageLocked              = errors.New("verification: permanently locked under 18")
	ErrVerificationNotStartable    = errors.New("verification: cannot start from current status")
	ErrVerificationProfileNotFound = errors.New("verification: profile not found for provider reference")
)

func StartVerification(ctx context.Context, user *models.User, callbackURL string) (string, error) {
	if user == nil || !user.IsSexWorker() {
		return "", ErrVerificationNotStartable
	}

	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", user.ID).
		First(ctx)
	if err != nil {
		return "", fmt.Errorf("load sex worker profile: %w", err)
	}

	if profile.VerificationLockedUnderage {
		return "", ErrUnderageLocked
	}

	switch profile.VerificationStatus {
	case models.VerificationUnverified, models.VerificationRejected:
	default:
		return "", ErrVerificationNotStartable
	}

	session, err := services.From(ctx).Verification.CreateSession(ctx, verification.SessionRequest{
		UserID:      user.ID,
		CallbackURL: callbackURL,
	})
	if err != nil {
		return "", fmt.Errorf("create verification session: %w", err)
	}

	ref := session.ProviderRef
	err = model.Update(ctx, &profile, db.Values{
		"verification_provider_ref": &ref,
		"verification_status":       models.VerificationPending,
	})
	if err != nil {
		return "", fmt.Errorf("save pending verification: %w", err)
	}

	return session.HostedURL, nil
}

func ApplyVerificationWebhook(ctx context.Context, decision verification.WebhookDecision) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		profile, err := model.Query[models.SexWorkerProfile]().
			WhereEq("verification_provider_ref", decision.ProviderRef).
			First(ctx)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrVerificationProfileNotFound
			}

			return fmt.Errorf("find profile by provider ref: %w", err)
		}

		if decision.Underage {
			return model.Update(ctx, &profile, db.Values{
				"verification_status":          models.VerificationRejected,
				"verification_locked_underage": true,
				"verified_at":                  nil,
				"verified_birth_year":          nil,
				"availability":                 models.AvailabilityOffline,
				"presence_lat":                 nil,
				"presence_lng":                 nil,
			})
		}

		if profile.VerificationLockedUnderage {
			return nil
		}

		switch decision.Status {
		case verification.DecisionPending:
			return nil

		case verification.DecisionVerified:
			if profile.VerificationStatus == models.VerificationVerified {
				return nil
			}
			if profile.VerificationStatus != models.VerificationPending &&
				profile.VerificationStatus != models.VerificationNeedsReview {
				return nil
			}

			now := date.Now(ctx).UTC()
			return model.Update(ctx, &profile, db.Values{
				"verification_status": models.VerificationVerified,
				"verified_at":         &now,
				"verified_birth_year": decision.VerifiedBirthYear,
			})

		case verification.DecisionNeedsReview:
			if profile.VerificationStatus != models.VerificationPending {
				return nil
			}

			return model.Update(ctx, &profile, db.Values{
				"verification_status": models.VerificationNeedsReview,
			})

		case verification.DecisionRejected:
			if profile.VerificationStatus != models.VerificationPending &&
				profile.VerificationStatus != models.VerificationNeedsReview {
				return nil
			}

			return model.Update(ctx, &profile, db.Values{
				"verification_status": models.VerificationRejected,
			})

		default:
			return fmt.Errorf("unsupported verification decision status %q", decision.Status)
		}
	})
}
