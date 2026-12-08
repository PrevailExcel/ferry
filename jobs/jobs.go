package jobs

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/models"
	"app/support/catalog"
)

var All = []any{
	ImportRepository{},
	DiscoverPackages{},
	DiscoverCrates{},
	ImportCrate{},
	SearchGitHub{},
	PingIndexNow{},
	SyncPackages{},
}

// ImportRepository lists a repository, or refreshes its listing.
// PortedFrom is the PHP package a submitter named, used only when the
// repository doesn't name one itself.
type ImportRepository struct {
	Owner      string
	Name       string
	Source     models.Source
	PortedFrom string
}

func (ImportRepository) JobOptions() queue.Options {
	return importOptions
}

func (j ImportRepository) Handle(ctx context.Context) error {
	repo := catalog.Repository{Owner: j.Owner, Name: j.Name}

	existed, err := model.Query[models.Package]().
		WhereEq("repo_owner", repo.Owner).
		WhereEq("repo_name", repo.Name).
		Exists(ctx)
	if err != nil {
		return err
	}

	pkg, err := actions.ImportRepository(ctx, repo, j.Source)
	if isRejection(err) {
		slog.InfoContext(ctx, "ferry: skipped repository", "repository", repo.FullName(), "reason", err.Error())
		return nil
	}
	if err != nil {
		return waitForGitHub(err)
	}
	if !existed {
		defer announce(ctx, &pkg)
	}

	if j.PortedFrom != "" && pkg.PortedFrom == nil {
		if err := model.Update(ctx, &pkg, db.Values{"ported_from": j.PortedFrom}); err != nil {
			return err
		}

		return actions.RefreshLineage(ctx, &pkg)
	}

	return nil
}

func isRejection(err error) bool {
	return errors.Is(err, actions.ErrRepositoryNotFound) ||
		errors.Is(err, actions.ErrNotLaravelPackage) ||
		errors.Is(err, actions.ErrCrateNotPublished)
}

// DiscoverPackages starts discovery: it queues one job for crates.io and
// one per GitHub search, so no single job runs long and one source failing
// doesn't stop the others.
type DiscoverPackages struct{}

func (DiscoverPackages) Handle(ctx context.Context) error {
	if _, err := queue.Dispatch(ctx, DiscoverCrates{}); err != nil {
		return err
	}
	for _, search := range actions.GitHubSearches(ctx) {
		if _, err := queue.Dispatch(ctx, SearchGitHub{Path: search.Path, Query: search.Query}); err != nil {
			return err
		}
	}

	return nil
}

// DiscoverCrates lists the crates that depend on Laravel Rust and queues a
// lookup for each one Ferry doesn't list yet.
type DiscoverCrates struct{}

func (DiscoverCrates) JobOptions() queue.Options {
	return queue.Options{Timeout: 5 * time.Minute, Tries: 3, Backoff: []time.Duration{time.Minute, 5 * time.Minute}}
}

func (DiscoverCrates) Handle(ctx context.Context) error {
	names, err := actions.ListRustCrates(ctx)
	if err != nil {
		return err
	}

	for _, name := range names {
		known, err := model.Query[models.Package]().
			WhereEq("language", catalog.Rust).
			WhereEq("module", name).
			Exists(ctx)
		if err != nil {
			return err
		}
		if known {
			continue
		}
		if fresh, err := claim(ctx, "crate:"+name); err != nil || !fresh {
			if err != nil {
				return err
			}
			continue
		}
		if _, err := queue.Dispatch(ctx, ImportCrate{Name: name}); err != nil {
			return err
		}
	}

	return nil
}

// ImportCrate finds a crate's GitHub repository and lists it.
type ImportCrate struct {
	Name string
}

func (ImportCrate) JobOptions() queue.Options {
	return importOptions
}

func (j ImportCrate) Handle(ctx context.Context) error {
	repo, ok, err := actions.CrateRepository(ctx, j.Name)
	if err != nil {
		return err
	}
	if !ok {
		slog.InfoContext(ctx, "ferry: skipped crate without a GitHub repository", "crate", j.Name)
		return nil
	}

	known, err := model.Query[models.Package]().
		WhereEq("repo_owner", repo.Owner).
		WhereEq("repo_name", repo.Name).
		Exists(ctx)
	if err != nil || known {
		return err
	}

	pkg, err := actions.ImportCrateRepository(ctx, repo, j.Name)
	if isRejection(err) {
		slog.InfoContext(ctx, "ferry: skipped crate", "crate", j.Name, "repository", repo.FullName(), "reason", err.Error())
		return nil
	}
	if err != nil {
		return waitForGitHub(err)
	}
	announce(ctx, &pkg)

	return nil
}

// announce queues an IndexNow ping for a newly listed package and its PHP
// original's page. A failed ping never fails the import.
func announce(ctx context.Context, pkg *models.Package) {
	if pkg.Status != models.Listed {
		return
	}
	paths := []string{pkg.Path()}
	if pkg.PortedFrom != nil {
		paths = append(paths, pkg.PhpPath())
	}
	if _, err := queue.Dispatch(ctx, PingIndexNow{Paths: paths}); err != nil {
		slog.WarnContext(ctx, "ferry: couldn't queue an IndexNow ping", "error", err.Error())
	}
}

// PingIndexNow tells IndexNow engines about new pages.
type PingIndexNow struct {
	Paths []string
}

func (PingIndexNow) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{time.Minute, 10 * time.Minute}}
}

func (j PingIndexNow) Handle(ctx context.Context) error {
	return actions.PingIndexNow(ctx, j.Paths)
}

// SearchGitHub runs one GitHub search and queues an import for each new
// repository it finds. Code search allows 10 requests a minute, so a rate
// limited search waits and tries again.
type SearchGitHub struct {
	Path  string
	Query string
}

func (SearchGitHub) JobOptions() queue.Options {
	return queue.Options{Timeout: 5 * time.Minute, RetryFor: 24 * time.Hour, Backoff: []time.Duration{2 * time.Minute, 5 * time.Minute, 15 * time.Minute}}
}

func (j SearchGitHub) Handle(ctx context.Context) error {
	repos, err := actions.SearchGitHub(ctx, actions.GitHubSearch{Path: j.Path, Query: j.Query})
	if err != nil {
		return waitForGitHub(err)
	}

	return queueImports(ctx, repos, models.FoundOnGitHub)
}

// claim reports whether discovery should queue an import, false when one
// was queued in the last twelve hours and may still be waiting. Without it,
// each hourly discovery queued every unlisted repository again.
func claim(ctx context.Context, key string) (bool, error) {
	return cache.Add(ctx, "ferry:queued:"+key, true, 12*time.Hour)
}

// importOptions retries imports that hit GitHub's rate limit or a network
// error, and allows time to read a repository's skills.
var importOptions = queue.Options{Timeout: 3 * time.Minute, RetryFor: 24 * time.Hour, Backoff: []time.Duration{2 * time.Minute, 10 * time.Minute, 30 * time.Minute}}

// waitForGitHub turns GitHub's rate limit refusal into a release until the
// limit resets, so jobs wait out the hour instead of using up their retries.
func waitForGitHub(err error) error {
	statusErr, ok := errors.AsType[*httpclient.StatusError](err)
	if !ok || statusErr.Response == nil {
		return err
	}
	res := statusErr.Response
	if res.Status != http.StatusForbidden && res.Status != http.StatusTooManyRequests {
		return err
	}

	if seconds, convErr := strconv.Atoi(res.Header.Get("Retry-After")); convErr == nil && seconds >= 0 {
		return queue.Release(time.Duration(seconds)*time.Second + 5*time.Second)
	}
	if res.Header.Get("X-RateLimit-Remaining") == "0" {
		if reset, convErr := strconv.ParseInt(res.Header.Get("X-RateLimit-Reset"), 10, 64); convErr == nil {
			return queue.Release(max(time.Until(time.Unix(reset, 0)), 0) + 30*time.Second)
		}
		return queue.Release(15 * time.Minute)
	}

	return err
}

func queueImports(ctx context.Context, repos []catalog.Repository, source models.Source) error {
	for _, repo := range repos {
		known, err := model.Query[models.Package]().
			WhereEq("repo_owner", repo.Owner).
			WhereEq("repo_name", repo.Name).
			Exists(ctx)
		if err != nil {
			return err
		}
		if known {
			continue
		}
		if fresh, err := claim(ctx, "repo:"+strings.ToLower(repo.FullName())); err != nil || !fresh {
			if err != nil {
				return err
			}
			continue
		}

		if _, err := queue.Dispatch(ctx, ImportRepository{Owner: repo.Owner, Name: repo.Name, Source: source}); err != nil {
			return err
		}
	}

	return nil
}

// SyncPackages queues a refresh of every package, so stars, versions, and
// descriptions stay current.
type SyncPackages struct{}

func (SyncPackages) Handle(ctx context.Context) error {
	packages, err := model.Query[models.Package]().OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	for _, pkg := range packages {
		if _, err := queue.Dispatch(ctx, ImportRepository{Owner: pkg.RepoOwner, Name: pkg.RepoName, Source: pkg.Source}); err != nil {
			return err
		}
	}

	return nil
}
