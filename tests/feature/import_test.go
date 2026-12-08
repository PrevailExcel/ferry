package feature_test

import (
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/support/catalog"
	"app/tests"
)

var paystack = catalog.Repository{Owner: "prevailexcel", Name: "laravel-go-paystack"}

func fakeGitHubRepository(fake *httpclienttest.Fake, gomod string) *httpclienttest.Fake {
	return fake.
		Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/go.mod", httpclienttest.Text(gomod)).
		Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/Cargo.toml", httpclienttest.Status(404)).
		Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/ferry.json", httpclienttest.Status(404)).
		Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/README.md", httpclienttest.Text("A port of unicodeveloper/laravel-paystack to Laravel Go.")).
		Respond("api.github.com/repos/prevailexcel/laravel-go-paystack", httpclienttest.JSON(map[string]any{
			"full_name":        "PrevailExcel/laravel-go-paystack",
			"description":      "Paystack payments for Laravel Go",
			"stargazers_count": 12,
			"topics":           []string{"paystack", "laravel-go"},
			"license":          map[string]string{"spdx_id": "MIT"},
		})).
		Respond("proxy.golang.org/*", httpclienttest.JSON(map[string]string{"Version": "v0.1.0", "Time": "2026-12-07T09:00:00Z"}))
}

func TestImportingAGoRepositoryListsIt(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	fakeGitHubRepository(httpclienttest.New(client), "module github.com/PrevailExcel/laravel-go-paystack\n\nrequire go.laravel.com v0.2.0\n")

	pkg, err := actions.ImportRepository(client.Context(), paystack, models.Submitted)
	if err != nil {
		t.Fatal(err)
	}

	if pkg.Module != "github.com/PrevailExcel/laravel-go-paystack" || pkg.Stars != 12 {
		t.Fatalf("listed %+v", pkg)
	}
	if pkg.PortedFrom == nil || *pkg.PortedFrom != "unicodeveloper/laravel-paystack" {
		t.Fatalf("ported_from = %v", pkg.PortedFrom)
	}
	if pkg.LatestVersion == nil || *pkg.LatestVersion != "v0.1.0" {
		t.Fatalf("latest_version = %v", pkg.LatestVersion)
	}

	category, err := model.Find[models.Category](client.Context(), *pkg.CategoryID)
	if err != nil || category.Slug != "payments" {
		t.Fatalf("category = %+v, err = %v", category, err)
	}
}

func TestImportingAgainRefreshesWithoutChangingStatus(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	fakeGitHubRepository(httpclienttest.New(client), "module github.com/PrevailExcel/laravel-go-paystack\n\nrequire go.laravel.com v0.2.0\n")

	first, err := actions.ImportRepository(client.Context(), paystack, models.Submitted)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Update(client.Context(), &first, db.Values{"status": models.Hidden, "stars": 0}); err != nil {
		t.Fatal(err)
	}

	again, err := actions.ImportRepository(client.Context(), paystack, models.FoundOnGitHub)
	if err != nil {
		t.Fatal(err)
	}

	if again.ID != first.ID || again.Status != models.Hidden || again.Stars != 12 || again.Source != models.Submitted {
		t.Fatalf("refreshed %+v", again)
	}
}

func TestARepositoryWithoutLaravelIsRejected(t *testing.T) {
	client := tests.New(t)
	fakeGitHubRepository(httpclienttest.New(client), "module github.com/PrevailExcel/laravel-go-paystack\n\nrequire github.com/gin-gonic/gin v1.9.0\n")

	_, err := actions.ImportRepository(client.Context(), paystack, models.Submitted)
	if !errors.Is(err, actions.ErrNotLaravelPackage) {
		t.Fatalf("err = %v", err)
	}

	client.AssertDatabaseCount("packages", 0)
}

func TestTheImportJobSkipsRejectedRepositoriesQuietly(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("api.github.com/*", httpclienttest.Status(404))

	client.Attempt(jobs.ImportRepository{Owner: "nobody", Name: "nothing", Source: models.Submitted}).AssertSucceeded()
	client.AssertDatabaseCount("packages", 0)
}

func TestTheImportJobKeepsTheSubmittersOriginWhenTheReadmeHasNone(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	fake := httpclienttest.New(client).
		Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/README.md", httpclienttest.Text("Paystack for Laravel Go."))
	fakeGitHubRepository(fake, "module github.com/PrevailExcel/laravel-go-paystack\n\nrequire go.laravel.com v0.2.0\n")

	client.Attempt(jobs.ImportRepository{
		Owner:      paystack.Owner,
		Name:       paystack.Name,
		Source:     models.Submitted,
		PortedFrom: "unicodeveloper/laravel-paystack",
	}).AssertSucceeded()

	client.AssertDatabaseHas("packages", db.Values{"repo_name": paystack.Name, "ported_from": "unicodeveloper/laravel-paystack"})
}

func TestImportingAPackageReadsItsSkills(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	fake := httpclienttest.New(client).
		Respond("api.github.com/repos/prevailexcel/laravel-go-paystack/git/trees/*", httpclienttest.JSON(map[string]any{
			"tree": []map[string]string{
				{"path": "skills/paystack-checkout/SKILL.md", "type": "blob"},
				{"path": "node_modules/x/SKILL.md", "type": "blob"},
				{"path": "go.mod", "type": "blob"},
			},
		})).
		Respond("raw.githubusercontent.com/prevailexcel/laravel-go-paystack/*/skills/paystack-checkout/SKILL.md",
			httpclienttest.Text("---\nname: paystack-checkout\ndescription: Take Paystack payments in a Laravel Go app.\n---\n\nUse paystack.From(r).RedirectNow(r).\n"))
	fakeGitHubRepository(fake, "module github.com/PrevailExcel/laravel-go-paystack\n\nrequire go.laravel.com v0.2.0\n")

	pkg, err := actions.ImportRepository(client.Context(), paystack, models.Submitted)
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Kind != models.PackageKind {
		t.Fatalf("kind = %q", pkg.Kind)
	}

	client.AssertDatabaseHas("skills", db.Values{"package_id": pkg.ID, "name": "paystack-checkout", "path": "skills/paystack-checkout/SKILL.md"})
	client.AssertDatabaseCount("skills", 1)
}

func TestARepositoryOfSkillsIsListedAsAnAgentSkill(t *testing.T) {
	client := tests.New(t)
	client.Seed("categories")
	httpclienttest.New(client).
		Respond("api.github.com/repos/someone/laravel-rust-skills/git/trees/*", httpclienttest.JSON(map[string]any{
			"tree": []map[string]string{{"path": "queues/SKILL.md", "type": "blob"}},
		})).
		Respond("raw.githubusercontent.com/someone/laravel-rust-skills/*/queues/SKILL.md",
			httpclienttest.Text("---\nname: queues\ndescription: Write queued jobs in Laravel Rust.\n---\n\nAdd laravel-rust to Cargo.toml.\n")).
		Respond("raw.githubusercontent.com/someone/laravel-rust-skills/*", httpclienttest.Status(404)).
		Respond("raw.githubusercontent.com/someone/laravel-rust-skills/*/README.md", httpclienttest.Status(404)).
		Respond("api.github.com/repos/someone/laravel-rust-skills/releases/latest", httpclienttest.JSON(map[string]any{"tag_name": "v1.0.0", "published_at": "2026-12-07T10:00:00Z"})).
		Respond("api.github.com/repos/someone/laravel-rust-skills", httpclienttest.JSON(map[string]any{
			"full_name": "someone/laravel-rust-skills", "default_branch": "main", "description": "Agent skills for Laravel Rust", "stargazers_count": 3,
		}))

	pkg, err := actions.ImportRepository(client.Context(), catalog.Repository{Owner: "someone", Name: "laravel-rust-skills"}, models.Submitted)
	if err != nil {
		t.Fatal(err)
	}

	if pkg.Kind != models.SkillKind || pkg.Language != catalog.Rust || pkg.Module != "github.com/someone/laravel-rust-skills" {
		t.Fatalf("listed %+v", pkg)
	}
	if pkg.LatestVersion == nil || *pkg.LatestVersion != "v1.0.0" {
		t.Fatalf("latest = %v", pkg.LatestVersion)
	}
	client.AssertDatabaseHas("skills", db.Values{"package_id": pkg.ID, "name": "queues"})
}

func TestARepositoryWithUnrelatedSkillsIsRejected(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).
		Respond("api.github.com/repos/someone/react-skills/git/trees/*", httpclienttest.JSON(map[string]any{
			"tree": []map[string]string{{"path": "SKILL.md", "type": "blob"}},
		})).
		Respond("raw.githubusercontent.com/someone/react-skills/*/SKILL.md", httpclienttest.Text("---\nname: react\ndescription: Write React components.\n---\n")).
		Respond("raw.githubusercontent.com/someone/react-skills/*", httpclienttest.Status(404)).
		Respond("api.github.com/repos/someone/react-skills", httpclienttest.JSON(map[string]any{"full_name": "someone/react-skills"}))

	_, err := actions.ImportRepository(client.Context(), catalog.Repository{Owner: "someone", Name: "react-skills"}, models.Submitted)
	if !errors.Is(err, actions.ErrNotLaravelPackage) {
		t.Fatalf("err = %v", err)
	}
}
