package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/vite"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
	"app/support/authguard"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:          share,
				Version:        inertiaVersion,
				ErrorPage:      "Error",
				EncryptHistory: true,
			})

			m.Web.Append(authguard.RejectSuspended{})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

type sharedWorkerAvailabilityRow struct {
	Availability models.WorkerAvailability `db:"availability"`
}

func inertiaVersion(r *web.Request) string {
	v := vite.From(r)
	if _, hot := v.HotURL(); hot {
		return "dev"
	}

	hash, _ := v.ManifestHash()

	return hash
}

func share(r *web.Request) (inertia.Props, error) {
	var authUser *models.AuthUser
	var workerAvailability *models.WorkerAvailability
	var heartbeatIntervalSeconds int

	if user := models.CurrentUser(r); user != nil && !user.IsSuspended() {
		summary := user.AuthUser(date.Now(r))
		authUser = &summary

		if user.IsSexWorker() {
			row, err := db.Table("sex_worker_profiles").
				Select("availability").
				WhereEq("user_id", user.ID).
				First[sharedWorkerAvailabilityRow](r)
			if err == nil {
				avail := row.Availability
				workerAvailability = &avail
			} else if !db.IsNotFound(err) {
				return nil, err
			}

			heartbeatIntervalSeconds = int(services.From(r).OnlineHeartbeatInterval.Seconds())
		}
	}

	return inertia.Props{
		"name": config.From(r).App.Name,
		"auth": map[string]any{
			"user": authUser,
		},
		"worker_availability":               workerAvailability,
		"worker_heartbeat_interval_seconds": heartbeatIntervalSeconds,
		"flash": map[string]any{
			"status": r.Session().Get("status"),
			"error":  r.Session().Get("error"),
		},
	}, nil
}
