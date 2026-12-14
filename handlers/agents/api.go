package agents

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/home"
	"app/present"
)

type APIFilters struct {
	Q          string `json:"q"`
	Language   string `json:"language"`
	Origin     string `json:"origin"`
	Category   string `json:"category"`
	Kind       string `json:"kind"`
	AgentReady bool   `json:"agent_ready"`
	Sort       string `json:"sort"`
	PerPage    int    `json:"per_page"`
}

func (f *APIFilters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Q, rule.Max(100)),
		rule.Field(&f.Language, rule.In("go", "rust")),
		rule.Field(&f.Origin, rule.In("ported", "official", "community", "new")),
		rule.Field(&f.Kind, rule.In("package", "skill")),
		rule.Field(&f.Sort, rule.In("stars", "newest", "name")),
		rule.Field(&f.PerPage, rule.Min(1), rule.Max(100)),
	)
}

// PackagesIndex lists packages as JSON: GET /api/packages.
func PackagesIndex(r *web.Request) *web.Response {
	filters := APIFilters{Sort: "stars", PerPage: 25}
	if err := r.QueryInto(&filters); err != nil {
		return web.Fail(err)
	}

	page, err := actions.SearchPackages(actions.PackageQuery{
		Q:          filters.Q,
		Language:   filters.Language,
		Origin:     filters.Origin,
		Category:   filters.Category,
		Kind:       filters.Kind,
		AgentReady: filters.AgentReady,
		Sort:       filters.Sort,
	}).With("category", "skills", "also_ports").Paginate(r, r.Page(filters.PerPage))
	if err != nil {
		return web.Fail(err)
	}

	query := url.Values{
		"q": {filters.Q}, "language": {filters.Language}, "origin": {filters.Origin},
		"category": {filters.Category}, "kind": {filters.Kind}, "sort": {filters.Sort},
		"per_page": {strconv.Itoa(filters.PerPage)},
	}
	if filters.AgentReady {
		query.Set("agent_ready", "true")
	}
	page = page.Appends(query)

	return web.JSON(map[string]any{
		"data": present.NewPackages(page.Items(), present.Base(r)),
		"meta": map[string]any{
			"total":        page.Total(),
			"current_page": page.CurrentPage(),
			"last_page":    page.LastPage(),
			"per_page":     page.PerPage(),
		},
		"links": map[string]any{
			"prev": nilIfBlank(page.PreviousPageURL()),
			"next": nilIfBlank(page.NextPageURL()),
		},
	})
}

// PackagesShow returns one package as JSON: GET /api/packages/{language}/{owner}/{name}.
func PackagesShow(r *web.Request) *web.Response {
	pkg, err := actions.FindPackage(r, r.PathValue("language"), r.PathValue("owner"), r.PathValue("name"))
	if db.IsNotFound(err) {
		return web.JSON(map[string]string{"message": "Ferry doesn't list that package."}).WithStatus(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}

	siblings, err := actions.Siblings(r, pkg)
	if err != nil {
		return web.Fail(err)
	}

	base := present.Base(r)

	return web.JSON(map[string]any{
		"data":     present.NewPackage(pkg, base),
		"siblings": present.NewPackages(siblings, base),
	})
}

// PortsShow lists the ports of a PHP package: GET /api/ports?php_package=vendor/name.
func PortsShow(r *web.Request) *web.Response {
	var query struct {
		PhpPackage string `json:"php_package"`
	}
	if err := r.QueryInto(&query); err != nil {
		return web.Fail(err)
	}

	name, ok := actions.NormalizeComposerName(query.PhpPackage)
	if !ok {
		return web.JSON(map[string]string{"message": "php_package must be a Composer name, such as spatie/laravel-permission."}).
			WithStatus(http.StatusUnprocessableEntity)
	}

	ports, err := actions.FindPorts(r, name)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": present.NewPorts(ports, present.Base(r))})
}

// PhpShow is a PHP package's lineage: GET /api/php/{vendor}/{name}. Unlike
// /api/ports it reads Packagist for packages Ferry hasn't seen, and answers
// 404 for names Packagist doesn't know.
func PhpShow(r *web.Request) *web.Response {
	name, ok := actions.NormalizeComposerName(r.PathValue("vendor") + "/" + r.PathValue("name"))
	if !ok {
		return notFound("Not a Composer package name.")
	}

	ports, err := actions.LoadLineage(r, name)
	if errors.Is(err, actions.ErrPhpPackageNotFound) {
		return notFound("Packagist doesn't list " + name + ".")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": present.NewPorts(ports, present.Base(r))})
}

// LineageIndex is the whole migration map in one document: every PHP
// package with a listed port or a port request. GET /api/lineage. Migration
// tools can cache it and refresh it daily.
func LineageIndex(r *web.Request) *web.Response {
	all, err := actions.AllLineage(r)
	if err != nil {
		return web.Fail(err)
	}

	docs := present.NewLineage(all, present.Base(r))
	counts := map[string]int{"go_and_rust": 0, "go_only": 0, "rust_only": 0, "built_in": 0, "not_ported": 0}
	for _, d := range docs {
		counts[d.Status]++
	}

	return web.JSON(map[string]any{
		"data": docs,
		"meta": map[string]any{
			"total":        len(docs),
			"by_status":    counts,
			"generated_at": date.Now(r),
		},
	}).WithHeader("Cache-Control", "public, max-age=900")
}

func notFound(message string) *web.Response {
	return web.JSON(map[string]string{"message": message}).WithStatus(http.StatusNotFound)
}

// CategoriesIndex lists categories with packages: GET /api/categories.
func CategoriesIndex(r *web.Request) *web.Response {
	categories, err := home.ListedCategories(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": present.NewCategories(categories, present.Base(r))})
}

type NewPortRequest struct {
	PhpPackage string `json:"php_package"`
}

func (f *NewPortRequest) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.PhpPackage, rule.Required, rule.Max(200)))
}

// PortRequestsStore records a port request: POST /api/port-requests.
func PortRequestsStore(r *web.Request) *web.Response {
	form, err := r.Validate[NewPortRequest]()
	if err != nil {
		return web.Fail(err)
	}

	name, ok := actions.NormalizeComposerName(form.PhpPackage)
	if !ok {
		return web.JSON(map[string]string{"message": "php_package must be a Composer name, such as spatie/laravel-permission."}).
			WithStatus(http.StatusUnprocessableEntity)
	}

	votes, err := actions.RequestPort(r, name)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": map[string]any{"php_package": name, "port_requests": votes}}).
		WithStatus(http.StatusCreated)
}

func nilIfBlank(s string) any {
	if s == "" {
		return nil
	}

	return s
}

type MigrationPlanRequest struct {
	Packages []string        `json:"packages"`
	Composer json.RawMessage `json:"composer"`
	Target   string          `json:"target"`
}

func (f *MigrationPlanRequest) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Target, rule.In("go", "rust")))
}

// MigrationPlan maps a PHP app's dependencies to Laravel Go and Laravel
// Rust ports: POST /api/migration-plan with {"packages": [...]} or
// {"composer": <composer.json>}, and optionally "target": "go" or "rust".
func MigrationPlan(r *web.Request) *web.Response {
	form, err := r.Validate[MigrationPlanRequest]()
	if err != nil {
		return web.Fail(err)
	}

	packages := form.Packages
	if len(form.Composer) > 0 {
		fromComposer, err := ComposerPackages(form.Composer)
		if err != nil {
			return web.JSON(map[string]string{"message": err.Error()}).WithStatus(http.StatusUnprocessableEntity)
		}
		packages = append(packages, fromComposer...)
	}
	if len(packages) == 0 {
		return web.JSON(map[string]string{"message": "Send packages, a list of Composer names, or composer, the contents of composer.json."}).
			WithStatus(http.StatusUnprocessableEntity)
	}

	plan, err := BuildPlan(r, packages, form.Target)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": plan})
}

// ComposerPackages lists the packages composer.json requires, require
// first, then require-dev, each sorted by name. It accepts the document as
// a JSON object or as a JSON string holding it.
func ComposerPackages(raw json.RawMessage) ([]string, error) {
	require, dev, err := ComposerRequirements(raw)

	return append(require, dev...), err
}

// ComposerRequirements is ComposerPackages with require and require-dev kept
// apart.
func ComposerRequirements(raw json.RawMessage) (require, dev []string, err error) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		raw = json.RawMessage(text)
	}

	var composer struct {
		Require    map[string]string `json:"require"`
		RequireDev map[string]string `json:"require-dev"`
	}
	if err := json.Unmarshal(raw, &composer); err != nil {
		return nil, nil, errors.New("composer isn't a valid composer.json document")
	}

	return slices.Sorted(maps.Keys(composer.Require)), slices.Sorted(maps.Keys(composer.RequireDev)), nil
}
