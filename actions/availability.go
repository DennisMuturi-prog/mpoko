package actions

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

const DefaultOnlineHeartbeatTimeout = 30 * time.Minute

var (
	ErrWorkerBusy         = errors.New("availability: sex worker is currently busy in a link-up")
	ErrNotReadyForOnline  = errors.New("availability: sex worker is not ready to go online")
	ErrWorkerNotOnline    = errors.New("availability: sex worker is not online")
	ErrInvalidCoordinates = errors.New("availability: invalid GPS coordinates")
)

type OnlineReadiness struct {
	Ready   bool     `json:"ready"`
	Missing []string `json:"missing"`
}

type NotReadyError struct {
	Readiness OnlineReadiness
}

func (e *NotReadyError) Error() string {
	if len(e.Readiness.Missing) == 0 {
		return ErrNotReadyForOnline.Error()
	}

	return fmt.Sprintf("%s: %s", ErrNotReadyForOnline.Error(), strings.Join(e.Readiness.Missing, "; "))
}

func (e *NotReadyError) Unwrap() error {
	return ErrNotReadyForOnline
}

func CheckOnlineReadiness(ctx context.Context, user *models.User, profile *models.SexWorkerProfile) (OnlineReadiness, error) {
	missing := make([]string, 0)

	if profile.VerificationLockedUnderage {
		missing = append(missing, "Verification is permanently locked (18+ requirement not met).")
	} else if profile.VerificationStatus != models.VerificationVerified {
		missing = append(missing, "Complete 18+ identity Verification.")
	}

	if user.IsSuspended() {
		missing = append(missing, "Account is suspended.")
	}

	if strings.TrimSpace(user.DisplayName) == "" {
		missing = append(missing, "Set a public Display Name.")
	}

	hasCoverPhoto, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", profile.ID).
		WhereEq("is_cover", true).
		Exists(ctx)
	if err != nil {
		return OnlineReadiness{}, fmt.Errorf("check cover photo readiness: %w", err)
	}
	if !hasCoverPhoto {
		missing = append(missing, "Upload a Scan cover photo to your Gallery.")
	}

	hasActiveService, err := db.Table("worker_services as ws").
		Join("services as s", "s.id", "=", "ws.service_id").
		WhereEq("ws.sex_worker_profile_id", profile.ID).
		WhereEq("ws.active", true).
		WhereGt("ws.rate_kes", 0).
		WhereEq("s.active", true).
		Exists(ctx)
	if err != nil {
		return OnlineReadiness{}, fmt.Errorf("check service readiness: %w", err)
	}
	if !hasActiveService {
		missing = append(missing, "Enable at least one active Service with a KES Rate.")
	}

	return OnlineReadiness{
		Ready:   len(missing) == 0,
		Missing: missing,
	}, nil
}

func GoOnline(ctx context.Context, user *models.User, lat, lng float64) (models.SexWorkerProfile, error) {
	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", user.ID).
		First(ctx)
	if err != nil {
		return models.SexWorkerProfile{}, fmt.Errorf("load sex worker profile: %w", err)
	}

	if profile.Availability == models.AvailabilityBusy {
		return models.SexWorkerProfile{}, ErrWorkerBusy
	}

	readiness, err := CheckOnlineReadiness(ctx, user, &profile)
	if err != nil {
		return models.SexWorkerProfile{}, err
	}
	if !readiness.Ready {
		return models.SexWorkerProfile{}, &NotReadyError{Readiness: readiness}
	}

	if err := validateCoordinates(lat, lng); err != nil {
		return models.SexWorkerProfile{}, err
	}

	now := date.Now(ctx).UTC()
	if err := model.Update(ctx, &profile, db.Values{
		"availability": models.AvailabilityOnline,
		"presence_lat": &lat,
		"presence_lng": &lng,
		"last_seen_at": &now,
	}); err != nil {
		return models.SexWorkerProfile{}, fmt.Errorf("set sex worker online: %w", err)
	}

	return profile, nil
}

func GoOffline(ctx context.Context, user *models.User) (models.SexWorkerProfile, error) {
	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", user.ID).
		First(ctx)
	if err != nil {
		return models.SexWorkerProfile{}, fmt.Errorf("load sex worker profile: %w", err)
	}

	if profile.Availability == models.AvailabilityBusy {
		return models.SexWorkerProfile{}, ErrWorkerBusy
	}

	if err := model.Update(ctx, &profile, db.Values{
		"availability": models.AvailabilityOffline,
		"presence_lat": nil,
		"presence_lng": nil,
		"last_seen_at": nil,
	}); err != nil {
		return models.SexWorkerProfile{}, fmt.Errorf("set sex worker offline: %w", err)
	}

	return profile, nil
}

func RecordWorkerHeartbeat(ctx context.Context, user *models.User, lat, lng float64) (models.SexWorkerProfile, error) {
	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", user.ID).
		First(ctx)
	if err != nil {
		return models.SexWorkerProfile{}, fmt.Errorf("load sex worker profile: %w", err)
	}

	if profile.Availability != models.AvailabilityOnline {
		return models.SexWorkerProfile{}, ErrWorkerNotOnline
	}

	if err := validateCoordinates(lat, lng); err != nil {
		return models.SexWorkerProfile{}, err
	}

	now := date.Now(ctx).UTC()
	if err := model.Update(ctx, &profile, db.Values{
		"presence_lat": &lat,
		"presence_lng": &lng,
		"last_seen_at": &now,
	}); err != nil {
		return models.SexWorkerProfile{}, fmt.Errorf("record sex worker heartbeat: %w", err)
	}

	return profile, nil
}

func ExpireInactiveWorkers(ctx context.Context, timeout time.Duration) (int64, error) {
	if timeout <= 0 {
		timeout = DefaultOnlineHeartbeatTimeout
	}

	now := date.Now(ctx).UTC()
	cutoff := now.Add(-timeout)

	affected, err := db.Table("sex_worker_profiles").
		WhereEq("availability", models.AvailabilityOnline).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("last_seen_at").OrWhereLe("last_seen_at", cutoff)
		}).
		Update(ctx, db.Values{
			"availability": models.AvailabilityOffline,
			"presence_lat": nil,
			"presence_lng": nil,
			"last_seen_at": nil,
			"updated_at":   now,
		})
	if err != nil {
		return 0, fmt.Errorf("expire inactive sex workers: %w", err)
	}

	return affected, nil
}

func validateCoordinates(lat, lng float64) error {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		return ErrInvalidCoordinates
	}
	if math.IsNaN(lng) || math.IsInf(lng, 0) || lng < -180 || lng > 180 {
		return ErrInvalidCoordinates
	}

	return nil
}

func enforceOnlineProfileCompletenessInTx(ctx context.Context, profileID int64) error {
	profile, err := model.Find[models.SexWorkerProfile](ctx, profileID)
	if err != nil {
		if db.IsNotFound(err) {
			return nil
		}

		return fmt.Errorf("reload sex worker profile %d: %w", profileID, err)
	}
	if profile.Availability != models.AvailabilityOnline {
		return nil
	}

	hasCoverPhoto, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", profile.ID).
		WhereEq("is_cover", true).
		Exists(ctx)
	if err != nil {
		return fmt.Errorf("check cover photo completeness: %w", err)
	}

	hasActiveService, err := db.Table("worker_services as ws").
		Join("services as s", "s.id", "=", "ws.service_id").
		WhereEq("ws.sex_worker_profile_id", profile.ID).
		WhereEq("ws.active", true).
		WhereGt("ws.rate_kes", 0).
		WhereEq("s.active", true).
		Exists(ctx)
	if err != nil {
		return fmt.Errorf("check active service completeness: %w", err)
	}

	if hasCoverPhoto && hasActiveService {
		return nil
	}

	now := date.Now(ctx).UTC()
	if _, err := db.Table("sex_worker_profiles").
		WhereEq("id", profile.ID).
		WhereEq("availability", models.AvailabilityOnline).
		Update(ctx, db.Values{
			"availability": models.AvailabilityOffline,
			"presence_lat": nil,
			"presence_lng": nil,
			"last_seen_at": nil,
			"updated_at":   now,
		}); err != nil {
		return fmt.Errorf("flip incomplete sex worker profile %d offline: %w", profile.ID, err)
	}

	return nil
}
