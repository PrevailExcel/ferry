package actions

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"app/services"
	"app/support/catalog"
)

// ListRustCrates lists the names of every crate on crates.io that depends on
// Laravel Rust. Looking up each crate's repository is a separate step, so
// discovery can queue one small job per crate.
func ListRustCrates(ctx context.Context) ([]string, error) {
	type reverseDependencies struct {
		Versions []struct {
			Crate string `json:"crate"`
		} `json:"versions"`
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}

	crates := services.From(ctx).Crates
	seen := map[string]bool{}
	var names []string

	for page := 1; page <= 20; page++ {
		res, err := crates.
			Query(url.Values{"per_page": {"100"}, "page": {strconv.Itoa(page)}}).
			Get(ctx, "/crates/"+catalog.RustFramework+"/reverse_dependencies")
		if err != nil {
			return nil, err
		}
		if err := res.EnsureSuccessful(); err != nil {
			return nil, fmt.Errorf("listing crates that depend on %s: %w", catalog.RustFramework, err)
		}

		found, err := res.JSON[reverseDependencies]()
		if err != nil {
			return nil, err
		}
		for _, version := range found.Versions {
			if !seen[version.Crate] {
				seen[version.Crate] = true
				names = append(names, version.Crate)
			}
		}
		if len(found.Versions) == 0 || page*100 >= found.Meta.Total {
			break
		}
	}

	return names, nil
}

// CrateRepository finds the GitHub repository a crate names. It reports
// false for crates with no repository, or one that isn't on GitHub.
func CrateRepository(ctx context.Context, crate string) (catalog.Repository, bool, error) {
	type crateResponse struct {
		Crate struct {
			Repository *string `json:"repository"`
		} `json:"crate"`
	}

	res, err := services.From(ctx).Crates.Get(ctx, "/crates/"+url.PathEscape(crate))
	if err != nil {
		return catalog.Repository{}, false, err
	}
	if res.Status == 404 {
		return catalog.Repository{}, false, nil
	}
	if err := res.EnsureSuccessful(); err != nil {
		return catalog.Repository{}, false, fmt.Errorf("reading crate %s: %w", crate, err)
	}

	found, err := res.JSON[crateResponse]()
	if err != nil || found.Crate.Repository == nil {
		return catalog.Repository{}, false, err
	}
	repo, ok := catalog.ParseGitHubURL(*found.Crate.Repository)

	return repo, ok, nil
}

// GitHubSearch is one GitHub search discovery runs.
type GitHubSearch struct {
	Path  string
	Query string
}

// GitHubSearches lists the searches that find Laravel Go and Laravel Rust
// repositories: Ferry's topics, and, with a GITHUB_TOKEN, code search for
// go.mod files that require Laravel Go and for agent skills that mention
// either framework.
func GitHubSearches(ctx context.Context) []GitHubSearch {
	searches := []GitHubSearch{
		{"/search/repositories", "topic:laravel-go fork:false"},
		{"/search/repositories", "topic:laravel-go-package fork:false"},
		{"/search/repositories", "topic:laravel-rust fork:false"},
		{"/search/repositories", "topic:laravel-go-skills fork:false"},
		{"/search/repositories", "topic:laravel-rust-skills fork:false"},
	}
	if services.From(ctx).CanSearchGitHub {
		searches = append(searches,
			GitHubSearch{"/search/code", `"` + catalog.GoFramework + `" filename:go.mod`},
			GitHubSearch{"/search/code", `"` + catalog.GoFramework + `" filename:SKILL.md`},
			GitHubSearch{"/search/code", `"Laravel Rust" filename:SKILL.md`},
		)
	}

	return searches
}

// SearchGitHub runs one search and lists the repositories it finds, up to
// GitHub's limit of 1,000 results.
func SearchGitHub(ctx context.Context, search GitHubSearch) ([]catalog.Repository, error) {
	type searchResults struct {
		Items []struct {
			FullName   string `json:"full_name"`
			Repository struct {
				FullName string `json:"full_name"`
			} `json:"repository"`
		} `json:"items"`
	}

	github := services.From(ctx).GitHub
	seen := map[string]bool{}
	var repos []catalog.Repository

	for page := 1; page <= 10; page++ {
		res, err := github.AcceptJSON().
			Query(url.Values{"q": {search.Query}, "per_page": {"100"}, "page": {strconv.Itoa(page)}}).
			Get(ctx, search.Path)
		if err != nil {
			return nil, err
		}
		if err := res.EnsureSuccessful(); err != nil {
			return nil, fmt.Errorf("searching GitHub for %q: %w", search.Query, err)
		}

		found, err := res.JSON[searchResults]()
		if err != nil {
			return nil, err
		}
		for _, item := range found.Items {
			name := item.FullName
			if name == "" {
				name = item.Repository.FullName
			}
			repo, ok := catalog.ParseGitHubURL(name)
			if ok && !seen[repo.FullName()] {
				seen[repo.FullName()] = true
				repos = append(repos, repo)
			}
		}
		if len(found.Items) < 100 {
			break
		}
	}

	return repos, nil
}
