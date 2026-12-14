package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/factory"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// listSpatiePDF lists Spatie's laravel-pdf ports, which Ferry recommends
// instead of porting dompdf.
func listSpatiePDF(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	client.Create(factories.Package.State(factories.PortOf("spatie/laravel-pdf"), func(_ *factory.Faker, p *models.Package) {
		p.RepoOwner, p.RepoName, p.Module, p.Official = "spatie", "laravel-pdf-go", "github.com/spatie/laravel-pdf-go", true
	}))
	client.Create(factories.Package.State(factories.Rust, factories.PortOf("spatie/laravel-pdf"), func(_ *factory.Faker, p *models.Package) {
		p.RepoOwner, p.RepoName, p.Module, p.Official = "spatie", "laravel-pdf-rust", "spatie-laravel-pdf", true
	}))
}

func TestDompdfPointsToSpatiesLaravelPdf(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))
	listSpatiePDF(t, client)
	direct := client.Create(factories.Package.State(factories.Rust, factories.PortOf("barryvdh/laravel-dompdf")))

	// Go has no port: use Spatie's instead, with no request button. Rust has
	// a port: it stays, with Spatie's beside it.
	client.Get("/php/barryvdh/laravel-dompdf").AssertOK().
		AssertSeeInOrder("Use instead", "spatie/laravel-pdf-go", "go get github.com/spatie/laravel-pdf-go").
		AssertSeeInOrder(direct.RepoName, "Also consider", "spatie/laravel-pdf-rust", "cargo add spatie-laravel-pdf").
		AssertDontSee("I need this in Laravel Go").
		AssertSee("You don't need a port. Use spatie/laravel-pdf-go instead.")

	client.GetJSON("/api/php/barryvdh/laravel-dompdf").AssertOK().
		AssertJSONPath("data.instead.go.advice", "use_instead").
		AssertJSONPath("data.instead.go.package.name", "laravel-pdf-go").
		AssertJSONPath("data.instead.go.package.install", "go get github.com/spatie/laravel-pdf-go").
		AssertJSONPathWhere("data.instead.go.reason", func(r string) bool { return strings.Contains(r, "Spatie's laravel-pdf") }).
		AssertJSONPath("data.instead.rust.advice", "also_consider").
		AssertJSONPath("data.rust.0.name", direct.RepoName)

	client.Get("/php/barryvdh/laravel-dompdf?format=md").AssertOK().
		AssertSee("Use [spatie/laravel-pdf-go]").
		AssertSee("Also consider [spatie/laravel-pdf-rust]")

	// A package Ferry has no recommendation for is unchanged.
	client.GetJSON("/api/php/spatie/laravel-permission").AssertOK().
		AssertJSONPathWhere("data.instead.go", func(v any) bool { return v == nil })
}

func TestAPlanCountsAPackageToUseInsteadAsCovered(t *testing.T) {
	client := tests.New(t)
	listSpatiePDF(t, client)

	composer := `{"require":{"barryvdh/laravel-dompdf":"^3.0","dompdf/dompdf":"^3.0"}}`
	client.PostJSON("/api/migration-plan", map[string]any{"target": "go", "composer": composer}).AssertOK().
		AssertJSONPath("data.summary.go.instead", float64(2)).
		AssertJSONPath("data.summary.go.ported", float64(0)).
		AssertJSONCount("data.summary.go.missing", 0).
		AssertJSONPathWhere("data.packages.0.go.recommended", func(v any) bool { return v == nil }).
		AssertJSONPath("data.packages.0.go.instead.advice", "use_instead").
		AssertJSONPath("data.packages.1.go.instead.package.name", "laravel-pdf-go")

	client.Post("/plan", url.Values{"composer": {composer}}).AssertOK().
		AssertSee("2 of 2").
		AssertSee("2 use instead").
		AssertSee("Use instead")

	text, _ := toolText(t, mcpCall(t, client, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"plan_migration","arguments":{"packages":["barryvdh/laravel-dompdf"],"target":"go"}}}`))
	if !strings.Contains(text, "Laravel Go: use spatie/laravel-pdf-go instead.") {
		t.Fatalf("plan text:\n%s", text)
	}
}

func TestNothingIsRecommendedInsteadUntilItsListed(t *testing.T) {
	client := tests.New(t)
	fakePackagist(httpclienttest.New(client))

	client.GetJSON("/api/php/dompdf/dompdf").AssertNotFound()

	client.PostJSON("/api/migration-plan", map[string]any{"target": "go", "packages": []string{"barryvdh/laravel-dompdf"}}).AssertOK().
		AssertJSONPath("data.summary.go.missing.0", "barryvdh/laravel-dompdf").
		AssertJSONPathWhere("data.packages.0.go.instead", func(v any) bool { return v == nil })
}
