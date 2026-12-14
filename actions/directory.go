package actions

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/support/catalog"
)

// PackageQuery filters and sorts the directory. Every field is optional.
type PackageQuery struct {
	Q          string
	Language   string
	Origin     string
	Category   string
	Kind       string
	AgentReady bool
	Sort       string
}

// SearchPackages builds the query behind browsing, the API, and the MCP
// server's search tool, so all three answer the same way.
func SearchPackages(f PackageQuery) *model.Builder[models.Package] {
	q := model.Query[models.Package]().Scope(models.ListedPackages)

	if term := strings.TrimSpace(f.Q); term != "" {
		pattern := "%" + escapeLike(term) + "%"
		q = q.WhereGroup(func(g *model.Builder[models.Package]) *model.Builder[models.Package] {
			return g.WhereLike("module", pattern, false).
				OrWhereLike("repo_name", pattern, false).
				OrWhereLike("repo_owner", pattern, false).
				OrWhereLike("description", pattern, false).
				OrWhereLike("ported_from", pattern, false).
				OrWhereHas("skills", func(s *model.Builder[models.Skill]) *model.Builder[models.Skill] {
					return s.WhereGroup(func(g *model.Builder[models.Skill]) *model.Builder[models.Skill] {
						return g.WhereLike("name", pattern, false).OrWhereLike("description", pattern, false)
					})
				})
		})
	}
	if f.Language == string(catalog.Go) || f.Language == string(catalog.Rust) {
		q = q.WhereEq("language", f.Language)
	}
	switch f.Origin {
	case "ported":
		q = q.WhereNotNull("ported_from")
	case "official":
		q = q.WhereNotNull("ported_from").WhereEq("official", true)
	case "community":
		q = q.WhereNotNull("ported_from").WhereEq("official", false)
	case "new":
		q = q.WhereNull("ported_from")
	}
	switch models.Kind(f.Kind) {
	case models.PackageKind, models.SkillKind:
		q = q.WhereEq("kind", f.Kind)
	}
	if f.AgentReady {
		q = q.Has("skills")
	}
	if f.Category != "" {
		q = q.WhereIn("category_id", model.Query[models.Category]().WhereEq("slug", f.Category).Select("id"))
	}

	switch f.Sort {
	case "newest":
		return q.OrderByDesc("created_at").OrderByDesc("id")
	case "name":
		return q.OrderBy("repo_name").OrderBy("id")
	default:
		return q.OrderByDesc("stars").OrderBy("repo_name").OrderBy("id")
	}
}

func escapeLike(term string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(term)
}

// FindPackage loads one listed package with its category and skills.
func FindPackage(ctx context.Context, language, owner, name string) (models.Package, error) {
	return model.Query[models.Package]().
		Scope(models.ListedPackages).
		With("category", "skills").
		WhereEq("language", language).
		WhereEq("repo_owner", strings.ToLower(owner)).
		WhereEq("repo_name", strings.ToLower(name)).
		First(ctx)
}

// FindPackageByModule loads a listed package by its Go module path or crate
// name, the identifiers agents are most likely to have.
func FindPackageByModule(ctx context.Context, module string) (models.Package, error) {
	return model.Query[models.Package]().
		Scope(models.ListedPackages).
		With("category", "skills").
		WhereLike("module", escapeLike(strings.TrimSpace(module)), false).
		OrderByDesc("stars").
		First(ctx)
}

// Siblings are the other listed ports of the same PHP package.
func Siblings(ctx context.Context, pkg models.Package) ([]models.Package, error) {
	if pkg.PortedFrom == nil {
		return nil, nil
	}

	return model.Query[models.Package]().
		Scope(models.ListedPackages).
		WithCount("skills").
		WhereEq("ported_from", *pkg.PortedFrom).
		WhereNe("id", pkg.ID).
		OrderByDesc("stars").
		Get(ctx)
}

// NormalizeComposerName lower-cases a PHP package's Composer name and reports
// whether it's well formed, such as "spatie/laravel-permission".
func NormalizeComposerName(name string) (string, bool) {
	return catalog.NormalizeComposerName(name)
}

// Ports is a PHP package's lineage: the original, its listed Go and Rust
// ports (official ports first, then by stars), and how many people asked
// for a port.
type Ports struct {
	PhpPackage string
	Original   *models.PhpPackage
	Go         []models.Package
	Rust       []models.Package
	Requests   int64
}

// GoBuiltIn is the Laravel Go feature that does this package's job, or nil.
func (p Ports) GoBuiltIn() *catalog.BuiltIn {
	return catalog.FindBuiltIn(p.PhpPackage, catalog.Go)
}

// RustBuiltIn is the Laravel Rust feature that does this package's job, or
// nil.
func (p Ports) RustBuiltIn() *catalog.BuiltIn {
	return catalog.FindBuiltIn(p.PhpPackage, catalog.Rust)
}

// FindPorts loads a PHP package's lineage from what Ferry already knows.
func FindPorts(ctx context.Context, phpPackage string) (Ports, error) {
	ports := Ports{PhpPackage: phpPackage}

	found, err := model.Query[models.Package]().
		Scope(models.ListedPackages).
		With("skills").
		WhereEq("ported_from", phpPackage).
		OrderByDesc("official").
		OrderByDesc("stars").
		Get(ctx)
	if err != nil {
		return ports, err
	}
	for _, pkg := range found {
		if pkg.IsGo() {
			ports.Go = append(ports.Go, pkg)
		} else {
			ports.Rust = append(ports.Rust, pkg)
		}
	}

	original, err := model.Query[models.PhpPackage]().WhereEq("name", phpPackage).First(ctx)
	if err == nil {
		ports.Original = &original
	} else if !db.IsNotFound(err) {
		return ports, err
	}

	votes, err := model.Query[models.PortRequest]().WhereEq("php_package", phpPackage).Value[int64](ctx, "votes")
	if err != nil && !db.IsNotFound(err) {
		return ports, err
	}
	ports.Requests = votes

	return ports, nil
}

// ResolvePhpQuery reports whether a search is for a PHP package by its
// Composer name, so search can open its lineage page instead. A name that
// is also a listed Go or Rust repository stays a search.
func ResolvePhpQuery(ctx context.Context, q string) (string, bool) {
	name, ok := NormalizeComposerName(q)
	if !ok {
		return "", false
	}

	owner, repo, _ := strings.Cut(name, "/")
	isRepo, err := model.Query[models.Package]().
		Scope(models.ListedPackages).
		WhereLike("repo_owner", owner, false).
		WhereLike("repo_name", repo, false).
		Exists(ctx)
	if err != nil || isRepo {
		return "", false
	}

	if known, err := model.Query[models.PhpPackage]().WhereEq("name", name).Exists(ctx); err == nil && known {
		return name, true
	}
	if ported, err := model.Query[models.Package]().Scope(models.ListedPackages).WhereEq("ported_from", name).Exists(ctx); err == nil && ported {
		return name, true
	}
	if _, err := EnsurePhpPackage(ctx, name, PhpPackageMaxAge); err == nil {
		return name, true
	}

	return "", false
}

// LoadLineage is FindPorts for a page someone asked for by name: it reads
// the original from Packagist when Ferry doesn't have it yet, so every
// Composer package has a page, ported or not. It returns
// ErrPhpPackageNotFound when neither Packagist nor Ferry knows the name.
func LoadLineage(ctx context.Context, phpPackage string) (Ports, error) {
	if _, err := EnsurePhpPackage(ctx, phpPackage, PhpPackageMaxAge); err != nil && !errors.Is(err, ErrPhpPackageNotFound) {
		// Packagist is unreachable: show what Ferry has.
		return FindPorts(ctx, phpPackage)
	}

	ports, err := FindPorts(ctx, phpPackage)
	if err != nil {
		return ports, err
	}
	if ports.Original == nil && len(ports.Go) == 0 && len(ports.Rust) == 0 {
		return ports, ErrPhpPackageNotFound
	}

	return ports, nil
}

// AllLineage is the whole map: every PHP package with a listed port, and
// every PHP package people asked to have ported, sorted by name. Migration
// tools read it through the API.
func AllLineage(ctx context.Context) ([]Ports, error) {
	return lineage(ctx, nil)
}

// VendorLineage is the part of the map for one Composer vendor, such as
// spatie: each of its PHP packages that has a listed port or a request.
func VendorLineage(ctx context.Context, vendor string) ([]Ports, error) {
	all, err := AllLineage(ctx)
	if err != nil {
		return nil, err
	}

	var mine []Ports
	for _, p := range all {
		if strings.HasPrefix(p.PhpPackage, vendor+"/") {
			mine = append(mine, p)
		}
	}

	return mine, nil
}

// PortedVendors lists, in order, the Composer vendors with at least one
// listed port in the map, each once.
func PortedVendors(lineage []Ports) []string {
	seen := map[string]bool{}
	var vendors []string
	for _, p := range lineage {
		vendor, _, _ := strings.Cut(p.PhpPackage, "/")
		if seen[vendor] || len(p.Go)+len(p.Rust) == 0 {
			continue
		}
		seen[vendor] = true
		vendors = append(vendors, vendor)
	}

	return vendors
}

// MaxMigrationPackages caps how many Composer packages one migration plan
// resolves.
const MaxMigrationPackages = 200

// ResolveMigration maps a PHP app's Composer dependencies to their Go and
// Rust ports, in the order given. Platform requirements (php, ext-*, lib-*,
// composer-*) and malformed names are skipped and returned separately. It
// reads only what Ferry knows, so it's fast enough for a whole composer.json.
func ResolveMigration(ctx context.Context, packages []string) (resolved []Ports, skipped []string, err error) {
	seen := map[string]bool{}
	var names []string
	for _, raw := range packages {
		name, ok := NormalizeComposerName(raw)
		if !ok {
			if strings.TrimSpace(raw) != "" {
				skipped = append(skipped, raw)
			}
			continue
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
		if len(names) == MaxMigrationPackages {
			break
		}
	}
	if len(names) == 0 {
		return []Ports{}, skipped, nil
	}

	found, err := lineage(ctx, names)
	if err != nil {
		return nil, nil, err
	}
	byName := map[string]Ports{}
	for _, p := range found {
		byName[p.PhpPackage] = p
	}

	resolved = make([]Ports, 0, len(names))
	for _, name := range names {
		if p, ok := byName[name]; ok {
			resolved = append(resolved, p)
		} else {
			resolved = append(resolved, Ports{PhpPackage: name})
		}
	}

	return resolved, skipped, nil
}

// lineage loads the lineage of the named PHP packages, or of every PHP
// package Ferry knows a port or request for when names is nil.
func lineage(ctx context.Context, names []string) ([]Ports, error) {
	ported := model.Query[models.Package]().
		Scope(models.ListedPackages).
		With("skills").
		WhereNotNull("ported_from")
	requested := model.Query[models.PortRequest]()
	if names != nil {
		ported = ported.WhereIn("ported_from", names)
		requested = requested.WhereIn("php_package", names)
	}

	packages, err := ported.OrderBy("ported_from").OrderByDesc("official").OrderByDesc("stars").Get(ctx)
	if err != nil {
		return nil, err
	}

	byName := map[string]*Ports{}
	var found []string
	entry := func(name string) *Ports {
		if p, ok := byName[name]; ok {
			return p
		}
		byName[name] = &Ports{PhpPackage: name}
		found = append(found, name)

		return byName[name]
	}

	for _, pkg := range packages {
		p := entry(*pkg.PortedFrom)
		if pkg.IsGo() {
			p.Go = append(p.Go, pkg)
		} else {
			p.Rust = append(p.Rust, pkg)
		}
	}

	requests, err := requested.Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, req := range requests {
		entry(req.PhpPackage).Requests = req.Votes
	}

	lookup := names
	if lookup == nil {
		lookup = found
	}
	if len(lookup) > 0 {
		originals, err := model.Query[models.PhpPackage]().WhereIn("name", lookup).Get(ctx)
		if err != nil {
			return nil, err
		}
		for i := range originals {
			if names != nil {
				entry(originals[i].Name)
			}
			if p, ok := byName[originals[i].Name]; ok {
				p.Original = &originals[i]
			}
		}
	}

	slices.Sort(found)
	all := make([]Ports, 0, len(found))
	for _, name := range found {
		all = append(all, *byName[name])
	}

	return all, nil
}

// RequestPort records one more request for a port of a PHP package and
// returns the total.
func RequestPort(ctx context.Context, phpPackage string) (int64, error) {
	request, created, err := model.FirstOrCreate[models.PortRequest](ctx, db.Values{"php_package": phpPackage}, nil)
	if err != nil {
		return 0, err
	}
	if !created {
		if err := model.Increment(ctx, &request, "votes", 1); err != nil {
			return 0, err
		}
	}

	return request.Votes, nil
}

// MostRequestedPorts lists the PHP packages people most want ported.
func MostRequestedPorts(ctx context.Context, limit int) ([]models.PortRequest, error) {
	return model.Query[models.PortRequest]().OrderByDesc("votes").OrderBy("id").Limit(limit).Get(ctx)
}
