package feature_test

import (
	"testing"

	"go.laravel.com/factory"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestLanguagePagesIntroduceTheirPackages(t *testing.T) {
	client := tests.New(t)
	port := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission"), func(_ *factory.Faker, p *models.Package) {
		p.Stars = 40
	}))
	rust := client.Create(factories.Package.State(factories.Rust))

	client.Get("/go").AssertOK().
		AssertSee("Laravel Go packages and agent skills · Ferry").
		AssertSee("Ferry lists 1 package for Laravel Go.").
		AssertSee("One of them is a port of a Laravel PHP package.").
		AssertSee("What packages are there for Laravel Go?").
		AssertSee(port.RepoOwner + "/" + port.RepoName + " (40 stars)").
		AssertSee(`"@type":"FAQPage"`).
		AssertSee(`"@type":"ItemList"`).
		AssertSee(`href="/rust"`).
		AssertDontSee(rust.RepoName)

	client.Get("/rust").AssertOK().AssertSee(rust.RepoName).AssertSee("Cargo.toml").AssertDontSee(port.RepoName)
}

func TestCategoryPagesUseTheWordsPeopleSearchWith(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	ai, err := model.Query[models.Category]().WhereEq("slug", "ai-and-agents").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	mcp := client.Create(factories.Package.State(factories.Rust, func(_ *factory.Faker, p *models.Package) {
		p.CategoryID = &ai.ID
	}))

	client.Get("/rust/ai-and-agents").AssertOK().
		AssertSee("AI, LLM and MCP packages for Laravel Rust").
		AssertSee("What are the best AI, LLM and MCP packages for Laravel Rust?").
		AssertSee(mcp.RepoName).
		AssertSee(`href="/go/ai-and-agents"`).
		AssertDontSee("noindex")

	// The same category in Go has nothing yet: shown, but not indexed.
	client.Get("/go/ai-and-agents").AssertOK().AssertSee("noindex, follow")
	client.Get("/go/not-a-category").AssertNotFound()

	client.Get("/packages?language=rust&category=ai-and-agents").AssertRedirect("/rust/ai-and-agents")
	client.Get("/packages?language=rust&category=ai-and-agents&sort=newest").AssertOK()

	client.Get(mcp.Path()).AssertOK().AssertSee(`href="/rust/ai-and-agents"`)
}

func TestSkillPagesListOnlySkills(t *testing.T) {
	client := tests.New(t)
	skills := client.Create(factories.Package.State(factories.SkillRepository))
	pkg := client.Create(factories.Package)

	client.Get("/go/skills").AssertOK().
		AssertSee("Agent skills for Laravel Go").
		AssertSee(skills.RepoName).
		AssertDontSee(pkg.RepoName)
	client.Get("/packages?language=go&kind=skill").AssertRedirect("/go/skills")
}

func TestVendorPagesGatherAVendorsPorts(t *testing.T) {
	client := tests.New(t)
	permission := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission")))
	backup := client.Create(factories.Package.State(factories.Rust, factories.PortOf("spatie/laravel-backup")))
	other := client.Create(factories.Package.State(factories.PortOf("barryvdh/laravel-dompdf")))

	client.Get("/php/spatie").AssertOK().
		AssertSee("spatie packages in Go and Rust").
		AssertSee("/php/spatie/laravel-permission").
		AssertSee("/php/spatie/laravel-backup").
		AssertSee(permission.RepoName).
		AssertSee(backup.RepoName).
		AssertSee("Are there Laravel Go versions of spatie packages?").
		AssertSee("Yes, for one: spatie/laravel-permission.").
		AssertDontSee(other.RepoName).
		AssertDontSee("noindex")

	client.Get("/php/Spatie").AssertRedirect("/php/spatie")
	client.Get("/php/nobody").AssertOK().AssertSee("noindex, follow")
	client.Get("/php").AssertOK().AssertSee(`href="/php/spatie"`).AssertSee(`href="/php/barryvdh"`)
	client.Get("/sitemap.xml").AssertOK().
		AssertSee("/php/spatie</loc>").
		AssertSee("/go</loc>").
		AssertSee("/rust</loc>")
}

func TestSitemapPagesAreWhatIndexNowPings(t *testing.T) {
	client := tests.New(t)
	pkg := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission")))

	pages, err := actions.SitemapPages(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	have := map[string]bool{}
	for _, p := range pages {
		have[p.Path] = true
	}
	for _, want := range []string{"/", "/go", "/rust", "/php/spatie", "/php/spatie/laravel-permission", pkg.Path()} {
		if !have[want] {
			t.Errorf("sitemap pages lack %s", want)
		}
	}
}
