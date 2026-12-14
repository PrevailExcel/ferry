package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestImportingAPortsListKeepsEveryPackageInStep(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	fake := httpclienttest.New(client).
		Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/ferry.json", httpclienttest.NewSequence(
			httpclienttest.Text(`{"ports":["unicodeveloper/laravel-paystack","yabacon/paystack-php","PrevailExcel/laravel-paystack-webhooks"],"parity":"partial"}`),
			httpclienttest.Text(`{"ports":["unicodeveloper/laravel-paystack","prevailexcel/laravel-paystack-webhooks"],"parity":"partial"}`),
			httpclienttest.Status(404),
		))
	fakePackagist(fakeGitHubRepository(fake, "module github.com/PrevailExcel/laravel-go-paystack\n\nrequire go.laravel.com v0.2.0\n"))

	pkg, err := actions.ImportRepository(client.Context(), paystack, models.Submitted)
	if err != nil {
		t.Fatal(err)
	}
	if pkg.PortedFrom == nil || *pkg.PortedFrom != "unicodeveloper/laravel-paystack" || pkg.Official {
		t.Fatalf("main port: ported_from = %v, official = %v", pkg.PortedFrom, pkg.Official)
	}
	// Official is worked out for each PHP package: the same owner publishes
	// the webhooks package, but not yabacon's.
	client.AssertDatabaseHas("also_ports", db.Values{"package_id": pkg.ID, "php_package": "yabacon/paystack-php", "official": false})
	client.AssertDatabaseHas("also_ports", db.Values{"package_id": pkg.ID, "php_package": "prevailexcel/laravel-paystack-webhooks", "official": true})

	if _, err := actions.ImportRepository(client.Context(), paystack, models.Submitted); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseMissing("also_ports", db.Values{"php_package": "yabacon/paystack-php"})
	client.AssertDatabaseHas("also_ports", db.Values{"package_id": pkg.ID, "php_package": "prevailexcel/laravel-paystack-webhooks"})

	// Removing ferry.json removes what it declared.
	if _, err := actions.ImportRepository(client.Context(), paystack, models.Submitted); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("also_ports", 0)
}

func TestABadPortsListIsReportedNotFatal(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	fake := httpclienttest.New(client).
		Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/ferry.json", httpclienttest.Text(`{"ports":["unicodeveloper/laravel-paystack","not a package"]}`))
	fakePackagist(fakeGitHubRepository(fake, "module github.com/PrevailExcel/laravel-go-paystack\n\nrequire go.laravel.com v0.2.0\n"))

	pkg, err := actions.ImportRepository(client.Context(), paystack, models.Submitted)
	if err != nil {
		t.Fatal(err)
	}
	if pkg.ManifestError == nil || !strings.Contains(*pkg.ManifestError, "not a package") {
		t.Fatalf("manifest error = %v", pkg.ManifestError)
	}
	client.AssertDatabaseCount("also_ports", 0)
}

func TestAPortIsListedForEveryPackageItPorts(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))
	ctx := client.Context()

	pdf := client.Create(factories.Package.State(factories.Rust, factories.PortOf("spatie/laravel-pdf"), func(_ *factory.Faker, p *models.Package) {
		p.RepoOwner, p.RepoName, p.Module, p.Stars = "rivervo", "laravel-pdf", "laravel-pdf", 40
		p.Parity = new("partial")
		p.MissingFeatures = new("Headless Chrome driver")
	}))
	if err := model.Create(ctx, &models.AlsoPort{PackageID: pdf.ID, PhpPackage: "barryvdh/laravel-dompdf"}); err != nil {
		t.Fatal(err)
	}
	direct := client.Create(factories.Package.State(factories.Rust, factories.PortOf("barryvdh/laravel-dompdf"), func(_ *factory.Faker, p *models.Package) {
		p.Stars = 1
	}))

	// The PHP page lists both, the direct port first despite fewer stars,
	// and doesn't present the main package's parity as dompdf's.
	client.Get("/php/barryvdh/laravel-dompdf").AssertOK().
		AssertSee("rivervo/laravel-pdf").
		AssertSee("Ports this too").
		AssertSee("Main package:").
		AssertSee("Declared for spatie/laravel-pdf").
		AssertDontSee("Headless Chrome driver").
		AssertSee("Ported to Laravel Rust.")

	client.GetJSON("/api/php/barryvdh/laravel-dompdf").AssertOK().
		AssertJSONPath("data.status", "rust_only").
		AssertJSONCount("data.rust", 2).
		AssertJSONPath("data.rust.0.name", direct.RepoName).
		AssertJSONPath("data.rust.1.name", "laravel-pdf").
		AssertJSONPath("data.rust.1.ported_from", "spatie/laravel-pdf").
		AssertJSONPath("data.rust.1.ports.0", "spatie/laravel-pdf").
		AssertJSONPath("data.rust.1.ports.1", "barryvdh/laravel-dompdf").
		AssertJSONPath("data.rust.1.origin", "community_port").
		AssertJSONPathWhere("data.rust.1.parity", func(v any) bool { return v == nil })

	// The main package's page is unchanged: the port is its own, with its
	// parity, and says what else it covers.
	client.GetJSON("/api/php/spatie/laravel-pdf").AssertOK().
		AssertJSONPath("data.rust.0.name", "laravel-pdf").
		AssertJSONPath("data.rust.0.parity.level", "partial")

	md := client.Get("/php/barryvdh/laravel-dompdf?format=md").AssertOK()
	md.AssertSee("Community port of barryvdh/laravel-dompdf; its main package is spatie/laravel-pdf").
		AssertSee("Parity: declared for spatie/laravel-pdf only")

	// The package's own page and API name what else it covers.
	client.Get(pdf.Path()).AssertOK().AssertSee("Also ports").AssertSee("/php/barryvdh/laravel-dompdf")
	client.GetJSON("/api/packages/rust/rivervo/laravel-pdf").AssertOK().
		AssertJSONPath("data.ports.0", "spatie/laravel-pdf").
		AssertJSONPath("data.ports.1", "barryvdh/laravel-dompdf")

	// Searching for the covered package finds the port.
	client.GetJSON("/api/packages?q=dompdf").AssertOK().
		AssertJSONFragment(map[string]any{"name": "laravel-pdf", "owner": "rivervo"})

	// The migration map lists the covered package with both ports.
	client.Get("/php").AssertOK().
		AssertSeeInOrder("barryvdh/laravel-dompdf", direct.RepoName, "rivervo/laravel-pdf", "spatie/laravel-pdf")
}

func TestAPlanPrefersAPortWhoseMainPackageThisIs(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	pdf := client.Create(factories.Package.State(factories.Rust, factories.PortOf("spatie/laravel-pdf"), func(_ *factory.Faker, p *models.Package) {
		p.RepoOwner, p.RepoName, p.Module, p.Stars = "rivervo", "laravel-pdf", "laravel-pdf", 40
	}))
	if err := model.Create(ctx, &models.AlsoPort{PackageID: pdf.ID, PhpPackage: "barryvdh/laravel-dompdf"}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &models.AlsoPort{PackageID: pdf.ID, PhpPackage: "dompdf/dompdf"}); err != nil {
		t.Fatal(err)
	}
	direct := client.Create(factories.Package.State(factories.Rust, factories.PortOf("barryvdh/laravel-dompdf"), func(_ *factory.Faker, p *models.Package) {
		p.Stars = 1
	}))

	composer := `{"require":{"barryvdh/laravel-dompdf":"^3.0","dompdf/dompdf":"^3.0"}}`
	client.PostJSON("/api/migration-plan", map[string]any{"target": "rust", "composer": composer}).AssertOK().
		AssertJSONPath("data.summary.rust.ported", float64(2)).
		AssertJSONCount("data.summary.rust.missing", 0).
		AssertJSONPath("data.packages.0.rust.recommended.name", direct.RepoName).
		AssertJSONPath("data.packages.0.rust.alternatives.0.name", "laravel-pdf").
		// Only a port that lists it after its main package: it's
		// recommended, and the plan names the main package.
		AssertJSONPath("data.packages.1.rust.recommended.name", "laravel-pdf").
		AssertJSONPath("data.packages.1.rust.recommended.ported_from", "spatie/laravel-pdf")

	client.Post("/plan", url.Values{"composer": {composer}}).AssertOK().
		AssertSee("Main package: spatie/laravel-pdf")

	text, _ := toolText(t, mcpCall(t, client, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"plan_migration","arguments":{"packages":["dompdf/dompdf"],"target":"rust"}}}`))
	if !strings.Contains(text, "main package spatie/laravel-pdf") {
		t.Fatalf("plan text:\n%s", text)
	}
}

func TestAHiddenPortIsntListedForTheOtherPackagesItPorts(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))

	hidden := client.Create(factories.Package.State(factories.Rust, factories.HiddenPackage, factories.PortOf("spatie/laravel-pdf")))
	if err := model.Create(client.Context(), &models.AlsoPort{PackageID: hidden.ID, PhpPackage: "barryvdh/laravel-dompdf"}); err != nil {
		t.Fatal(err)
	}

	client.GetJSON("/api/php/barryvdh/laravel-dompdf").AssertNotFound()
	client.Get("/php").AssertOK().AssertDontSee(hidden.RepoName)
}
