package bootstrap

import (
	"context"
	"html/template"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/head"
	"go.laravel.com/str"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:    routes.Web,
			API:    routes.API,
			Bare:   routes.Bare,
			Health: "/up",
		},
		// nginx runs on the same server and forwards every request, so trust it
		// for the visitor's IP (which the throttles count by) and for https...
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Proxies = []string{"127.0.0.1", "::1"}
		},
		Views: resources.Views,
		ViewFuncs: func(ctx context.Context) template.FuncMap {
			return template.FuncMap{
				"limit": str.Limit,
			}
		},
		Head: head.Config{
			Defaults: head.Head{
				Description:   "Find the Go and Rust versions of the Laravel packages you already use, and everything built new for Laravel Go and Laravel Rust.",
				Canonical:     head.CurrentURL(),
				Type:          "website",
				SiteName:      "Ferry",
				TitleTemplate: "%s · Ferry",
				TwitterCard:   "summary_large_image",
				Images: []head.Image{{
					URL:    "/og-image.png?v=2",
					Alt:    "Ferry: Laravel packages, ported to Go and Rust",
					Width:  1200,
					Height: 630,
				}},
			},
		},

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
