package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/handlers/access"
	"app/jobs"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	var proxies []string
	return laravel.Options{
		Configure: func(_ *config.Config, env *config.Env) {
			proxies = env.List("TRUSTED_PROXIES")
		},
		Routes: laravel.Routes{
			Web:      routes.Web,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			if len(proxies) > 0 {
				m.Proxies = proxies
			}
			m.Web.Prepend(access.PrivateLinks{})
			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Jobs: jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	var user any
	if u := models.CurrentUser(r); u != nil {
		user = inertia.Props{"id": u.ID, "name": u.Name, "email": u.Email, "palette": u.Palette}
	}
	return inertia.Props{
		"name":        config.From(r).App.Name,
		"auth":        inertia.Props{"user": user},
		"login_error": r.Session().Get("login_error"),
	}, nil
}
