package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/agents"
	"app/handlers/badge"
	"app/handlers/home"
	"app/handlers/packages"
	"app/handlers/php"
	"app/handlers/plan"
	"app/handlers/portrequests"
	"app/handlers/sitemap"
	"app/support/catalog"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", home.Show).Name("home")

	route.Get("/packages", packages.Index).Name("packages.index")
	route.Get("/packages/{language}/{owner}/{name}", packages.Show).Name("packages.show")
	// The lists people search for by name: a language, a category in a
	// language, and a language's agent skills. Browse redirects here.
	route.Get("/go", packages.Language(catalog.Go)).Name("go")
	route.Get("/rust", packages.Language(catalog.Rust)).Name("rust")
	route.Get("/go/{category}", packages.LanguageSection(catalog.Go)).Name("go.section")
	route.Get("/rust/{category}", packages.LanguageSection(catalog.Rust)).Name("rust.section")
	route.Post("/packages", packages.Store).Name("packages.store").
		Middleware(middleware.ThrottlePerHour(10).WithBucket("submissions"))

	// A PHP package Ferry hasn't seen is read from Packagist, so lookups are
	// throttled.
	route.Get("/php", php.Index).Name("php.index")
	route.Get("/php/{vendor}", php.Vendor).Name("php.vendor")
	route.Get("/php/{vendor}/{name}", php.Show).Name("php.show").
		Middleware(middleware.ThrottlePerMinute(60).WithBucket("php"))

	route.Get("/plan", plan.Show).Name("plan.show")
	route.Post("/plan", plan.Create).Name("plan.create").
		Middleware(middleware.ThrottlePerMinute(30).WithBucket("plan"))

	route.Post("/port-requests", portrequests.Store).Name("port-requests.store").
		Middleware(middleware.ThrottlePerHour(20).WithBucket("port-requests"))

	route.Get("/sitemap.xml", sitemap.Show)
	route.Get("/robots.txt", sitemap.Robots)
	route.Get("/badge/{language}/{owner}/{name}", badge.Show).Name("badge")
	route.Get("/indexnow.txt", sitemap.IndexNowKey)

	route.Get("/agents", agents.Show).Name("agents")
	route.Get("/llms.txt", agents.LLMs)
	route.Get("/llms-full.txt", agents.LLMsFull)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
