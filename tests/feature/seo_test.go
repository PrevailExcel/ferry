package feature_test

import (
	"net/http"
	"testing"

	"go.laravel.com/factory"
	"go.laravel.com/httpclienttest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestPackagePagesCarryStructuredDataAndQuickAnswers(t *testing.T) {
	client := tests.New(t)
	pkg := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission"), func(_ *factory.Faker, p *models.Package) {
		p.Official, p.RepoOwner = true, "spatie"
		p.Parity = new("complete")
	}))

	res := client.Get(pkg.Path()).AssertOK()
	res.AssertSee(`"@type":"SoftwareSourceCode"`).
		AssertSee(`"isBasedOn"`).
		AssertSee(`"@type":"BreadcrumbList"`).
		AssertSee(`"@type":"FAQPage"`).
		AssertSee("Quick answers").
		AssertSee("Is " + pkg.RepoName + " a port of spatie/laravel-permission?").
		AssertSee("official port").
		AssertSee("official Laravel Go port of spatie/laravel-permission").
		AssertSee("/badge/go/spatie/" + pkg.RepoName)
}

func TestPhpPagesAnswerWhetherAPortExists(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))
	client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission")))

	res := client.Get("/php/spatie/laravel-permission").AssertOK()
	res.AssertSee("Is there a Laravel Go version of spatie/laravel-permission?").
		AssertSee("Is there a Laravel Rust version of spatie/laravel-permission?").
		AssertSee("Not yet.").
		AssertSee(`"@type":"ItemList"`).
		AssertDontSee("noindex")

	client.Get("/php/unicodeveloper/laravel-paystack").AssertOK().AssertSee("noindex, follow")
}

func TestSearchResultsAreNotIndexed(t *testing.T) {
	client := tests.New(t)

	client.Get("/packages?q=pdf&exact=1").AssertOK().AssertSee("noindex, follow")
	client.Get("/packages?language=go").AssertOK().AssertDontSee("noindex")
}

func TestTheHomePageDescribesTheSite(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertSee(`"@type":"WebSite"`).AssertSee(`"@type":"SearchAction"`)
}

func TestRobotsWelcomesAICrawlersAndPointsAtTheSitemap(t *testing.T) {
	client := tests.New(t)

	res := client.Get("/robots.txt").AssertOK()
	for _, want := range []string{"User-agent: GPTBot", "User-agent: ClaudeBot", "User-agent: PerplexityBot", "Disallow: /api/", "Sitemap: "} {
		res.AssertSee(want)
	}
}

func TestTheSitemapListsLineagePages(t *testing.T) {
	client := tests.New(t)
	pkg := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-backup")))
	if _, err := actions.RequestPort(client.Context(), "barryvdh/laravel-dompdf"); err != nil {
		t.Fatal(err)
	}

	res := client.Get("/sitemap.xml").AssertOK()
	res.AssertSee("/php/spatie/laravel-backup").AssertSee("/php/barryvdh/laravel-dompdf").AssertSee(pkg.Path()).AssertSee("<loc>")
}

func TestTheBadgeDescribesThePackage(t *testing.T) {
	client := tests.New(t)
	port := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-backup")))
	built := client.Create(factories.Package.State(factories.Rust))

	client.Get("/badge/go/"+port.RepoOwner+"/"+port.RepoName).AssertOK().
		AssertHeaderContains("Content-Type", "image/svg+xml").
		AssertSee("Laravel Go port")
	client.Get("/badge/rust/" + built.RepoOwner + "/" + built.RepoName).AssertOK().AssertSee("Laravel Rust package")
	client.Get("/badge/php/x/y").AssertStatus(http.StatusNotFound)
}

func TestIndexNowIsPingedOnlyWithAKey(t *testing.T) {
	client := tests.New(t)
	fake := httpclienttest.New(client).Respond("api.indexnow.org/*", httpclienttest.Status(http.StatusAccepted))

	if err := actions.PingIndexNow(client.Context(), []string{"/php/spatie/laravel-backup"}); err != nil {
		t.Fatal(err)
	}
	fake.AssertNothingSent()
	client.Get("/indexnow.txt").AssertNotFound()
}
