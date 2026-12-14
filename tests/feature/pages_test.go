package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/queuetest"

	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
)

func TestTheHomePageShowsPortsAndRecentPackages(t *testing.T) {
	client := tests.New(t)
	goPort := client.Create(factories.Package.State(factories.PortOf("unicodeveloper/laravel-paystack")))
	client.Create(factories.Package.State(factories.HiddenPackage))

	client.Get("/").
		AssertOK().
		AssertSee("Your Laravel packages. Across languages.").
		AssertSee("unicodeveloper/laravel-paystack").
		AssertSee(goPort.RepoName).
		AssertSee("Not ported yet. Port it?")
}

func TestTheHomePageHidesHiddenPackages(t *testing.T) {
	client := tests.New(t)
	hidden := client.Create(factories.Package.State(factories.HiddenPackage))

	client.Get("/").AssertOK().AssertDontSee(hidden.RepoName)
}

func TestBrowsingFiltersByLanguageAndSearch(t *testing.T) {
	client := tests.New(t)
	goPkg := client.Create(factories.Package)
	rustPkg := client.Create(factories.Package.State(factories.Rust))

	client.Get("/packages?language=rust").AssertRedirect("/rust")
	client.Get("/rust").AssertOK().AssertSee(rustPkg.RepoName).AssertDontSee(goPkg.RepoName)
	client.Get("/packages?q=" + url.QueryEscape(goPkg.RepoName)).AssertOK().AssertSee(goPkg.RepoName).AssertDontSee(rustPkg.RepoName)
	client.Get("/packages?language=perl").AssertOK()
}

func TestThePackagePageShowsInstallAndOtherLanguages(t *testing.T) {
	client := tests.New(t)
	goPkg := client.Create(factories.Package.State(factories.PortOf("spatie/laravel-permission")))
	rustPkg := client.Create(factories.Package.State(factories.Rust, factories.PortOf("spatie/laravel-permission")))

	client.Get("/packages/go/" + goPkg.RepoOwner + "/" + goPkg.RepoName).
		AssertOK().
		AssertSee("go get " + goPkg.Module).
		AssertSee("spatie/laravel-permission").
		AssertSee(rustPkg.RepoOwner + "/" + rustPkg.RepoName)

	client.Get("/packages/rust/" + rustPkg.RepoOwner + "/" + rustPkg.RepoName).AssertOK().AssertSee("cargo add " + rustPkg.Module)
}

func TestHiddenAndUnknownPackagesAreNotFound(t *testing.T) {
	client := tests.New(t)
	hidden := client.Create(factories.Package.State(factories.HiddenPackage))

	client.Get("/packages/go/" + hidden.RepoOwner + "/" + hidden.RepoName).AssertStatus(http.StatusNotFound)
	client.Get("/packages/perl/a/b").AssertStatus(http.StatusNotFound)
}

func TestSubmittingARepositoryQueuesAnImport(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)

	client.WithoutRedirects().Post("/packages", url.Values{
		"repository":  {"https://github.com/PrevailExcel/laravel-go-paystack"},
		"ported_from": {"Unicodeveloper/Laravel-Paystack"},
	}).AssertRedirectContains("#submit")

	queued.AssertPushed(func(job queuetest.Job[jobs.ImportRepository]) bool {
		return job.Job.Owner == "prevailexcel" &&
			job.Job.Name == "laravel-go-paystack" &&
			job.Job.Source == models.Submitted &&
			job.Job.PortedFrom == "unicodeveloper/laravel-paystack"
	})
}

func TestSubmittingSomethingThatIsntAGitHubRepositoryFails(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)

	client.From("/").WithoutRedirects().Post("/packages", url.Values{"repository": {"https://gitlab.com/a/b"}}).
		AssertRedirectBackWithErrors("repository")

	queued.AssertNothingPushed()
}

func TestRequestingAPortCountsVotes(t *testing.T) {
	client := tests.New(t)

	client.WithoutRedirects().Post("/port-requests", url.Values{"php_package": {"spatie/laravel-backup"}})
	client.WithoutRedirects().Post("/port-requests", url.Values{"php_package": {"Spatie/Laravel-Backup"}})

	client.AssertDatabaseHas("port_requests", db.Values{"php_package": "spatie/laravel-backup", "votes": 2})
}

func TestTheSitemapListsPackages(t *testing.T) {
	client := tests.New(t)
	pkg := client.Create(factories.Package)

	client.Get("/sitemap.xml").AssertOK().AssertSee("/packages/go/" + pkg.RepoOwner + "/" + pkg.RepoName)
}
