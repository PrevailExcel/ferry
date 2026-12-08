package commands

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/db"

	"app/actions"
	"app/models"
	"app/services"
	"app/support/catalog"
)

type rateLimits struct {
	Resources map[string]struct {
		Limit     int `json:"limit"`
		Remaining int `json:"remaining"`
	} `json:"resources"`
}

// Check shows whether discovery can work on this server: the GitHub token
// and rate limits, what each source finds, the queue, and a trial import.
type Check struct{}

func (*Check) Name() string { return "ferry:check" }
func (*Check) Description() string {
	return "Check discovery end to end: GitHub, crates.io, the queue, and a trial import"
}

func (*Check) Run(ctx context.Context, c *console.Console) error {
	svc := services.From(ctx)

	c.Line("GitHub")
	if svc.CanSearchGitHub {
		c.Success("GITHUB_TOKEN is set, so code search runs.")
	} else {
		c.Warn("GITHUB_TOKEN is empty: GitHub allows 60 requests an hour and no code search. Set it in .env and restart.")
	}
	if res, err := svc.GitHub.AcceptJSON().Get(ctx, "/rate_limit"); err != nil {
		c.Errorf("Can't reach GitHub: %v", err)
	} else if limits, err := res.JSON[rateLimits](); err != nil || res.Status != 200 {
		c.Errorf("GitHub answered %d to the rate limit check: %s", res.Status, oneLine(res.Text()))
	} else {
		for _, name := range []string{"core", "search", "code_search"} {
			if l, ok := limits.Resources[name]; ok {
				c.Linef("  %s: %d of %d requests left", name, l.Remaining, l.Limit)
			}
		}
	}

	c.NewLine()
	c.Line("Sources")
	crates, err := actions.ListRustCrates(ctx)
	if err != nil {
		c.Errorf("crates.io: %v", err)
	} else {
		c.Successf("crates.io: %d crates depend on Laravel Rust", len(crates))
	}
	var trial []string
	for _, search := range actions.GitHubSearches(ctx) {
		repos, err := actions.SearchGitHub(ctx, search)
		if err != nil {
			c.Errorf("GitHub %q: %v", search.Query, err)
			continue
		}
		c.Successf("GitHub %q: %d repositories", search.Query, len(repos))
		for _, r := range repos {
			if len(trial) < 3 {
				trial = append(trial, r.FullName())
			}
		}
	}
	for _, name := range crates {
		if len(trial) >= 6 {
			break
		}
		repo, ok, err := actions.CrateRepository(ctx, name)
		if err == nil && ok {
			trial = append(trial, repo.FullName())
		}
	}

	c.NewLine()
	c.Line("Queue")
	waiting, err := db.Table("jobs").Count(ctx)
	if err != nil {
		c.Errorf("Can't read the jobs table: %v", err)
	} else {
		c.Linef("  %d jobs waiting", waiting)
	}
	failed, err := db.Table("failed_jobs").Count(ctx)
	if err == nil {
		c.Linef("  %d jobs failed", failed)
	}
	if failed > 0 {
		errs, err := db.Table("failed_jobs").OrderByDesc("id").Limit(3).Pluck[string](ctx, "error")
		if err == nil {
			for _, e := range errs {
				c.Linef("  - %s", oneLine(e))
			}
		}
	}

	c.NewLine()
	c.Line("Trial import")
	if len(trial) == 0 {
		c.Warn("No repositories found to try.")
	}
	for _, full := range trial {
		owner, name, _ := strings.Cut(full, "/")
		pkg, err := actions.ImportRepository(ctx, catalog.Repository{Owner: owner, Name: name}, models.FoundOnGitHub)
		switch {
		case err == nil:
			c.Successf("%s: listed as %s", full, pkg.Module)
		case errors.Is(err, actions.ErrNotLaravelPackage), errors.Is(err, actions.ErrCrateNotPublished), errors.Is(err, actions.ErrRepositoryNotFound):
			c.Warnf("%s: skipped, %v", full, err)
		default:
			c.Errorf("%s: %v", full, err)
		}
	}

	return nil
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 300 {
		s = s[:300] + "..."
	}

	return s
}
