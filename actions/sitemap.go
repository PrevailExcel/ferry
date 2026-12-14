package actions

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/model"

	"app/models"
	"app/support/catalog"
)

// SitemapPage is one page Ferry wants search engines to know about. LastMod
// is zero when Ferry can't say when the page last changed.
type SitemapPage struct {
	Path    string
	LastMod time.Time
}

// SitemapPages lists every page in sitemap.xml: the browse and landing
// pages, each language's categories and agent skills where it has any,
// every listed package, every PHP vendor with a port, and every PHP package
// with a port or a request. ferry:indexnow pings the same list.
func SitemapPages(ctx context.Context) ([]SitemapPage, error) {
	pages := []SitemapPage{
		{Path: "/"},
		{Path: "/php"},
		{Path: "/plan"},
		{Path: "/packages"},
		{Path: "/go"},
		{Path: "/rust"},
		{Path: "/packages?kind=skill"},
		{Path: "/packages?origin=official"},
		{Path: "/agents"},
	}

	categories, err := ListedCategoriesIn(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, c := range categories {
		pages = append(pages, SitemapPage{Path: "/packages?category=" + c.Slug})
	}

	for _, language := range []catalog.Language{catalog.Go, catalog.Rust} {
		listed, err := ListedCategoriesIn(ctx, string(language))
		if err != nil {
			return nil, err
		}
		for _, c := range listed {
			pages = append(pages, SitemapPage{Path: "/" + string(language) + "/" + c.Slug})
		}

		skills, err := SearchPackages(PackageQuery{Language: string(language), Kind: "skill"}).Count(ctx)
		if err != nil {
			return nil, err
		}
		if skills > 0 {
			pages = append(pages, SitemapPage{Path: "/" + string(language) + "/skills"})
		}
	}

	packages, err := model.Query[models.Package]().Scope(models.ListedPackages).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	lineage, err := AllLineage(ctx)
	if err != nil {
		return nil, err
	}

	for _, vendor := range PortedVendors(lineage) {
		pages = append(pages, SitemapPage{Path: "/php/" + vendor})
	}

	for _, pkg := range packages {
		pages = append(pages, SitemapPage{Path: pkg.Path(), LastMod: pkg.UpdatedAt})
	}
	// A PHP page changes when any port on it does, including ports that
	// list it after their main package.
	for _, p := range lineage {
		var newest time.Time
		for _, pkg := range append(slices.Clone(p.Go), p.Rust...) {
			if pkg.UpdatedAt.After(newest) {
				newest = pkg.UpdatedAt
			}
		}
		pages = append(pages, SitemapPage{Path: "/php/" + p.PhpPackage, LastMod: newest})
	}

	return pages, nil
}

// ListedCategoriesIn returns the categories that have listed packages in one
// language ("go" or "rust"), with their counts in that language. An empty
// language counts both.
func ListedCategoriesIn(ctx context.Context, language string) ([]models.Category, error) {
	categories, err := model.Query[models.Category]().
		WithCountQuery("packages", func(q *model.Builder[models.Package]) *model.Builder[models.Package] {
			q = q.Scope(models.ListedPackages)
			if language != "" {
				q = q.WhereEq("language", language)
			}

			return q
		}).
		OrderBy("position").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(categories, func(c models.Category) bool { return c.PackagesCount == 0 }), nil
}
