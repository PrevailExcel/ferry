package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/agents"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	api := route.Middleware(middleware.ThrottlePerMinute(120).WithBucket("api"))
	api.Get("/packages", agents.PackagesIndex).Name("api.packages.index")
	api.Get("/packages/{language}/{owner}/{name}", agents.PackagesShow).Name("api.packages.show")
	api.Get("/ports", agents.PortsShow).Name("api.ports.show")
	api.Get("/php/{vendor}/{name}", agents.PhpShow).Name("api.php.show").
		Middleware(middleware.ThrottlePerMinute(60).WithBucket("api-php"))
	api.Get("/lineage", agents.LineageIndex).Name("api.lineage.index")
	api.Post("/migration-plan", agents.MigrationPlan).Name("api.migration-plan")
	api.Get("/categories", agents.CategoriesIndex).Name("api.categories.index")

	route.Post("/port-requests", agents.PortRequestsStore).Name("api.port-requests.store").
		Middleware(middleware.ThrottlePerHour(30).WithBucket("api-port-requests"))
}

// Bare routes skip sessions and CSRF: the MCP endpoint is called by agents,
// not browsers...
func Bare(route *routing.Router, cfg *config.Config) {
	route.Any("/mcp", agents.MCP).Name("mcp").
		Middleware(middleware.ThrottlePerMinute(120).WithBucket("mcp"))
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
