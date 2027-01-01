package pokes

import (
	"context"
	"errors"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type StorePoke struct {
	ServiceIDs []int64 `json:"service_ids"`
	Note       string  `json:"note"`
}

func (f *StorePoke) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ServiceIDs, rule.Func(func(_ context.Context, field validation.Field) error {
			seen := make(map[int64]struct{}, len(f.ServiceIDs))
			for _, id := range f.ServiceIDs {
				if id <= 0 {
					return field.Fail("Please choose active Services offered by this Sex Worker.")
				}
				if _, dup := seen[id]; dup {
					return field.Fail("Each Service can only be selected once.")
				}
				seen[id] = struct{}{}
			}

			return nil
		})).Label("services"),
		rule.Field(&f.Note, rule.Max(actions.MaxPokeNoteRunes)).Label("note"),
	)
}

type SentPokeItem struct {
	ID                 int64                        `json:"id"`
	WorkerID           int64                        `json:"worker_id"`
	WorkerDisplayName  string                       `json:"worker_display_name"`
	WorkerAvailability models.WorkerAvailability    `json:"worker_availability"`
	ServiceBundle      *models.ServiceBundleSummary `json:"service_bundle"`
	Note               string                       `json:"note"`
	Status             models.PokeStatus            `json:"status"`
	ExpiresAt          time.Time                    `json:"expires_at"`
	RespondedAt        *time.Time                   `json:"responded_at"`
	CreatedAt          time.Time                    `json:"created_at"`
	ConversationID     *int64                       `json:"conversation_id"`
}

type sentPokeRow struct {
	ID                 int64                     `db:"id"`
	WorkerID           int64                     `db:"worker_id"`
	WorkerDisplayName  string                    `db:"worker_display_name"`
	WorkerAvailability models.WorkerAvailability `db:"worker_availability"`
	ServiceBundleID    *int64                    `db:"service_bundle_id"`
	Note               string                    `db:"note"`
	Status             models.PokeStatus         `db:"status"`
	ExpiresAt          time.Time                 `db:"expires_at"`
	RespondedAt        *time.Time                `db:"responded_at"`
	CreatedAt          time.Time                 `db:"created_at"`
	ConversationID     *int64                    `db:"conversation_id"`
}

func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	now := date.Now(r).UTC()

	rows, err := db.Table("pokes as p").
		Join("users as w", "w.id", "=", "p.worker_id").
		Join("sex_worker_profiles as swp", "swp.user_id", "=", "w.id").
		LeftJoin("conversations as c", "c.poke_id", "=", "p.id").
		Select(
			"p.id as id",
			"p.worker_id as worker_id",
			"w.display_name as worker_display_name",
			"swp.availability as worker_availability",
			"p.service_bundle_id as service_bundle_id",
			"p.note as note",
			"p.status as status",
			"p.expires_at as expires_at",
			"p.responded_at as responded_at",
			"p.created_at as created_at",
			"c.id as conversation_id",
		).
		WhereEq("p.enjoyer_id", user.ID).
		WhereNotExists(
			db.Table("blocks as b").
				WhereGroup(func(q *db.Query) *db.Query {
					return q.WhereEq("b.blocker_id", user.ID).WhereColumn("b.blocked_id", "=", "p.worker_id")
				}).
				OrWhereGroup(func(q *db.Query) *db.Query {
					return q.WhereColumn("b.blocker_id", "=", "p.worker_id").WhereEq("b.blocked_id", user.ID)
				}),
		).
		OrderByDesc("p.created_at").
		OrderByDesc("p.id").
		Get[sentPokeRow](r)
	if err != nil {
		return web.Fail(err)
	}

	bundleIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		if row.ServiceBundleID != nil {
			bundleIDs = append(bundleIDs, *row.ServiceBundleID)
		}
	}

	bundlesMap, err := actions.LoadServiceBundlesByID(r, bundleIDs)
	if err != nil {
		return web.Fail(err)
	}

	items := make([]SentPokeItem, 0, len(rows))
	for _, row := range rows {
		status := row.Status
		if status == models.PokePending && !row.ExpiresAt.After(now) {
			status = models.PokeExpired
		}

		var bundle *models.ServiceBundleSummary
		if row.ServiceBundleID != nil {
			if loaded, ok := bundlesMap[*row.ServiceBundleID]; ok {
				copyBundle := loaded
				bundle = &copyBundle
			}
		}

		items = append(items, SentPokeItem{
			ID:                 row.ID,
			WorkerID:           row.WorkerID,
			WorkerDisplayName:  row.WorkerDisplayName,
			WorkerAvailability: row.WorkerAvailability,
			ServiceBundle:      bundle,
			Note:               row.Note,
			Status:             status,
			ExpiresAt:          row.ExpiresAt,
			RespondedAt:        row.RespondedAt,
			CreatedAt:          row.CreatedAt,
			ConversationID:     row.ConversationID,
		})
	}

	return inertia.Render("Enjoyer/Pokes", inertia.Props{
		"pokes": items,
	})
}

func Store(r *web.Request) *web.Response {
	workerID, err := r.PathInt("user")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	form, err := r.Validate[StorePoke]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if _, err := actions.SendPoke(r, user, workerID, form.ServiceIDs, form.Note); err != nil {
		switch {
		case errors.Is(err, actions.ErrTargetWorkerNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrUserBlocked):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrPokeNoteTooLong):
			return web.Invalid("note", "Your Poke note may not exceed 200 characters.")
		case errors.Is(err, actions.ErrTargetWorkerUnavailable):
			return web.Invalid("poke", "This Sex Worker is not currently Online and cannot receive new Pokes.")
		case errors.Is(err, actions.ErrDuplicateBundleService):
			return web.Invalid("service_ids", "Each Service can only be selected once.")
		case errors.Is(err, actions.ErrInvalidBundleService), errors.Is(err, actions.ErrInvalidWorkerService):
			return web.Invalid("service_ids", "Please choose active Services offered by this Sex Worker.")
		case errors.Is(err, actions.ErrDuplicatePendingPoke):
			return web.Invalid("poke", "You already have a pending Poke with this Sex Worker.")
		case errors.Is(err, actions.ErrOpenConversationExists):
			return web.Invalid("poke", "You already have an open Conversation with this Sex Worker.")
		case errors.Is(err, actions.ErrPokeDeclineCooldown):
			return web.Invalid("poke", "Your previous Poke was declined. Please wait 24 hours before sending another Poke.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("enjoyer.pokes.index").With("status", "Poke sent! You will be notified when they respond.")
}

func Destroy(r *web.Request) *web.Response {
	pokeID, err := r.PathInt("poke")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}

	user := models.CurrentUser(r)
	if _, err := actions.WithdrawPoke(r, user, pokeID); err != nil {
		switch {
		case errors.Is(err, actions.ErrPokeNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, actions.ErrPokeForbidden):
			return web.Abort(http.StatusForbidden)
		case errors.Is(err, actions.ErrPokeExpired):
			return web.Invalid("poke", "That Poke has already expired.")
		case errors.Is(err, actions.ErrPokeNotPending):
			return web.Invalid("poke", "That Poke is no longer pending.")
		default:
			return web.Fail(err)
		}
	}

	return web.RedirectRoute("enjoyer.pokes.index").With("status", "Poke withdrawn.")
}
