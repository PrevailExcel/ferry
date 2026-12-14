package actions

import (
	"cmp"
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
				OrWhereHas("also_ports", func(a *model.Builder[models.AlsoPort]) *model.Builder[models.AlsoPort] {
					return a.WhereLike("php_package", pattern, false)
				}).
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

// FindPackage loads one listed package with its category, skills and the
// extra PHP packages it covers.
func FindPackage(ctx context.Context, language, owner, name string) (models.Package, error) {
	return model.Query[models.Package]().
		Scope(models.ListedPackages).
		With("category", "skills", "also_ports").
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
		With("category", "skills", "also_ports").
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
// ports, and how many people asked for a port. Ports come official first,
// then ports whose main PHP package this is before ports that list it after
// their main one, then by stars.
type Ports struct {
	PhpPackage string
	Original   *models.PhpPackage
	Go         []models.Package
	Rust       []models.Package
	Requests   int64

	// GoInstead and RustInstead are what Ferry recommends instead of a
	// port, where a direct port isn't the best route (see
	// catalog.FindInstead). Nil when there's no recommendation, or the
	// recommended package isn't listed.
	GoInstead   *Instead
	RustInstead *Instead
}

// Instead is a listed package recommended instead of a port, and why.
type Instead struct {
	Package models.Package
	Reason  string
}

// loadInstead finds the listed packages Ferry recommends instead of porting
// this PHP package. Only PHP packages in catalog.FindInstead's list cost a
// query.
func (p *Ports) loadInstead(ctx context.Context) error {
	for _, side := range []struct {
		language catalog.Language
		into     **Instead
	}{{catalog.Go, &p.GoInstead}, {catalog.Rust, &p.RustInstead}} {
		pick := catalog.FindInstead(p.PhpPackage, side.language)
		if pick == nil || *side.into != nil {
			continue
		}
		owner, name, _ := strings.Cut(pick.Repository, "/")
		pkg, err := model.Query[models.Package]().
			Scope(models.ListedPackages).
			With("skills", "also_ports").
			WhereEq("language", side.language).
			WhereEq("repo_owner", strings.ToLower(owner)).
			WhereEq("repo_name", strings.ToLower(name)).
			First(ctx)
		if db.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		*side.into = &Instead{Package: pkg, Reason: pick.Reason}
	}

	return nil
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

func (p *Ports) add(pkg models.Package) {
	if pkg.IsGo() {
		p.Go = append(p.Go, pkg)
	} else {
		p.Rust = append(p.Rust, pkg)
	}
}

func (p *Ports) sort() {
	for _, list := range [][]models.Package{p.Go, p.Rust} {
		slices.SortStableFunc(list, func(a, b models.Package) int {
			return cmp.Or(
				cmp.Compare(rank(b.Official), rank(a.Official)),
				cmp.Compare(rank(a.IsCovering()), rank(b.IsCovering())),
				cmp.Compare(b.Stars, a.Stars),
			)
		})
	}
}

func rank(b bool) int {
	if b {
		return 1
	}

	return 0
}

// coveringPorts finds the listed ports whose ferry.json lists the given PHP
// packages after their main one, or every such port when names is nil. Each
// comes back as a listing of that PHP package (see models.Package.AsCovering),
// grouped by PHP package.
func coveringPorts(ctx context.Context, names []string) (map[string][]models.Package, error) {
	links := model.Query[models.AlsoPort]()
	if names != nil {
		links = links.WhereIn("php_package", names)
	}
	found, err := links.OrderBy("id").Get(ctx)
	if err != nil || len(found) == 0 {
		return nil, err
	}

	ids := make([]int64, 0, len(found))
	for _, link := range found {
		if !slices.Contains(ids, link.PackageID) {
			ids = append(ids, link.PackageID)
		}
	}
	packages, err := model.Query[models.Package]().
		Scope(models.ListedPackages).
		With("skills", "also_ports").
		WhereIn("id", ids).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]models.Package, len(packages))
	for _, pkg := range packages {
		byID[pkg.ID] = pkg
	}

	covering := map[string][]models.Package{}
	for _, link := range found {
		pkg, ok := byID[link.PackageID]
		// Skip a hidden port, one with no main PHP package, and one whose
		// main PHP package was since set to this one by hand, which is
		// already listed as a port of it.
		if !ok || pkg.PortedFrom == nil || *pkg.PortedFrom == link.PhpPackage {
			continue
		}
		covering[link.PhpPackage] = append(covering[link.PhpPackage], pkg.AsCovering(link))
	}

	return covering, nil
}

// FindPorts loads a PHP package's lineage from what Ferry already knows.
func FindPorts(ctx context.Context, phpPackage string) (Ports, error) {
	ports := Ports{PhpPackage: phpPackage}

	found, err := model.Query[models.Package]().
		Scope(models.ListedPackages).
		With("skills", "also_ports").
		WhereEq("ported_from", phpPackage).
		OrderByDesc("official").
		OrderByDesc("stars").
		Get(ctx)
	if err != nil {
		return ports, err
	}
	covering, err := coveringPorts(ctx, []string{phpPackage})
	if err != nil {
		return ports, err
	}
	for _, pkg := range append(found, covering[phpPackage]...) {
		ports.add(pkg)
	}
	ports.sort()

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

	if err := ports.loadInstead(ctx); err != nil {
		return ports, err
	}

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
	if covered, err := coveringPorts(ctx, []string{name}); err == nil && len(covered[name]) > 0 {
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
		p, ok := byName[name]
		if !ok {
			// Ferry knows nothing else about it, but may still recommend
			// something instead.
			p = Ports{PhpPackage: name}
			if err := p.loadInstead(ctx); err != nil {
				return nil, nil, err
			}
		}
		resolved = append(resolved, p)
	}

	return resolved, skipped, nil
}

// lineage loads the lineage of the named PHP packages, or of every PHP
// package Ferry knows a port or request for when names is nil.
func lineage(ctx context.Context, names []string) ([]Ports, error) {
	ported := model.Query[models.Package]().
		Scope(models.ListedPackages).
		With("skills", "also_ports").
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
		entry(*pkg.PortedFrom).add(pkg)
	}

	covering, err := coveringPorts(ctx, names)
	if err != nil {
		return nil, err
	}
	for name, ports := range covering {
		p := entry(name)
		for _, pkg := range ports {
			p.add(pkg)
		}
	}
	for _, p := range byName {
		p.sort()
		if err := p.loadInstead(ctx); err != nil {
			return nil, err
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
