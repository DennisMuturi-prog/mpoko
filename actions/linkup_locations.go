package actions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"app/events"
	"app/models"
)

const DefaultLinkUpLocationTimeout = 2 * time.Hour

var (
	ErrLocationSharingUnavailable = errors.New("link_ups: location sharing is only available for confirmed or en route link-ups")
	ErrLocationSharingNotActive   = errors.New("link_ups: live location sharing is not active")
	ErrLocationSharingExpired     = errors.New("link_ups: live location sharing window has expired")
)

type LinkUpLocationSnapshot struct {
	LinkUpID                 int64      `json:"link_up_id"`
	Active                   bool       `json:"active"`
	LocationSharingStartedAt *time.Time `json:"location_sharing_started_at"`
	LiveLat                  *float64   `json:"live_lat"`
	LiveLng                  *float64   `json:"live_lng"`
	LiveUpdatedAt            *time.Time `json:"live_updated_at"`
	FallbackPinLat           *float64   `json:"fallback_pin_lat"`
	FallbackPinLng           *float64   `json:"fallback_pin_lng"`
}

func UpdateLinkUpLocation(ctx context.Context, actor *models.User, linkUpID int64, lat, lng float64, background bool) (models.LinkUp, error) {
	if actor == nil || actor.IsSuspended() {
		return models.LinkUp{}, ErrLinkUpForbidden
	}
	if err := validateCoordinates(lat, lng); err != nil {
		return models.LinkUp{}, err
	}

	var linkUp models.LinkUp
	var linkUpEvt *events.LinkUpUpdated
	var locationEvt events.LinkUpLocationUpdated
	var stoppedEvt *events.LinkUpLocationStopped
	var expired bool

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		linkUp, err = model.Find[models.LinkUp](ctx, linkUpID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrLinkUpNotFound
			}

			return fmt.Errorf("load link-up: %w", err)
		}

		if linkUp.EnjoyerID != actor.ID {
			return ErrLinkUpForbidden
		}
		blocked, err := IsBlockedBetween(ctx, linkUp.WorkerID, linkUp.EnjoyerID)
		if err != nil {
			return err
		}
		if blocked {
			return ErrLinkUpForbidden
		}
		if !isLocationShareableStatus(linkUp.Status) {
			return ErrLocationSharingUnavailable
		}
		if background && !linkUp.LocationSharingActive {
			return ErrLocationSharingNotActive
		}

		now := date.Now(ctx).UTC()
		if linkUp.LocationSharingActive &&
			linkUp.LocationSharingStartedAt != nil &&
			!linkUp.LocationSharingStartedAt.Add(DefaultLinkUpLocationTimeout).After(now) {
			if err := clearEphemeralLocationInTx(ctx, &linkUp); err != nil {
				return err
			}

			stoppedEvt = &events.LinkUpLocationStopped{
				LinkUpID:       linkUp.ID,
				ConversationID: linkUp.ConversationID,
				Reason:         "timeout",
			}

			evt, err := loadLinkUpUpdatedEvent(ctx, linkUp)
			if err != nil {
				return err
			}
			linkUpEvt = &evt
			expired = true

			return nil
		}

		newlyActivated := !linkUp.LocationSharingActive
		startedAt := linkUp.LocationSharingStartedAt
		if startedAt == nil {
			startedAt = &now
		}

		if err := model.Update(ctx, &linkUp, db.Values{
			"location_sharing_active":     true,
			"location_sharing_started_at": startedAt,
			"live_lat":                    &lat,
			"live_lng":                    &lng,
			"live_updated_at":             &now,
		}); err != nil {
			return fmt.Errorf("update link-up live location: %w", err)
		}

		if newlyActivated {
			evt, err := loadLinkUpUpdatedEvent(ctx, linkUp)
			if err != nil {
				return err
			}
			linkUpEvt = &evt
		}

		locationEvt = buildLocationUpdatedEvent(linkUp)

		return nil
	})
	if err != nil {
		return models.LinkUp{}, err
	}

	if expired {
		if err := event.Dispatch(ctx, *stoppedEvt); err != nil {
			return linkUp, fmt.Errorf("dispatch link-up location timeout stopped event: %w", err)
		}
		if err := event.Dispatch(ctx, *linkUpEvt); err != nil {
			return linkUp, fmt.Errorf("dispatch link-up updated on location timeout: %w", err)
		}

		return linkUp, ErrLocationSharingExpired
	}

	if linkUpEvt != nil {
		if err := event.Dispatch(ctx, *linkUpEvt); err != nil {
			return linkUp, fmt.Errorf("dispatch link-up updated on location start: %w", err)
		}
	}

	if err := event.Dispatch(ctx, locationEvt); err != nil {
		return linkUp, fmt.Errorf("dispatch link-up location updated: %w", err)
	}

	return linkUp, nil
}

func SetLinkUpFallbackPin(ctx context.Context, actor *models.User, linkUpID int64, lat, lng float64) (models.LinkUp, error) {
	if actor == nil || actor.IsSuspended() {
		return models.LinkUp{}, ErrLinkUpForbidden
	}
	if err := validateCoordinates(lat, lng); err != nil {
		return models.LinkUp{}, err
	}

	var linkUp models.LinkUp
	var linkUpEvt *events.LinkUpUpdated
	var locationEvt events.LinkUpLocationUpdated
	var stoppedEvt *events.LinkUpLocationStopped
	var expired bool

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		linkUp, err = model.Find[models.LinkUp](ctx, linkUpID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrLinkUpNotFound
			}

			return fmt.Errorf("load link-up: %w", err)
		}

		if linkUp.EnjoyerID != actor.ID {
			return ErrLinkUpForbidden
		}
		blocked, err := IsBlockedBetween(ctx, linkUp.WorkerID, linkUp.EnjoyerID)
		if err != nil {
			return err
		}
		if blocked {
			return ErrLinkUpForbidden
		}
		if !isLocationShareableStatus(linkUp.Status) {
			return ErrLocationSharingUnavailable
		}

		now := date.Now(ctx).UTC()
		if linkUp.LocationSharingActive &&
			linkUp.LocationSharingStartedAt != nil &&
			!linkUp.LocationSharingStartedAt.Add(DefaultLinkUpLocationTimeout).After(now) {
			if err := clearEphemeralLocationInTx(ctx, &linkUp); err != nil {
				return err
			}

			stoppedEvt = &events.LinkUpLocationStopped{
				LinkUpID:       linkUp.ID,
				ConversationID: linkUp.ConversationID,
				Reason:         "timeout",
			}

			evt, err := loadLinkUpUpdatedEvent(ctx, linkUp)
			if err != nil {
				return err
			}
			linkUpEvt = &evt
			expired = true

			return nil
		}

		newlyActivated := !linkUp.LocationSharingActive
		startedAt := linkUp.LocationSharingStartedAt
		if startedAt == nil {
			startedAt = &now
		}

		if err := model.Update(ctx, &linkUp, db.Values{
			"location_sharing_active":     true,
			"location_sharing_started_at": startedAt,
			"fallback_pin_lat":            &lat,
			"fallback_pin_lng":            &lng,
			"live_updated_at":             &now,
		}); err != nil {
			return fmt.Errorf("set link-up fallback pin: %w", err)
		}

		if newlyActivated {
			evt, err := loadLinkUpUpdatedEvent(ctx, linkUp)
			if err != nil {
				return err
			}
			linkUpEvt = &evt
		}

		locationEvt = buildLocationUpdatedEvent(linkUp)

		return nil
	})
	if err != nil {
		return models.LinkUp{}, err
	}

	if expired {
		if err := event.Dispatch(ctx, *stoppedEvt); err != nil {
			return linkUp, fmt.Errorf("dispatch link-up location timeout stopped event: %w", err)
		}
		if err := event.Dispatch(ctx, *linkUpEvt); err != nil {
			return linkUp, fmt.Errorf("dispatch link-up updated on location timeout: %w", err)
		}

		return linkUp, ErrLocationSharingExpired
	}

	if linkUpEvt != nil {
		if err := event.Dispatch(ctx, *linkUpEvt); err != nil {
			return linkUp, fmt.Errorf("dispatch link-up updated on fallback pin: %w", err)
		}
	}

	if err := event.Dispatch(ctx, locationEvt); err != nil {
		return linkUp, fmt.Errorf("dispatch link-up location updated on fallback pin: %w", err)
	}

	return linkUp, nil
}

func StopLinkUpLocation(ctx context.Context, actor *models.User, linkUpID int64) (models.LinkUp, error) {
	if actor == nil || actor.IsSuspended() {
		return models.LinkUp{}, ErrLinkUpForbidden
	}

	var linkUp models.LinkUp
	var linkUpEvt events.LinkUpUpdated
	var stoppedEvt events.LinkUpLocationStopped

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		linkUp, err = model.Find[models.LinkUp](ctx, linkUpID)
		if err != nil {
			if db.IsNotFound(err) {
				return ErrLinkUpNotFound
			}

			return fmt.Errorf("load link-up: %w", err)
		}

		if linkUp.EnjoyerID != actor.ID {
			return ErrLinkUpForbidden
		}
		blocked, err := IsBlockedBetween(ctx, linkUp.WorkerID, linkUp.EnjoyerID)
		if err != nil {
			return err
		}
		if blocked {
			return ErrLinkUpForbidden
		}
		if !isLocationShareableStatus(linkUp.Status) {
			return ErrLocationSharingUnavailable
		}

		if err := clearEphemeralLocationInTx(ctx, &linkUp); err != nil {
			return err
		}

		stoppedEvt = events.LinkUpLocationStopped{
			LinkUpID:       linkUp.ID,
			ConversationID: linkUp.ConversationID,
			Reason:         "stopped",
		}

		linkUpEvt, err = loadLinkUpUpdatedEvent(ctx, linkUp)

		return err
	})
	if err != nil {
		return models.LinkUp{}, err
	}

	if err := event.Dispatch(ctx, stoppedEvt); err != nil {
		return linkUp, fmt.Errorf("dispatch link-up location stopped: %w", err)
	}

	if err := event.Dispatch(ctx, linkUpEvt); err != nil {
		return linkUp, fmt.Errorf("dispatch link-up updated on location stop: %w", err)
	}

	return linkUp, nil
}

func GetLinkUpLocationForWorker(ctx context.Context, actor *models.User, linkUpID int64) (LinkUpLocationSnapshot, error) {
	if actor == nil || actor.IsSuspended() {
		return LinkUpLocationSnapshot{}, ErrLinkUpForbidden
	}

	linkUp, err := model.Find[models.LinkUp](ctx, linkUpID)
	if err != nil {
		if db.IsNotFound(err) {
			return LinkUpLocationSnapshot{}, ErrLinkUpNotFound
		}

		return LinkUpLocationSnapshot{}, fmt.Errorf("load link-up: %w", err)
	}

	if linkUp.WorkerID != actor.ID {
		return LinkUpLocationSnapshot{}, ErrLinkUpForbidden
	}

	blocked, err := IsBlockedBetween(ctx, linkUp.WorkerID, linkUp.EnjoyerID)
	if err != nil {
		return LinkUpLocationSnapshot{}, err
	}
	if blocked {
		return LinkUpLocationSnapshot{}, ErrLinkUpForbidden
	}

	if !isLocationShareableStatus(linkUp.Status) || !linkUp.LocationSharingActive {
		return LinkUpLocationSnapshot{
			LinkUpID: linkUp.ID,
			Active:   false,
		}, nil
	}

	return LinkUpLocationSnapshot{
		LinkUpID:                 linkUp.ID,
		Active:                   true,
		LocationSharingStartedAt: linkUp.LocationSharingStartedAt,
		LiveLat:                  linkUp.LiveLat,
		LiveLng:                  linkUp.LiveLng,
		LiveUpdatedAt:            linkUp.LiveUpdatedAt,
		FallbackPinLat:           linkUp.FallbackPinLat,
		FallbackPinLng:           linkUp.FallbackPinLng,
	}, nil
}

func ExpireLinkUpLocations(ctx context.Context, timeout time.Duration) (int64, error) {
	if timeout <= 0 {
		timeout = DefaultLinkUpLocationTimeout
	}

	now := date.Now(ctx).UTC()
	cutoff := now.Add(-timeout)

	due, err := model.Query[models.LinkUp]().
		WhereEq("location_sharing_active", true).
		WhereGroup(func(q *model.Builder[models.LinkUp]) *model.Builder[models.LinkUp] {
			return q.WhereNull("location_sharing_started_at").OrWhereLe("location_sharing_started_at", cutoff)
		}).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return 0, fmt.Errorf("query expired link-up locations: %w", err)
	}

	var expired int64
	for _, candidate := range due {
		var stoppedEvt events.LinkUpLocationStopped
		var linkUpEvt events.LinkUpUpdated
		var didExpire bool

		err := db.Transaction(ctx, func(ctx context.Context) error {
			linkUp, err := model.Find[models.LinkUp](ctx, candidate.ID)
			if err != nil {
				if db.IsNotFound(err) {
					return nil
				}

				return fmt.Errorf("reload link-up %d for location expiry: %w", candidate.ID, err)
			}
			if !linkUp.LocationSharingActive {
				return nil
			}
			if linkUp.LocationSharingStartedAt != nil && linkUp.LocationSharingStartedAt.After(cutoff) {
				return nil
			}

			if err := clearEphemeralLocationInTx(ctx, &linkUp); err != nil {
				return err
			}

			stoppedEvt = events.LinkUpLocationStopped{
				LinkUpID:       linkUp.ID,
				ConversationID: linkUp.ConversationID,
				Reason:         "timeout",
			}

			linkUpEvt, err = loadLinkUpUpdatedEvent(ctx, linkUp)
			if err != nil {
				return err
			}

			didExpire = true

			return nil
		})
		if err != nil {
			return expired, err
		}

		if didExpire {
			expired++
			if err := event.Dispatch(ctx, stoppedEvt); err != nil {
				return expired, fmt.Errorf("dispatch link-up location timeout stopped event: %w", err)
			}
			if err := event.Dispatch(ctx, linkUpEvt); err != nil {
				return expired, fmt.Errorf("dispatch link-up updated on location timeout: %w", err)
			}
		}
	}

	return expired, nil
}

func isLocationShareableStatus(status models.LinkUpStatus) bool {
	return status == models.LinkUpConfirmed || status == models.LinkUpEnRoute
}

func hasEphemeralLocation(linkUp models.LinkUp) bool {
	return linkUp.LocationSharingActive ||
		linkUp.LocationSharingStartedAt != nil ||
		linkUp.LiveLat != nil ||
		linkUp.LiveLng != nil ||
		linkUp.LiveUpdatedAt != nil ||
		linkUp.FallbackPinLat != nil ||
		linkUp.FallbackPinLng != nil
}

func clearEphemeralLocationFields() db.Values {
	return db.Values{
		"location_sharing_active":     false,
		"location_sharing_started_at": nil,
		"live_lat":                    nil,
		"live_lng":                    nil,
		"live_updated_at":             nil,
		"fallback_pin_lat":            nil,
		"fallback_pin_lng":            nil,
	}
}

func clearEphemeralLocationInTx(ctx context.Context, linkUp *models.LinkUp) error {
	if err := model.Update(ctx, linkUp, clearEphemeralLocationFields()); err != nil {
		return fmt.Errorf("clear ephemeral link-up location: %w", err)
	}

	return nil
}

func buildLocationUpdatedEvent(linkUp models.LinkUp) events.LinkUpLocationUpdated {
	return events.LinkUpLocationUpdated{
		LinkUpID:       linkUp.ID,
		LiveLat:        linkUp.LiveLat,
		LiveLng:        linkUp.LiveLng,
		LiveUpdatedAt:  linkUp.LiveUpdatedAt,
		FallbackPinLat: linkUp.FallbackPinLat,
		FallbackPinLng: linkUp.FallbackPinLng,
	}
}
