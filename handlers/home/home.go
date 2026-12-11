package home

import (
	"cmp"
	"context"
	"slices"

	"go.laravel.com/head"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/present"
	"app/support/catalog"
)

type Page struct {
	Base       string
	Recent     []models.Package
	Ports      []Port
	Categories []models.Category
	GoCount    int
	RustCount  int
}

// Port is one PHP package and its listed ports, for the "Ported from PHP"
// table.
type Port struct {
	PhpPackage string
	Go         *models.Package
	Rust       *models.Package
}

// GoBuiltIn is the Laravel Go feature that makes a port unnecessary, or nil.
func (p Port) GoBuiltIn() *catalog.BuiltIn {
	return catalog.FindBuiltIn(p.PhpPackage, catalog.Go)
}

// RustBuiltIn is the Laravel Rust feature that makes a port unnecessary, or
// nil.
func (p Port) RustBuiltIn() *catalog.BuiltIn {
	return catalog.FindBuiltIn(p.PhpPackage, catalog.Rust)
}

func (p Port) stars() int64 {
	var stars int64
	if p.Go != nil {
		stars += p.Go.Stars
	}
	if p.Rust != nil {
		stars += p.Rust.Stars
	}

	return stars
}

func Show(r *web.Request) *web.Response {
	listed := model.Query[models.Package]().Scope(models.ListedPackages)

	recent, err := listed.With("category").WithCount("skills").Latest("created_at").Limit(8).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	ported, err := listed.WhereNotNull("ported_from").OrderBy("ported_from").Limit(200).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	categories, err := ListedCategories(r)
	if err != nil {
		return web.Fail(err)
	}

	goCount, err := listed.WhereEq("language", catalog.Go).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	rustCount, err := listed.WhereEq("language", catalog.Rust).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	head.Merge(r, head.Head{
		Title:         "Ferry: Your Laravel packages, across languages",
		Description:   "Look up any Laravel PHP package and find its Laravel Go and Laravel Rust ports: official or community, how complete, and how well maintained.",
		Schemas:       present.SiteSchemas(present.Base(r)),
		TitleTemplate: "%s",
	})

	return web.View("home", Page{
		Base:       present.Base(r),
		Recent:     recent,
		Ports:      groupPorts(ported, 6),
		Categories: categories,
		GoCount:    goCount,
		RustCount:  rustCount,
	})
}

// ListedCategories returns the categories that have listed packages, with
// their counts.
func ListedCategories(ctx context.Context) ([]models.Category, error) {
	categories, err := model.Query[models.Category]().
		WithCountQuery("packages", func(q *model.Builder[models.Package]) *model.Builder[models.Package] {
			return q.Scope(models.ListedPackages)
		}).
		OrderBy("position").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(categories, func(c models.Category) bool { return c.PackagesCount == 0 }), nil
}

// better prefers official ports, then stars.
func better(pkg, current *models.Package) bool {
	switch {
	case current == nil:
		return true
	case pkg.Official != current.Official:
		return pkg.Official
	default:
		return pkg.Stars > current.Stars
	}
}

func groupPorts(packages []models.Package, limit int) []Port {
	var ports []Port
	for i := range packages {
		pkg := &packages[i]
		if len(ports) == 0 || ports[len(ports)-1].PhpPackage != *pkg.PortedFrom {
			ports = append(ports, Port{PhpPackage: *pkg.PortedFrom})
		}

		port := &ports[len(ports)-1]
		if pkg.IsGo() && better(pkg, port.Go) {
			port.Go = pkg
		}
		if !pkg.IsGo() && better(pkg, port.Rust) {
			port.Rust = pkg
		}
	}

	slices.SortStableFunc(ports, func(a, b Port) int { return cmp.Compare(b.stars(), a.stars()) })

	return ports[:min(limit, len(ports))]
}
