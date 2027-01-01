package actions

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

const (
	DefaultScanRadiusKM = 10.0
	MinScanRadiusKM     = 1.0
	MaxScanRadiusKM     = 25.0
	MaxScanResults      = 50
	FuzzyZoneRadiusM    = 750

	scanDistanceWeight     = 0.60
	scanRatingWeight       = 0.40
	scanDistanceHalfLifeKM = 3.0
	scanRatingPriorMean    = 3.5
	scanRatingPriorWeight  = 3.0

	earthRadiusKM  = 6371.0
	fuzzyGridStep  = 0.01
	fuzzyMinJitter = 0.0006
	fuzzyMaxJitter = 0.0022
)

const haversineDistanceSQL = `6371.0 * 2.0 * asin(sqrt(LEAST(1.0, GREATEST(0.0,
	power(sin(radians(p.presence_lat - ?) / 2.0), 2)
	+ cos(radians(?)) * cos(radians(p.presence_lat))
	* power(sin(radians(p.presence_lng - ?) / 2.0), 2)
))))`

const scanRankScoreSQL = `(?::double precision * (1.0::double precision / (1.0::double precision + GREATEST(0.0::double precision, nearby.distance_km::double precision) / ?::double precision)))
+ (?::double precision * (((?::double precision * ?::double precision + coalesce(rating_stats.rating_sum, 0)::double precision) / (?::double precision + coalesce(rating_stats.rating_count, 0)::double precision) - 1.0::double precision) / 4.0::double precision))`

type ScanParams struct {
	ViewerID   int64
	Lat        float64
	Lng        float64
	RadiusKM   float64
	ServiceID  *int64
	MaxRateKES *int
	Limit      int
}

type ScanServiceSummary struct {
	ServiceID int64  `json:"service_id"`
	Name      string `json:"name"`
	RateKES   int    `json:"rate_kes"`
}

type ScanResultCard struct {
	WorkerID              int64                `json:"worker_id"`
	DisplayName           string               `json:"display_name"`
	Age                   int                  `json:"age"`
	CoverPhotoURL         *string              `json:"cover_photo_url"`
	ApproximateDistanceKM float64              `json:"approximate_distance_km"`
	DistanceLabel         string               `json:"distance_label"`
	ZoneLat               float64              `json:"zone_lat"`
	ZoneLng               float64              `json:"zone_lng"`
	ZoneRadiusM           int                  `json:"zone_radius_m"`
	MinRateKES            *int                 `json:"min_rate_kes"`
	Services              []ScanServiceSummary `json:"services"`
	RatingAverage         *float64             `json:"rating_average"`
	RatingCount           int                  `json:"rating_count"`
	PokeEligibility       PokeEligibility      `json:"poke_eligibility"`
}

type nearbyWorkerRow struct {
	ProfileID         int64      `db:"profile_id"`
	WorkerID          int64      `db:"worker_id"`
	DisplayName       string     `db:"display_name"`
	DateOfBirth       *time.Time `db:"date_of_birth"`
	VerifiedBirthYear *int       `db:"verified_birth_year"`
	PresenceLat       float64    `db:"presence_lat"`
	PresenceLng       float64    `db:"presence_lng"`
	DistanceKM        float64    `db:"distance_km"`
	RatingAvg         float64    `db:"rating_avg"`
	RatingCount       int        `db:"rating_count"`
	RankScore         float64    `db:"rank_score"`
	TotalCount        int        `db:"total_count"`
}

type scanWorkerServiceRow struct {
	SexWorkerProfileID int64  `db:"sex_worker_profile_id"`
	ServiceID          int64  `db:"service_id"`
	ServiceName        string `db:"service_name"`
	RateKES            int    `db:"rate_kes"`
}

func NormalizeScanRadius(radiusKM *float64) float64 {
	if radiusKM == nil || math.IsNaN(*radiusKM) || math.IsInf(*radiusKM, 0) {
		return DefaultScanRadiusKM
	}

	return clampScanRadius(*radiusKM)
}

func clampScanRadius(radiusKM float64) float64 {
	if radiusKM < MinScanRadiusKM {
		return MinScanRadiusKM
	}
	if radiusKM > MaxScanRadiusKM {
		return MaxScanRadiusKM
	}

	return radiusKM
}

func ApproximateDistance(exactKM float64) (float64, string) {
	if exactKM < 0.5 {
		return 0.5, "< 0.5 km away"
	}

	rounded := math.Ceil(exactKM*2.0) / 2.0
	if rounded < 0.5 {
		rounded = 0.5
	}

	return rounded, fmt.Sprintf("~%.1f km away", rounded)
}

func HaversineKM(lat1, lng1, lat2, lng2 float64) float64 {
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLng := (lng2 - lng1) * math.Pi / 180.0
	rLat1 := lat1 * math.Pi / 180.0
	rLat2 := lat2 * math.Pi / 180.0

	sinHalfLat := math.Sin(dLat / 2.0)
	sinHalfLng := math.Sin(dLng / 2.0)
	a := sinHalfLat*sinHalfLat + math.Cos(rLat1)*math.Cos(rLat2)*sinHalfLng*sinHalfLng
	if a < 0 {
		a = 0
	}
	if a > 1 {
		a = 1
	}

	return earthRadiusKM * 2.0 * math.Asin(math.Sqrt(a))
}

// FuzzyZone quantizes exact coordinates onto a coarse ~1.1 km grid and adds a
// deterministic profile-scoped jitter so exact Sex Worker coordinates cannot be recovered.
func FuzzyZone(profileID int64, exactLat, exactLng float64) (float64, float64) {
	cellLat := (math.Floor(exactLat/fuzzyGridStep) + 0.5) * fuzzyGridStep
	cellLng := (math.Floor(exactLng/fuzzyGridStep) + 0.5) * fuzzyGridStep

	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(profileID))
	sum := sha256.Sum256(buf[:])

	latJitter := signedJitter(binary.BigEndian.Uint64(sum[0:8]))
	lngJitter := signedJitter(binary.BigEndian.Uint64(sum[8:16]))

	zoneLat := math.Max(-90.0, math.Min(90.0, cellLat+latJitter))
	zoneLng := math.Max(-180.0, math.Min(180.0, cellLng+lngJitter))

	zoneLat = math.Round(zoneLat*10000.0) / 10000.0
	zoneLng = math.Round(zoneLng*10000.0) / 10000.0

	return zoneLat, zoneLng
}

func signedJitter(bits uint64) float64 {
	sign := 1.0
	if bits&1 == 1 {
		sign = -1.0
	}
	unit := float64(bits>>1) / float64(^uint64(0)>>1)

	return sign * (fuzzyMinJitter + unit*(fuzzyMaxJitter-fuzzyMinJitter))
}

func ScanRankScore(distanceKM, ratingSum float64, ratingCount int) float64 {
	if distanceKM < 0 {
		distanceKM = 0
	}
	if ratingCount < 0 {
		ratingCount = 0
	}

	distanceScore := 1.0 / (1.0 + distanceKM/scanDistanceHalfLifeKM)
	bayesianMean := (scanRatingPriorMean*scanRatingPriorWeight + ratingSum) / (scanRatingPriorWeight + float64(ratingCount))
	ratingScore := (bayesianMean - 1.0) / 4.0

	return scanDistanceWeight*distanceScore + scanRatingWeight*ratingScore
}

func ScanNearbyWorkers(ctx context.Context, params ScanParams) ([]ScanResultCard, int, error) {
	if err := validateCoordinates(params.Lat, params.Lng); err != nil {
		return nil, 0, err
	}

	radius := params.RadiusKM
	if radius == 0 {
		radius = DefaultScanRadiusKM
	} else {
		radius = clampScanRadius(radius)
	}

	limit := params.Limit
	if limit <= 0 {
		limit = MaxScanResults
	}

	latDelta := (radius / 111.045) + 0.01
	minLat := math.Max(-90.0, params.Lat-latDelta)
	maxLat := math.Min(90.0, params.Lat+latDelta)

	cosLat := math.Abs(math.Cos(params.Lat * math.Pi / 180.0))
	useLngBounds := cosLat > 1e-6
	var minLng, maxLng float64
	if useLngBounds {
		lngDelta := (radius / (111.045 * cosLat)) + 0.01
		minLng = params.Lng - lngDelta
		maxLng = params.Lng + lngDelta
		if minLng < -180.0 || maxLng > 180.0 {
			useLngBounds = false
		}
	}

	inner := db.Table("sex_worker_profiles as p").
		Join("users as u", "u.id", "=", "p.user_id").
		Select(
			"p.id as profile_id",
			"u.id as worker_id",
			"u.display_name as display_name",
			"u.date_of_birth as date_of_birth",
			"p.verified_birth_year as verified_birth_year",
			"p.presence_lat as presence_lat",
			"p.presence_lng as presence_lng",
		).
		SelectRaw(haversineDistanceSQL+" as distance_km", params.Lat, params.Lat, params.Lng).
		WhereEq("u.role", models.RoleSexWorker).
		WhereEq("p.availability", models.AvailabilityOnline).
		WhereEq("p.verification_status", models.VerificationVerified).
		WhereEq("p.verification_locked_underage", false).
		WhereNull("u.suspended_at").
		WhereNotNull("p.presence_lat").
		WhereNotNull("p.presence_lng").
		WhereNe("u.id", params.ViewerID).
		WhereBetween("p.presence_lat", minLat, maxLat)

	blockSub := db.Table("blocks as b").
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereEq("b.blocker_id", params.ViewerID).WhereColumn("b.blocked_id", "=", "u.id")
		}).
		OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereColumn("b.blocker_id", "=", "u.id").WhereEq("b.blocked_id", params.ViewerID)
		})
	inner = inner.WhereNotExists(blockSub)

	if useLngBounds {
		inner = inner.WhereBetween("p.presence_lng", minLng, maxLng)
	}

	coverSub := db.Table("gallery_photos as gp").
		WhereColumn("gp.sex_worker_profile_id", "=", "p.id").
		WhereEq("gp.is_cover", true)
	inner = inner.WhereExists(coverSub)

	svcSub := db.Table("worker_services as ws").
		Join("services as s", "s.id", "=", "ws.service_id").
		WhereColumn("ws.sex_worker_profile_id", "=", "p.id").
		WhereEq("ws.active", true).
		WhereGt("ws.rate_kes", 0).
		WhereEq("s.active", true)

	if params.ServiceID != nil {
		svcSub = svcSub.WhereEq("ws.service_id", *params.ServiceID)
	}
	if params.MaxRateKES != nil {
		svcSub = svcSub.WhereLe("ws.rate_kes", *params.MaxRateKES)
	}

	inner = inner.WhereExists(svcSub)

	ratingStats := db.Table("ratings").
		Select("ratee_id").
		SelectRaw("coalesce(sum(score), 0)::double precision as rating_sum").
		SelectRaw("coalesce(avg(score), 0)::double precision as rating_avg").
		SelectRaw("count(*)::bigint as rating_count").
		GroupBy("ratee_id")

	rows, err := db.TableSub(inner, "nearby").
		LeftJoinSub(ratingStats, "rating_stats", "rating_stats.ratee_id", "=", "nearby.worker_id").
		Select(
			"nearby.profile_id",
			"nearby.worker_id",
			"nearby.display_name",
			"nearby.date_of_birth",
			"nearby.verified_birth_year",
			"nearby.presence_lat",
			"nearby.presence_lng",
			"nearby.distance_km",
		).
		SelectRaw("coalesce(rating_stats.rating_avg, 0)::double precision as rating_avg").
		SelectRaw("coalesce(rating_stats.rating_count, 0)::bigint as rating_count").
		SelectRaw(
			scanRankScoreSQL+" as rank_score",
			scanDistanceWeight,
			scanDistanceHalfLifeKM,
			scanRatingWeight,
			scanRatingPriorMean,
			scanRatingPriorWeight,
			scanRatingPriorWeight,
		).
		SelectRaw("count(*) over() as total_count").
		WhereLe("nearby.distance_km", radius).
		OrderByDesc("rank_score").
		OrderBy("nearby.distance_km").
		OrderByRaw("coalesce(rating_stats.rating_count, 0) desc").
		OrderBy("nearby.profile_id").
		Limit(limit).
		Get[nearbyWorkerRow](ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("scan nearby sex workers: %w", err)
	}

	if len(rows) == 0 {
		return []ScanResultCard{}, 0, nil
	}

	totalCount := rows[0].TotalCount

	profileIDs := make([]int64, len(rows))
	workerIDs := make([]int64, len(rows))
	for i, row := range rows {
		profileIDs[i] = row.ProfileID
		workerIDs[i] = row.WorkerID
	}

	eligibilityByWorker, err := CheckPokeEligibilityForOnlineWorkers(ctx, params.ViewerID, workerIDs)
	if err != nil {
		return nil, 0, fmt.Errorf("load scan poke eligibility: %w", err)
	}

	covers, err := model.Query[models.GalleryPhoto]().
		WhereIn("sex_worker_profile_id", profileIDs).
		WhereEq("is_cover", true).
		Get(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("load scan cover photos: %w", err)
	}

	coverByProfile := make(map[int64]string, len(covers))
	for _, photo := range covers {
		coverByProfile[photo.SexWorkerProfileID] = photo.URL()
	}

	svcRows, err := db.Table("worker_services as ws").
		Join("services as s", "s.id", "=", "ws.service_id").
		Select(
			"ws.sex_worker_profile_id as sex_worker_profile_id",
			"ws.service_id as service_id",
			"s.name as service_name",
			"ws.rate_kes as rate_kes",
		).
		WhereIn("ws.sex_worker_profile_id", profileIDs).
		WhereEq("ws.active", true).
		WhereGt("ws.rate_kes", 0).
		WhereEq("s.active", true).
		OrderBy("s.sort_order").
		OrderBy("s.id").
		Get[scanWorkerServiceRow](ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("load scan worker services: %w", err)
	}

	servicesByProfile := make(map[int64][]ScanServiceSummary, len(rows))
	minRateByProfile := make(map[int64]int, len(rows))
	for _, item := range svcRows {
		servicesByProfile[item.SexWorkerProfileID] = append(servicesByProfile[item.SexWorkerProfileID], ScanServiceSummary{
			ServiceID: item.ServiceID,
			Name:      item.ServiceName,
			RateKES:   item.RateKES,
		})
		if currentMin, ok := minRateByProfile[item.SexWorkerProfileID]; !ok || item.RateKES < currentMin {
			minRateByProfile[item.SexWorkerProfileID] = item.RateKES
		}
	}

	now := date.Now(ctx).UTC()
	cards := make([]ScanResultCard, 0, len(rows))
	for _, row := range rows {
		age := workerAge(row.DateOfBirth, row.VerifiedBirthYear, now)
		approxKM, distLabel := ApproximateDistance(row.DistanceKM)
		zoneLat, zoneLng := FuzzyZone(row.ProfileID, row.PresenceLat, row.PresenceLng)

		var coverURL *string
		if url, ok := coverByProfile[row.ProfileID]; ok {
			coverURL = &url
		}

		var minRate *int
		if rate, ok := minRateByProfile[row.ProfileID]; ok {
			r := rate
			minRate = &r
		}

		workerServices := servicesByProfile[row.ProfileID]
		if workerServices == nil {
			workerServices = []ScanServiceSummary{}
		}

		var ratingAverage *float64
		if row.RatingCount > 0 {
			rounded := math.Round(row.RatingAvg*10) / 10
			ratingAverage = &rounded
		}

		cards = append(cards, ScanResultCard{
			WorkerID:              row.WorkerID,
			DisplayName:           row.DisplayName,
			Age:                   age,
			CoverPhotoURL:         coverURL,
			ApproximateDistanceKM: approxKM,
			DistanceLabel:         distLabel,
			ZoneLat:               zoneLat,
			ZoneLng:               zoneLng,
			ZoneRadiusM:           FuzzyZoneRadiusM,
			MinRateKES:            minRate,
			Services:              workerServices,
			RatingAverage:         ratingAverage,
			RatingCount:           row.RatingCount,
			PokeEligibility:       eligibilityByWorker[row.WorkerID],
		})
	}

	return cards, totalCount, nil
}

func workerAge(dob *time.Time, verifiedBirthYear *int, now time.Time) int {
	if dob != nil {
		return models.AgeAt(*dob, now)
	}
	if verifiedBirthYear != nil {
		age := now.UTC().Year() - *verifiedBirthYear
		if age > 0 {
			return age
		}
	}

	return 0
}
