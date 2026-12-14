package commands

import (
	"context"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/services"
	"app/support/catalog"
)

var All = []laravel.Command{
	&Import{},
	&Discover{},
	&Check{},
	&Recategorize{},
	&LinkPorts{},
	&Hide{},
	&Show{},
	&PortedFrom{},
	&IndexNow{},
}

// Import lists repositories right away, for seeding the directory by hand.
type Import struct{}

func (*Import) Name() string        { return "ferry:import" }
func (*Import) Description() string { return "List GitHub repositories now" }

func (*Import) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "REPOSITORY", Description: "GitHub URLs or owner/name", Required: true, Many: true}}
}

func (*Import) Run(ctx context.Context, c *console.Console) error {
	for _, arg := range c.Args {
		repo, ok := catalog.ParseGitHubURL(arg)
		if !ok {
			c.Errorf("%s isn't a GitHub repository.", arg)
			continue
		}

		pkg, err := actions.ImportRepository(ctx, repo, models.Submitted)
		if err != nil {
			c.Errorf("%s: %v", repo.FullName(), err)
			continue
		}

		c.Successf("Listed %s (%s).", pkg.Module, pkg.LanguageName())
	}

	return nil
}

// Discover runs the hourly discovery now.
type Discover struct{}

func (*Discover) Name() string { return "ferry:discover" }
func (*Discover) Description() string {
	return "Queue imports for new packages on crates.io and GitHub"
}

func (*Discover) Run(ctx context.Context, c *console.Console) error {
	if err := queue.DispatchSync(ctx, jobs.DiscoverPackages{}); err != nil {
		return err
	}

	c.Success("Discovery queued: one job for crates.io and one per GitHub search. The queue worker imports what they find over the next few minutes.")

	return nil
}

// Recategorize sorts every listed package again with the current rules.
type Recategorize struct{}

func (*Recategorize) Name() string { return "ferry:recategorize" }
func (*Recategorize) Description() string {
	return "Sort every package into categories again with the current rules"
}

func (*Recategorize) Run(ctx context.Context, c *console.Console) error {
	moved, err := actions.Recategorize(ctx)
	if err != nil {
		return err
	}

	c.Successf("Moved %d packages to a new category.", moved)

	return nil
}

// LinkPorts links listed packages to the PHP packages their names point to.
type LinkPorts struct{}

func (*LinkPorts) Name() string { return "ferry:link-ports" }
func (*LinkPorts) Description() string {
	return "Link packages to the PHP package their name says they port, such as laravel-permission-go"
}

func (*LinkPorts) Run(ctx context.Context, c *console.Console) error {
	linked, err := actions.LinkPorts(ctx)
	if err != nil {
		return err
	}

	c.Successf("Linked %d packages to their PHP originals.", linked)

	return nil
}

// Hide takes a package off the site without deleting it, so discovery
// doesn't list it again.
type Hide struct{}

func (*Hide) Name() string        { return "ferry:hide" }
func (*Hide) Description() string { return "Hide a package from the directory" }

func (*Hide) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "REPOSITORY", Description: "GitHub URL or owner/name", Required: true}}
}

func (*Hide) Run(ctx context.Context, c *console.Console) error {
	return setStatus(ctx, c, models.Hidden)
}

// Show lists a hidden package again.
type Show struct{}

func (*Show) Name() string        { return "ferry:show" }
func (*Show) Description() string { return "List a hidden package again" }

func (*Show) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "REPOSITORY", Description: "GitHub URL or owner/name", Required: true}}
}

func (*Show) Run(ctx context.Context, c *console.Console) error {
	return setStatus(ctx, c, models.Listed)
}

func setStatus(ctx context.Context, c *console.Console, status models.Status) error {
	repo, ok := catalog.ParseGitHubURL(c.Args[0])
	if !ok {
		return fmt.Errorf("%s isn't a GitHub repository", c.Args[0])
	}

	updated, err := model.Query[models.Package]().
		WhereEq("repo_owner", repo.Owner).
		WhereEq("repo_name", repo.Name).
		Update(ctx, db.Values{"status": status})
	if err != nil {
		return err
	}
	if updated == 0 {
		return fmt.Errorf("Ferry doesn't list %s", repo.FullName())
	}

	c.Successf("%s is now %s.", repo.FullName(), status)

	return nil
}

// PortedFrom records the PHP package a repository ports, for packages whose
// README doesn't say.
type PortedFrom struct{}

func (*PortedFrom) Name() string        { return "ferry:ported-from" }
func (*PortedFrom) Description() string { return "Set the PHP package a listed package ports" }

func (*PortedFrom) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "REPOSITORY", Description: "GitHub URL or owner/name", Required: true},
		{Name: "PHP_PACKAGE", Description: "The Composer name, such as spatie/laravel-permission", Required: true},
	}
}

func (*PortedFrom) Run(ctx context.Context, c *console.Console) error {
	repo, ok := catalog.ParseGitHubURL(c.Args[0])
	if !ok {
		return fmt.Errorf("%s isn't a GitHub repository", c.Args[0])
	}
	php, ok := catalog.NormalizeComposerName(c.Args[1])
	if !ok {
		return fmt.Errorf("%s isn't a Composer package name", c.Args[1])
	}

	packages, err := model.Query[models.Package]().
		WhereEq("repo_owner", repo.Owner).
		WhereEq("repo_name", repo.Name).
		Get(ctx)
	if err != nil {
		return err
	}
	if len(packages) == 0 {
		return fmt.Errorf("Ferry doesn't list %s", repo.FullName())
	}

	for i := range packages {
		if err := model.Update(ctx, &packages[i], db.Values{"ported_from": php}); err != nil {
			return err
		}
		if err := actions.RefreshLineage(ctx, &packages[i]); err != nil {
			return err
		}
		kind := "a community port"
		if packages[i].Official {
			kind = "an official port"
		}
		c.Successf("%s is now shown as %s of %s.", repo.FullName(), kind, php)
	}

	return nil
}

// IndexNow pings IndexNow engines (Bing, Yandex, Naver, Seznam, Yep, and the
// AI answers built on Bing's index) with pages that changed. New packages
// are pinged as they're listed; run this after a deploy that adds or
// changes pages, such as new landing pages.
type IndexNow struct{}

func (*IndexNow) Name() string { return "ferry:indexnow" }
func (*IndexNow) Description() string {
	return "Ping IndexNow engines with every page in the sitemap, or with the paths given"
}

func (*IndexNow) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "PATH", Description: "Paths such as /go or /php/spatie (default: the whole sitemap)", Many: true}}
}

// indexNowBatch is the most URLs IndexNow accepts in one request.
const indexNowBatch = 10000

func (*IndexNow) Run(ctx context.Context, c *console.Console) error {
	svc := services.From(ctx)
	if svc.IndexNowKey == "" {
		return fmt.Errorf("set INDEXNOW_KEY first, and check that /indexnow.txt answers with it")
	}
	if !svc.Indexing {
		return fmt.Errorf("SEARCH_INDEXING is false here, so there's nothing to ping")
	}

	paths := c.Args
	if len(paths) == 0 {
		pages, err := actions.SitemapPages(ctx)
		if err != nil {
			return err
		}
		for _, p := range pages {
			paths = append(paths, p.Path)
		}
	}
	for _, p := range paths {
		if !strings.HasPrefix(p, "/") {
			return fmt.Errorf("%s isn't a path: start it with /, such as /go", p)
		}
	}

	for start := 0; start < len(paths); start += indexNowBatch {
		batch := paths[start:min(start+indexNowBatch, len(paths))]
		if err := actions.PingIndexNow(ctx, batch); err != nil {
			return err
		}
	}

	c.Successf("Pinged IndexNow with %d pages. Bing usually crawls them within a day; Google doesn't read IndexNow, so use Search Console for it.", len(paths))

	return nil
}
