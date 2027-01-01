package workerpokes

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type IncomingPokeItem struct {
	ID                        int64                        `json:"id"`
	EnjoyerID                 int64                        `json:"enjoyer_id"`
	DisplayName               string                       `json:"display_name"`
	Age                       int                          `json:"age"`
	RatingAverage             *float64                     `json:"rating_average"`
	RatingCount               int                          `json:"rating_count"`
	CompletedLinkUpsCount     int                          `json:"completed_link_ups_count"`
	EnRouteCancellationsCount int                          `json:"en_route_cancellations_count"`
	ServiceBundle             *models.ServiceBundleSummary `json:"service_bundle"`
	Note                      string                       `json:"note"`
	Status                    models.PokeStatus            `json:"status"`
	ExpiresAt                 time.Time                    `json:"expires_at"`
	RespondedAt               *time.Time                   `json:"responded_at"`
	CreatedAt                 time.Time                    `json:"created_at"`
	ConversationID            *int64                       `json:"conversation_id"`
}

type incomingPokeRow struct {
	ID              int64             `db:"id"`
	EnjoyerID       int64             `db:"enjoyer_id"`
	DisplayName     string            `db:"display_name"`
	DateOfBirth     *time.Time        `db:"date_of_birth"`
	ServiceBundleID *int64            `db:"service_bundle_id"`
	Note            string            `db:"note"`
	Status          models.PokeStatus `db:"status"`
	ExpiresAt       time.Time         `db:"expires_at"`
	RespondedAt     *time.Time        `db:"responded_at"`
	CreatedAt       time.Time         `db:"created_at"`
	ConversationID  *int64            `db:"conversation_id"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	now := date.Now(r).UTC()

	rows, err := db.Table("pokes as p").
		Join("users as e", "e.id", "=", "p.enjoyer_id").
		LeftJoin("conversations as c", "c.poke_id", "=", "p.id").
		Select(
			"p.id as id",
			"p.enjoyer_id as enjoyer_id",
			"e.display_name as display_name",
			"e.date_of_birth as date_of_birth",
			"p.service_bundle_id as service_bundle_id",
			"p.note as note",
			"p.status as status",
			"p.expires_at as expires_at",
			"p.responded_at as responded_at",
			"p.created_at as created_at",
			"c.id as conversation_id",
		).
		WhereEq("p.worker_id", user.ID).
		WhereNotExists(
			db.Table("blocks as b").
				WhereGroup(func(q *db.Query) *db.Query {
					return q.WhereEq("b.blocker_id", user.ID).WhereColumn("b.blocked_id", "=", "p.enjoyer_id")
				}).
				OrWhereGroup(func(q *db.Query) *db.Query {
					return q.WhereColumn("b.blocker_id", "=", "p.enjoyer_id").WhereEq("b.blocked_id", user.ID)
				}),
		).
		OrderByDesc("p.created_at").
		OrderByDesc("p.id").
		Get[incomingPokeRow](r)
	if err != nil {
		return web.Fail(err)
	}

	enjoyerIDs := make([]int64, 0, len(rows))
	bundleIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		enjoyerIDs = append(enjoyerIDs, row.EnjoyerID)
		if row.ServiceBundleID != nil {
			bundleIDs = append(bundleIDs, *row.ServiceBundleID)
		}
	}

	statsMap, err := actions.EnjoyerLinkUpStatsFor(r, enjoyerIDs)
	if err != nil {
		return web.Fail(err)
	}

	ratingsMap, err := actions.RatingAggregatesForUsers(r, enjoyerIDs)
	if err != nil {
		return web.Fail(err)
	}

	bundlesMap, err := actions.LoadServiceBundlesByID(r, bundleIDs)
	if err != nil {
		return web.Fail(err)
	}

	items := make([]IncomingPokeItem, 0, len(rows))
	for _, row := range rows {
		status := row.Status
		if status == models.PokePending && !row.ExpiresAt.After(now) {
			status = models.PokeExpired
		}

		age := 0
		if row.DateOfBirth != nil {
			age = models.AgeAt(*row.DateOfBirth, now)
		}

		var bundle *models.ServiceBundleSummary
		if row.ServiceBundleID != nil {
			if loaded, ok := bundlesMap[*row.ServiceBundleID]; ok {
				copyBundle := loaded
				bundle = &copyBundle
			}
		}

		stats := statsMap[row.EnjoyerID]
		ratingAgg := ratingsMap[row.EnjoyerID]
		items = append(items, IncomingPokeItem{
			ID:                        row.ID,
			EnjoyerID:                 row.EnjoyerID,
			DisplayName:               row.DisplayName,
			Age:                       age,
			RatingAverage:             ratingAgg.Average,
			RatingCount:               ratingAgg.Count,
			CompletedLinkUpsCount:     stats.CompletedLinkUpsCount,
			EnRouteCancellationsCount: stats.EnRouteCancellationsCount,
			ServiceBundle:             bundle,
			Note:                      row.Note,
			Status:                    status,
			ExpiresAt:                 row.ExpiresAt,
			RespondedAt:               row.RespondedAt,
			CreatedAt:                 row.CreatedAt,
			ConversationID:            row.ConversationID,
		})
	}

	return inertia.Render("Worker/Pokes", inertia.Props{
		"pokes": items,
	})
}
