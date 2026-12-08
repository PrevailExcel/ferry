package feature_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
)

func TestDiscoveryQueuesOneJobPerSource(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)

	if err := (jobs.DiscoverPackages{}).Handle(client.Context()); err != nil {
		t.Fatal(err)
	}

	queued.AssertPushedTimes[jobs.DiscoverCrates](1)
	if len(queued.Pushed[jobs.SearchGitHub]()) < 5 {
		t.Fatalf("searches = %d, want one per topic at least", len(queued.Pushed[jobs.SearchGitHub]()))
	}
	queued.AssertNotPushed[jobs.ImportRepository]()
}

func TestDiscoveringCratesQueuesALookupForEachNewCrate(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	known := client.Create(factories.Package.State(factories.Rust))
	httpclienttest.New(client).
		Respond("crates.io/api/v1/crates/laravel-rust/reverse_dependencies*", httpclienttest.JSON(map[string]any{
			"versions": []map[string]string{{"crate": "laravel-rust-stripe"}, {"crate": known.Module}, {"crate": "laravel-rust-stripe"}},
			"meta":     map[string]int{"total": 3},
		}))

	if err := (jobs.DiscoverCrates{}).Handle(client.Context()); err != nil {
		t.Fatal(err)
	}

	queued.AssertPushedTimes[jobs.ImportCrate](1)
	queued.AssertPushed(func(j queuetest.Job[jobs.ImportCrate]) bool { return j.Job.Name == "laravel-rust-stripe" })
}

func TestImportingACrateFromAWorkspaceListsItUnderTheCratesName(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	httpclienttest.New(client).
		Respond("crates.io/api/v1/crates/laravel-rust-stripe", httpclienttest.JSON(map[string]any{
			"crate": map[string]any{"repository": "https://github.com/someone/stripe-rs", "max_version": "0.3.0", "updated_at": "2026-12-01T10:00:00Z"},
		})).
		Respond("crates.io/api/v1/crates/no-repo", httpclienttest.JSON(map[string]any{"crate": map[string]any{}})).
		Respond("raw.githubusercontent.com/someone/stripe-rs/*/go.mod", httpclienttest.Status(404)).
		Respond("raw.githubusercontent.com/someone/stripe-rs/*/Cargo.toml", httpclienttest.Text("[workspace]\nmembers = [\"crates/*\"]\n")).
		Respond("raw.githubusercontent.com/someone/stripe-rs/*/ferry.json", httpclienttest.Status(404)).
		Respond("api.github.com/repos/someone/stripe-rs", httpclienttest.JSON(map[string]any{
			"full_name": "someone/stripe-rs", "description": "Stripe for Laravel Rust", "stargazers_count": 4,
		})).
		Respond("packagist.org/*", httpclienttest.Status(404))

	if err := (jobs.ImportCrate{Name: "laravel-rust-stripe"}).Handle(client.Context()); err != nil {
		t.Fatal(err)
	}
	if err := (jobs.ImportCrate{Name: "no-repo"}).Handle(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseHas("packages", db.Values{"language": "rust", "module": "laravel-rust-stripe", "repo_name": "stripe-rs"})
	client.AssertDatabaseCount("packages", 1)
}

func TestAGitHubSearchQueuesNewRepositories(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	known := client.Create(factories.Package)
	httpclienttest.New(client).
		Respond("api.github.com/search/repositories*", httpclienttest.JSON(map[string]any{
			"items": []map[string]string{{"full_name": "someone/laravel-go-thing"}, {"full_name": known.RepoOwner + "/" + known.RepoName}},
		}))

	if err := (jobs.SearchGitHub{Path: "/search/repositories", Query: "topic:laravel-go"}).Handle(client.Context()); err != nil {
		t.Fatal(err)
	}

	queued.AssertPushedTimes[jobs.ImportRepository](1)
}

func TestAnImportWaitsOutGitHubsRateLimit(t *testing.T) {
	client := tests.New(t)
	reset := strconv.FormatInt(time.Now().Add(20*time.Minute).Unix(), 10)
	httpclienttest.New(client).
		Respond("api.github.com/*", httpclienttest.JSON(map[string]string{"message": "API rate limit exceeded"}).
			WithStatus(http.StatusForbidden).
			WithHeader("X-RateLimit-Remaining", "0").
			WithHeader("X-RateLimit-Reset", reset))

	client.Attempt(jobs.ImportRepository{Owner: "someone", Name: "laravel-go-thing", Source: models.FoundOnGitHub}).
		AssertReleased()
}

func TestDiscoveryDoesNotQueueTheSameRepositoryTwice(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	httpclienttest.New(client).
		Respond("api.github.com/search/repositories*", httpclienttest.JSON(map[string]any{
			"items": []map[string]string{{"full_name": "someone/laravel-go-dedupe"}},
		}))

	search := jobs.SearchGitHub{Path: "/search/repositories", Query: "topic:laravel-go"}
	for range 2 {
		if err := search.Handle(client.Context()); err != nil {
			t.Fatal(err)
		}
	}

	queued.AssertPushedTimes[jobs.ImportRepository](1)
}

func TestImportsReadOnlyTheFilesTheRepositoryHas(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	fake := httpclienttest.New(client).
		Respond("api.github.com/repos/prevailexcel/laravel-go-paystack/git/trees/*", httpclienttest.JSON(map[string]any{
			"tree": []map[string]string{{"path": "go.mod", "type": "blob"}, {"path": "Readme.markdown", "type": "blob"}},
		})).
		Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/Readme.markdown", httpclienttest.Text("A port of unicodeveloper/laravel-paystack."))
	fakeGitHubRepository(fake, "module github.com/PrevailExcel/laravel-go-paystack\n\nrequire go.laravel.com v0.2.0\n")
	fakePackagist(fake)

	pkg, err := actions.ImportRepository(client.Context(), paystack, models.Submitted)
	if err != nil {
		t.Fatal(err)
	}
	if pkg.PortedFrom == nil || *pkg.PortedFrom != "unicodeveloper/laravel-paystack" {
		t.Fatalf("ported_from = %v", pkg.PortedFrom)
	}
	fake.AssertNotSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "Cargo.toml") || strings.Contains(req.URL, "ferry.json") || strings.Contains(req.URL, "/contents/")
	})
}
