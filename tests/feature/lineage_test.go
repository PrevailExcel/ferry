package feature_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

// fakePackagist answers for spatie/laravel-permission and
// unicodeveloper/laravel-paystack, and 404 for anything else.
func fakePackagist(fake *httpclienttest.Fake) *httpclienttest.Fake {
	return fake.
		Respond("packagist.org/packages/spatie/laravel-permission.json", httpclienttest.JSON(map[string]any{
			"package": map[string]any{
				"name":        "spatie/laravel-permission",
				"description": "Permission handling for Laravel 8.0 and up",
				"repository":  "https://github.com/spatie/laravel-permission",
				"favers":      12500,
				"abandoned":   false,
				"downloads":   map[string]any{"total": 90000000},
			},
		})).
		Respond("packagist.org/packages/unicodeveloper/laravel-paystack.json", httpclienttest.JSON(map[string]any{
			"package": map[string]any{
				"name":        "unicodeveloper/laravel-paystack",
				"description": "A Laravel Package for Paystack",
				"repository":  "https://github.com/unicodeveloper/laravel-paystack",
				"favers":      600,
				"abandoned":   "paystack/paystack-php",
				"downloads":   map[string]any{"total": 1500000},
			},
		})).
		Respond("packagist.org/*", httpclienttest.Status(http.StatusNotFound))
}

func TestAPortByThePhpPackagesMaintainersIsOfficial(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))
	ctx := client.Context()

	official := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission"), func(_ *factory.Faker, p *models.Package) {
		p.RepoOwner = "Spatie"
	}))
	community := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission")))

	for _, pkg := range []*models.Package{&official, &community} {
		if err := actions.RefreshLineage(ctx, pkg); err != nil {
			t.Fatal(err)
		}
	}

	if !official.Official || community.Official {
		t.Fatalf("official = %v, community = %v", official.Official, community.Official)
	}
	client.AssertDatabaseHas("php_packages", db.Values{"name": "spatie/laravel-permission", "repo_owner": "spatie", "downloads": 90000000})
}

func TestImportingReadsFerryJSON(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	fake := httpclienttest.New(client).
		Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/ferry.json", httpclienttest.Text(`{"ports":"unicodeveloper/laravel-paystack","parity":"partial","missing":["Split payments","Bulk transfers"]}`))
	fakePackagist(fakeGitHubRepository(fake, "module github.com/PrevailExcel/laravel-go-paystack\n\nrequire go.laravel.com v0.2.0\n"))

	pkg, err := actions.ImportRepository(client.Context(), paystack, models.Submitted)
	if err != nil {
		t.Fatal(err)
	}

	if pkg.ParityLevel() != "partial" || strings.Join(pkg.MissingList(), "|") != "Split payments|Bulk transfers" {
		t.Fatalf("parity = %q, missing = %v", pkg.ParityLevel(), pkg.MissingList())
	}
	if pkg.Official {
		t.Fatal("a port by someone other than the maintainers isn't official")
	}
	client.AssertDatabaseHas("php_packages", db.Values{"name": "unicodeveloper/laravel-paystack", "abandoned": true, "replacement": "paystack/paystack-php"})
}

func TestAMalformedFerryJSONIsRecordedNotFatal(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	fake := httpclienttest.New(client).
		Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/ferry.json", httpclienttest.Text(`{"parity":"mostly"}`))
	fakePackagist(fakeGitHubRepository(fake, "module github.com/PrevailExcel/laravel-go-paystack\n\nrequire go.laravel.com v0.2.0\n"))

	pkg, err := actions.ImportRepository(client.Context(), paystack, models.Submitted)
	if err != nil {
		t.Fatal(err)
	}
	if pkg.ManifestError == nil || !strings.Contains(*pkg.ManifestError, "parity") || pkg.Parity != nil {
		t.Fatalf("manifest error = %v, parity = %v", pkg.ManifestError, pkg.Parity)
	}

	client.Get(pkg.Path()).AssertOK().AssertSee("ferry.json couldn't be read")
}

func TestMaintenanceComesFromTheLatestPushOrRelease(t *testing.T) {
	old := time.Now().AddDate(-2, 0, 0)
	recent := time.Now().AddDate(0, 0, -10)

	if (models.Package{PushedAt: &old}).Maintenance().Status != "stale" {
		t.Fatal("two years without a push is stale")
	}
	if (models.Package{PushedAt: &old, ReleasedAt: &recent}).Maintenance().Status != "active" {
		t.Fatal("a recent release is activity")
	}
	if (models.Package{PushedAt: &recent, Archived: true}).Maintenance().Status != "archived" {
		t.Fatal("archived wins")
	}
}

func TestThePhpPageShowsEveryPortOfficialFirst(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))

	community := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission"), func(_ *factory.Faker, p *models.Package) {
		p.Stars = 500
	}))
	official := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission"), func(_ *factory.Faker, p *models.Package) {
		p.RepoOwner, p.Official, p.Stars = "spatie", true, 3
		p.Parity = new("complete")
	}))

	res := client.Get("/php/spatie/laravel-permission").AssertOK()
	res.AssertSeeInOrder(official.RepoName, community.RepoName)
	res.AssertSee("Official port").AssertSee("Community port").AssertSee("Feature complete").AssertSee("Not ported yet").AssertSee("Permission handling for Laravel")

	client.Get("/php/Spatie/Laravel-Permission").AssertRedirect("/php/spatie/laravel-permission")

	md := client.Get("/php/spatie/laravel-permission?format=md").AssertOK()
	md.AssertHeaderContains("Content-Type", "text/markdown")
	md.AssertSee("# spatie/laravel-permission in Laravel Go and Laravel Rust").AssertSee("Official port, published by the maintainers").AssertSee("No Laravel Rust port is listed yet")
}

func TestThePhpPageWorksForUnportedPackagesAnd404sForUnknownOnes(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))

	client.Get("/php/unicodeveloper/laravel-paystack").AssertOK().
		AssertSee("No Laravel Go or Laravel Rust port yet").AssertSee("I need this in Laravel Go").AssertSee("Abandoned on Packagist")

	client.Get("/php/nobody/nothing").AssertNotFound()
	client.Get("/php/not%20a/package").AssertNotFound()
}

func TestSearchingForAComposerNameOpensItsLineage(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))
	client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission")))
	repo := client.Create(factories.Package)

	client.Get("/packages?q=spatie/laravel-permission").AssertRedirect("/php/spatie/laravel-permission")
	client.Get("/packages?q=" + repo.RepoOwner + "/" + repo.RepoName).AssertOK()
	client.Get("/packages?q=nobody/nothing").AssertOK()
	client.Get("/packages?q=spatie/laravel-permission&exact=1").AssertOK()
}

func TestBrowseFiltersOfficialAndCommunityPorts(t *testing.T) {
	client := tests.New(t)
	official := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-backup"), func(_ *factory.Faker, p *models.Package) {
		p.Official = true
	}))
	community := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-backup")))

	client.Get("/packages?origin=official").AssertOK().AssertSee(official.RepoName).AssertDontSee(community.RepoName)
	client.Get("/packages?origin=community").AssertOK().AssertSee(community.RepoName).AssertDontSee(official.RepoName)
}

func TestTheLineageAPI(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))
	port := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission"), func(_ *factory.Faker, p *models.Package) {
		p.Parity = new("partial")
		p.MissingFeatures = new("Wildcard permissions\nTeams")
	}))
	if _, err := actions.RequestPort(client.Context(), "barryvdh/laravel-dompdf"); err != nil {
		t.Fatal(err)
	}

	client.GetJSON("/api/php/spatie/laravel-permission").AssertOK().
		AssertJSONPath("data.status", "go_only").
		AssertJSONPath("data.original.downloads", float64(90000000)).
		AssertJSONPath("data.go.0.name", port.RepoName).
		AssertJSONPath("data.go.0.origin", "community_port").
		AssertJSONPath("data.go.0.parity.level", "partial").
		AssertJSONCount("data.go.0.parity.missing", 2)

	client.GetJSON("/api/php/nobody/nothing").AssertNotFound()

	client.GetJSON("/api/lineage").AssertOK().
		AssertJSONCount("data", 2).
		AssertJSONPath("data.0.php_package", "barryvdh/laravel-dompdf").
		AssertJSONPath("data.0.status", "not_ported").
		AssertJSONPath("data.1.php_package", "spatie/laravel-permission").
		AssertJSONPath("meta.by_status.go_only", float64(1))
}

func TestAMigrationPlanMapsComposerJSON(t *testing.T) {
	client := tests.New(t)
	stale := time.Now().AddDate(-3, 0, 0)
	client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission"), func(_ *factory.Faker, p *models.Package) {
		p.RepoName, p.Stars, p.PushedAt = "popular-but-stale", 900, &stale
	}))
	client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission"), func(_ *factory.Faker, p *models.Package) {
		p.RepoName, p.Official, p.Stars = "official-port", true, 5
	}))

	composer := `{"require":{"php":"^8.2","laravel/framework":"^12.0","spatie/laravel-permission":"^6.0","ext-json":"*"},"require-dev":{"barryvdh/laravel-debugbar":"^3.0"}}`
	res := client.PostJSON("/api/migration-plan", map[string]any{"target": "go", "composer": composer}).AssertOK()
	res.AssertJSONPath("data.summary.total", float64(3)).
		AssertJSONPath("data.summary.framework", float64(1)).
		AssertJSONPath("data.summary.go.ported", float64(1)).
		AssertJSONPath("data.summary.go.missing.0", "barryvdh/laravel-debugbar").
		AssertJSONPath("data.packages.0.php_package", "laravel/framework").
		AssertJSONPath("data.packages.0.status", "framework").
		AssertJSONPath("data.packages.1.go.recommended.name", "official-port").
		AssertJSONPath("data.packages.1.go.alternatives.0.name", "popular-but-stale").
		AssertJSONCount("data.skipped", 2)

	client.PostJSON("/api/migration-plan", map[string]any{}).AssertStatus(http.StatusUnprocessableEntity)
	client.PostJSON("/api/migration-plan", map[string]any{"packages": []string{"a/b"}, "target": "php"}).AssertStatus(http.StatusUnprocessableEntity)

	text, structured := toolText(t, mcpCall(t, client, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"plan_migration","arguments":{"packages":["spatie/laravel-permission","laravel/framework"]}}}`))
	for _, want := range []string{"# Migration plan", "Laravel Go: use ", "official-port", "Alternatives: ", "Laravel Rust: no port yet", "belong to the framework"} {
		if !strings.Contains(text, want) {
			t.Errorf("plan text is missing %q:\n%s", want, text)
		}
	}
	if structured["summary"].(map[string]any)["total"].(float64) != 2 {
		t.Fatalf("structured = %v", structured)
	}
}

func TestSettingPortedFromMarksOfficialPorts(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))
	pkg := client.Create(factories.Package.State(func(_ *factory.Faker, p *models.Package) { p.RepoOwner = "spatie" }))

	if err := model.Update(client.Context(), &pkg, db.Values{"ported_from": "spatie/laravel-permission"}); err != nil {
		t.Fatal(err)
	}
	if err := actions.RefreshLineage(client.Context(), &pkg); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("packages", db.Values{"id": pkg.ID, "official": true})
}

func TestPortsAreLinkedByTheirNames(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))

	official := client.Create(factories.Package.State(func(_ *factory.Faker, p *models.Package) {
		p.RepoOwner, p.RepoName, p.PortedFrom = "spatie", "laravel-permission-go", nil
	}))
	unrelated := client.Create(factories.Package.State(func(_ *factory.Faker, p *models.Package) {
		p.RepoOwner, p.RepoName, p.PortedFrom = "someone", "laravel-unheard-of-rust", nil
	}))

	linked, err := actions.LinkPorts(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if linked != 1 {
		t.Fatalf("linked = %d", linked)
	}

	client.AssertDatabaseHas("packages", db.Values{"id": official.ID, "ported_from": "spatie/laravel-permission", "official": true})
	still, err := model.Query[models.Package]().WhereEq("id", unrelated.ID).First(client.Context())
	if err != nil || still.PortedFrom != nil {
		t.Fatalf("unrelated package linked to %v (%v)", still.PortedFrom, err)
	}
}
