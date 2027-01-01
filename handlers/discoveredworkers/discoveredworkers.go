package discoveredworkers

import (
	"net/http"
	"net/url"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type ShowQuery struct {
	Lat        *float64 `json:"lat"`
	Lng        *float64 `json:"lng"`
	RadiusKM   *float64 `json:"radius_km"`
	ServiceID  *int64   `json:"service_id"`
	MaxRateKES *int     `json:"max_rate_kes"`
}

func (f *ShowQuery) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Lat, rule.Between(-90, 90)),
		rule.Field(&f.Lng, rule.Between(-180, 180)),
		rule.Field(&f.ServiceID, rule.Min(1)),
		rule.Field(&f.MaxRateKES, rule.Min(1)),
	)
}

type GalleryPhotoDTO struct {
	ID        int64  `json:"id"`
	URL       string `json:"url"`
	MimeType  string `json:"mime_type"`
	IsCover   bool   `json:"is_cover"`
	SortOrder int    `json:"sort_order"`
}

type WorkerServiceDTO struct {
	ServiceID int64  `json:"service_id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	RateKES   int    `json:"rate_kes"`
	Note      string `json:"note"`
}

type DiscoveredWorkerProfile struct {
	WorkerID              int64                     `json:"worker_id"`
	DisplayName           string                    `json:"display_name"`
	Age                   int                       `json:"age"`
	Bio                   string                    `json:"bio"`
	Availability          models.WorkerAvailability `json:"availability"`
	ApproximateDistanceKM *float64                  `json:"approximate_distance_km"`
	DistanceLabel         *string                   `json:"distance_label"`
	GalleryPhotos         []GalleryPhotoDTO         `json:"gallery_photos"`
	Services              []WorkerServiceDTO        `json:"services"`
	RatingAverage         *float64                  `json:"rating_average"`
	RatingCount           int                       `json:"rating_count"`
	Ratings               []actions.RatingView      `json:"ratings"`
}

type workerServiceRow struct {
	ServiceID int64  `db:"service_id"`
	Name      string `db:"name"`
	Slug      string `db:"slug"`
	RateKES   int    `db:"rate_kes"`
	Note      string `db:"note"`
}

func Show(r *web.Request) *web.Response {
	workerID, err := r.PathInt("user")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	target, err := model.Find[models.User](r, workerID)
	if err != nil {
		if db.IsNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	if !target.IsSexWorker() || target.IsSuspended() {
		return web.Abort(http.StatusNotFound)
	}

	enjoyer := models.CurrentUser(r)
	blocked, err := actions.IsBlockedBetween(r, enjoyer.ID, target.ID)
	if err != nil {
		return web.Fail(err)
	}
	if blocked {
		return web.Abort(http.StatusNotFound)
	}

	profile, err := model.Query[models.SexWorkerProfile]().
		WhereEq("user_id", target.ID).
		First(r)
	if err != nil {
		if db.IsNotFound(err) {
			return web.Abort(http.StatusNotFound)
		}
		return web.Fail(err)
	}

	if profile.VerificationStatus != models.VerificationVerified || profile.VerificationLockedUnderage {
		return web.Abort(http.StatusNotFound)
	}

	var query ShowQuery
	if err := r.QueryInto(&query); err != nil {
		return web.Fail(err)
	}

	photos, err := model.Query[models.GalleryPhoto]().
		WhereEq("sex_worker_profile_id", profile.ID).
		OrderBy("sort_order").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	galleryPhotos := make([]GalleryPhotoDTO, 0, len(photos))
	for _, photo := range photos {
		galleryPhotos = append(galleryPhotos, GalleryPhotoDTO{
			ID:        photo.ID,
			URL:       photo.URL(),
			MimeType:  photo.MimeType,
			IsCover:   photo.IsCover,
			SortOrder: photo.SortOrder,
		})
	}

	svcRows, err := db.Table("worker_services as ws").
		Join("services as s", "s.id", "=", "ws.service_id").
		Select(
			"ws.service_id as service_id",
			"s.name as name",
			"s.slug as slug",
			"ws.rate_kes as rate_kes",
			"ws.note as note",
		).
		WhereEq("ws.sex_worker_profile_id", profile.ID).
		WhereEq("ws.active", true).
		WhereGt("ws.rate_kes", 0).
		WhereEq("s.active", true).
		OrderBy("s.sort_order").
		OrderBy("s.id").
		Get[workerServiceRow](r)
	if err != nil {
		return web.Fail(err)
	}

	workerServices := make([]WorkerServiceDTO, 0, len(svcRows))
	for _, row := range svcRows {
		workerServices = append(workerServices, WorkerServiceDTO{
			ServiceID: row.ServiceID,
			Name:      row.Name,
			Slug:      row.Slug,
			RateKES:   row.RateKES,
			Note:      row.Note,
		})
	}

	var approxKM *float64
	var distLabel *string
	if query.Lat != nil && query.Lng != nil &&
		profile.Availability == models.AvailabilityOnline &&
		profile.PresenceLat != nil && profile.PresenceLng != nil {
		exactDist := actions.HaversineKM(*query.Lat, *query.Lng, *profile.PresenceLat, *profile.PresenceLng)
		rounded, label := actions.ApproximateDistance(exactDist)
		approxKM = &rounded
		distLabel = &label
	}

	now := date.Now(r).UTC()
	age := target.Age(now)
	if age == 0 && profile.VerifiedBirthYear != nil {
		age = max(0, now.Year()-*profile.VerifiedBirthYear)
	}

	pokeEligibility, err := actions.CheckPokeEligibility(r, enjoyer.ID, target.ID, profile.Availability)
	if err != nil {
		return web.Fail(err)
	}

	ratingAggMap, err := actions.RatingAggregatesForUsers(r, []int64{target.ID})
	if err != nil {
		return web.Fail(err)
	}
	ratingAgg := ratingAggMap[target.ID]

	recentRatings, err := actions.RecentRatingsForUser(r, target.ID, 10)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Enjoyer/WorkerProfile", inertia.Props{
		"worker": DiscoveredWorkerProfile{
			WorkerID:              target.ID,
			DisplayName:           target.DisplayName,
			Age:                   age,
			Bio:                   profile.Bio,
			Availability:          profile.Availability,
			ApproximateDistanceKM: approxKM,
			DistanceLabel:         distLabel,
			GalleryPhotos:         galleryPhotos,
			Services:              workerServices,
			RatingAverage:         ratingAgg.Average,
			RatingCount:           ratingAgg.Count,
			Ratings:               recentRatings,
		},
		"pokeEligibility": pokeEligibility,
		"backToScanUrl":   buildBackToScanURL(query),
	})
}

func buildBackToScanURL(query ShowQuery) string {
	params := url.Values{}
	if query.Lat != nil && query.Lng != nil {
		params.Set("lat", strconv.FormatFloat(*query.Lat, 'f', 6, 64))
		params.Set("lng", strconv.FormatFloat(*query.Lng, 'f', 6, 64))
	}
	if query.RadiusKM != nil {
		params.Set("radius_km", strconv.FormatFloat(actions.NormalizeScanRadius(query.RadiusKM), 'f', -1, 64))
	}
	if query.ServiceID != nil {
		params.Set("service_id", strconv.FormatInt(*query.ServiceID, 10))
	}
	if query.MaxRateKES != nil {
		params.Set("max_rate_kes", strconv.Itoa(*query.MaxRateKES))
	}

	if encoded := params.Encode(); encoded != "" {
		return "/scan?" + encoded
	}

	return "/scan"
}
