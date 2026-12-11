package feature_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/httpclienttest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

const appComposer = `{
	"require": {
		"php": "^8.3",
		"laravel/framework": "^13.0",
		"inertiajs/inertia-laravel": "^3.0",
		"spatie/laravel-permission": "^6.0",
		"filament/filament": "^5.0"
	},
	"require-dev": {"barryvdh/laravel-debugbar": "^3.0"}
}`

func TestPastingAComposerFileShowsWhatCanMove(t *testing.T) {
	client := tests.New(t)
	port := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission"), func(_ *factory.Faker, p *models.Package) {
		p.RepoOwner, p.Official = "spatie", true
	}))

	client.Get("/plan").AssertOK().AssertSee("Check my app").AssertDontSee("Package by package")

	client.Post("/plan", url.Values{"composer": {appComposer}}).AssertOK().
		AssertSee("2 of 3").
		AssertSee("1 of 3").
		AssertSee(port.RepoName).
		AssertSee("https://laravel.com/go/docs/inertia").
		AssertSee("https://laravel.com/rust/docs/inertia").
		AssertSee("/php/filament/filament").
		AssertDontSee("/php/barryvdh/laravel-debugbar")

	client.Post("/plan", url.Values{"composer": {appComposer}, "dev": {"1"}}).AssertOK().
		AssertSee("2 of 4").
		AssertSee("/php/barryvdh/laravel-debugbar")
}

func TestABadComposerFileIsExplained(t *testing.T) {
	client := tests.New(t)

	for composer, want := range map[string]string{
		"":                     "Paste the contents of your composer.json.",
		`{"require": {`:        "valid JSON",
		`{"packages": []}`:     "No packages found.",
		`{"name": "acme/app"}`: "No packages found.",
	} {
		client.Post("/plan", url.Values{"composer": {composer}}).
			AssertStatus(http.StatusUnprocessableEntity).
			AssertSee(want)
	}
}

func TestAPackageTheFrameworkReplacesNeedsNoPort(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("packagist.org/packages/inertiajs/inertia-laravel.json", httpclienttest.JSON(map[string]any{
			"package": map[string]any{
				"name":        "inertiajs/inertia-laravel",
				"description": "The Laravel adapter for Inertia.js.",
				"repository":  "https://github.com/inertiajs/inertia-laravel",
				"abandoned":   false,
				"downloads":   map[string]any{"total": 1},
			},
		})).
		Respond("packagist.org/*", httpclienttest.Status(http.StatusNotFound))

	client.Get("/php/inertiajs/inertia-laravel").AssertOK().
		AssertSee("Built into Laravel Go and Laravel Rust.").
		AssertSee("https://laravel.com/go/docs/inertia").
		AssertDontSee("Not ported yet").
		AssertDontSee("noindex")

	client.Get("/php/inertiajs/inertia-laravel?format=md").AssertOK().AssertSee("Built into Laravel Go, so no port is needed")

	client.GetJSON("/api/ports?php_package=inertiajs/inertia-laravel").AssertOK().
		AssertJSONPath("data.status", "built_in").
		AssertJSONPath("data.built_in.go.feature", "Inertia")

	client.PostJSON("/api/migration-plan", map[string]any{"target": "go", "packages": []string{"inertiajs/inertia-laravel"}}).AssertOK().
		AssertJSONPath("data.summary.go.built_in", float64(1)).
		AssertJSONCount("data.summary.go.missing", 0)

	text, _ := toolText(t, mcpCall(t, client, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"plan_migration","arguments":{"packages":["inertiajs/inertia-laravel"]}}}`))
	if !strings.Contains(text, "Laravel Go: built in, no port needed.") {
		t.Fatalf("plan text:\n%s", text)
	}
}

func TestPortsOfLaravelsOwnPackagesAreLinkedWhoeverPublishesThem(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("packagist.org/packages/laravel/sanctum.json", httpclienttest.JSON(map[string]any{
			"package": map[string]any{
				"name":       "laravel/sanctum",
				"repository": "https://github.com/laravel/sanctum",
				"abandoned":  false,
				"downloads":  map[string]any{"total": 1},
			},
		})).
		Respond("packagist.org/*", httpclienttest.Status(http.StatusNotFound))

	pkg := client.Create(factories.Package.State(func(_ *factory.Faker, p *models.Package) {
		p.RepoOwner, p.RepoName, p.PortedFrom = "orhan17", "laravel-sanctum-go", nil
	}))

	if linked, err := actions.LinkPorts(client.Context()); err != nil || linked != 1 {
		t.Fatalf("linked = %d, err = %v", linked, err)
	}
	client.AssertDatabaseHas("packages", db.Values{"id": pkg.ID, "ported_from": "laravel/sanctum", "official": false})
}
