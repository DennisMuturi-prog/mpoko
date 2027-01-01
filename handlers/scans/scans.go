package scans

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type ScanQuery struct {
	Lat        *float64 `json:"lat"`
	Lng        *float64 `json:"lng"`
	RadiusKM   *float64 `json:"radius_km"`
	ServiceID  *int64   `json:"service_id"`
	MaxRateKES *int     `json:"max_rate_kes"`
}

func (f *ScanQuery) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Lat, rule.Between(-90, 90)),
		rule.Field(&f.Lng, rule.Between(-180, 180)),
		rule.Field(&f.ServiceID, rule.Min(1)),
		rule.Field(&f.MaxRateKES, rule.Min(1)),
	)
}

type ScanFiltersProp struct {
	Lat        *float64 `json:"lat"`
	Lng        *float64 `json:"lng"`
	RadiusKM   float64  `json:"radius_km"`
	ServiceID  *int64   `json:"service_id"`
	MaxRateKES *int     `json:"max_rate_kes"`
}

func Index(r *web.Request) *web.Response {
	var query ScanQuery
	if err := r.QueryInto(&query); err != nil {
		return web.Fail(err)
	}

	services, err := model.Query[models.Service]().
		WhereEq("active", true).
		OrderBy("sort_order").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	radiusKM := actions.NormalizeScanRadius(query.RadiusKM)
	hasLocation := query.Lat != nil && query.Lng != nil
	results := []actions.ScanResultCard{}
	totalCount := 0

	if hasLocation {
		user := models.CurrentUser(r)
		results, totalCount, err = actions.ScanNearbyWorkers(r, actions.ScanParams{
			ViewerID:   user.ID,
			Lat:        *query.Lat,
			Lng:        *query.Lng,
			RadiusKM:   radiusKM,
			ServiceID:  query.ServiceID,
			MaxRateKES: query.MaxRateKES,
		})
		if err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("Enjoyer/Scan", inertia.Props{
		"services":    services,
		"results":     results,
		"totalCount":  totalCount,
		"hasLocation": hasLocation,
		"filters": ScanFiltersProp{
			Lat:        query.Lat,
			Lng:        query.Lng,
			RadiusKM:   radiusKM,
			ServiceID:  query.ServiceID,
			MaxRateKES: query.MaxRateKES,
		},
	})
}
