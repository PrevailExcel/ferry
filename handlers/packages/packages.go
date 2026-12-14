package packages

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/head"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/queue"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/agents"
	"app/handlers/home"
	"app/jobs"
	"app/models"
	"app/present"
	"app/support/catalog"
)

type Filters struct {
	Q        string `json:"q"`
	Language string `json:"language"`
	Origin   string `json:"origin"`
	Category string `json:"category"`
	Kind     string `json:"kind"`
	Agent    string `json:"agent"`
	Sort     string `json:"sort"`
}

func (f *Filters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Q, rule.Max(100)),
		rule.Field(&f.Language, rule.In("go", "rust")),
		rule.Field(&f.Origin, rule.In("ported", "official", "community", "new")),
		rule.Field(&f.Kind, rule.In("package", "skill")),
		rule.Field(&f.Agent, rule.In("ready")),
		rule.Field(&f.Sort, rule.In("stars", "newest", "name")),
	)
}

type IndexPage struct {
	Filters      Filters
	Packages     *pagination.Paginator[models.Package]
	Categories   []models.Category
	CategoryName string
	Requests     []models.PortRequest
	Hub          *Hub
}

func Index(r *web.Request) *web.Response {
	filters := Filters{Sort: "stars"}
	if err := r.QueryInto(&filters); err != nil {
		return web.Fail(err)
	}

	// A plain language, category or skills listing has its own page.
	if path := HubPath(filters); path != "" {
		if page := r.URL.Query().Get("page"); page != "" && page != "1" {
			path += "?page=" + url.QueryEscape(page)
		}

		return web.Redirect(path).WithStatus(http.StatusMovedPermanently)
	}

	// Searching for a Composer name opens that PHP package's lineage.
	if filters.Q != "" && r.URL.Query().Get("exact") == "" {
		if name, ok := actions.ResolvePhpQuery(r, filters.Q); ok {
			return web.Redirect("/php/" + name)
		}
	}

	categories, err := home.ListedCategories(r)
	if err != nil {
		return web.Fail(err)
	}

	packages, err := actions.SearchPackages(actions.PackageQuery{
		Q:          filters.Q,
		Language:   filters.Language,
		Origin:     filters.Origin,
		Category:   filters.Category,
		Kind:       filters.Kind,
		AgentReady: filters.Agent == "ready",
		Sort:       filters.Sort,
	}).With("category").WithCount("skills").Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}

	requests, err := actions.MostRequestedPorts(r, 5)
	if err != nil {
		return web.Fail(err)
	}

	page := IndexPage{
		Filters: filters,
		Packages: packages.Appends(url.Values{
			"q": {filters.Q}, "language": {filters.Language}, "origin": {filters.Origin},
			"category": {filters.Category}, "kind": {filters.Kind}, "agent": {filters.Agent}, "sort": {filters.Sort},
		}),
		Categories: categories,
		Requests:   requests,
	}
	for _, c := range categories {
		if c.Slug == filters.Category {
			page.CategoryName = c.Name
		}
	}

	// Search results are thin and endless: let search engines follow them to
	// the packages, but not index them.
	robots := ""
	if filters.Q != "" {
		robots = "noindex, follow"
	}

	head.Merge(r, head.Head{
		Robots:      robots,
		Title:       browseTitle(filters, page.CategoryName),
		Description: "Search packages for Laravel Go and Laravel Rust, including ports of the PHP packages you already use.",
		Canonical:   head.CurrentURL("language", "kind", "category", "page"),
	})

	return web.View("packages.index", page)
}

func browseTitle(f Filters, category string) string {
	switch {
	case f.Origin == "official":
		return "Official ports"
	case f.Origin == "community":
		return "Community ports"
	case f.Origin == "new":
		return "Built new for Laravel Go and Laravel Rust"
	case f.Q != "":
		return "Results for “" + f.Q + "”"
	case category != "":
		return category + " packages"
	case f.Kind == "skill":
		return "Agent skills for Laravel Go and Laravel Rust"
	case f.Agent == "ready":
		return "Agent-ready packages"
	case f.Language == "go":
		return "Laravel Go packages"
	case f.Language == "rust":
		return "Laravel Rust packages"
	default:
		return "All packages"
	}
}

type ShowPage struct {
	Package  models.Package
	Siblings []models.Package
	Related  []models.Package
	Answers  []present.Answer
	Badge    string
}

func Show(r *web.Request) *web.Response {
	language := r.PathValue("language")
	if language != string(catalog.Go) && language != string(catalog.Rust) {
		return web.Abort(http.StatusNotFound)
	}

	pkg, err := actions.FindPackage(r, language, r.PathValue("owner"), r.PathValue("name"))
	if err != nil {
		return web.Fail(err)
	}

	if agents.WantsMarkdown(r) {
		return agents.PackageMarkdown(r, pkg)
	}

	base := present.Base(r)
	page := ShowPage{
		Package: pkg,
		Answers: present.PackageAnswers(pkg),
		Badge:   "[![" + "Ferry" + "](" + base + "/badge/" + string(pkg.Language) + "/" + pkg.RepoOwner + "/" + pkg.RepoName + ")](" + base + pkg.Path() + ")",
	}

	if page.Siblings, err = actions.Siblings(r, pkg); err != nil {
		return web.Fail(err)
	}

	if pkg.CategoryID != nil {
		page.Related, err = model.Query[models.Package]().
			Scope(models.ListedPackages).
			WithCount("skills").
			WhereEq("category_id", *pkg.CategoryID).
			WhereNe("id", pkg.ID).
			OrderByDesc("stars").
			Limit(4).
			Get(r)
		if err != nil {
			return web.Fail(err)
		}
	}

	head.Merge(r, head.Head{
		Title:       packageTitle(pkg),
		Description: packageDescription(pkg),
		Schemas:     present.PackageSchemas(pkg, present.Base(r)),
		Links: []head.Link{{
			Rel:  "alternate",
			Type: "text/markdown",
			Href: pkg.Path() + "?format=md",
		}},
	})

	return web.View("packages.show", page).WithHeader("Vary", "Accept")
}

// packageTitle leads with what people search for: the package, and for a
// port, the PHP package it replaces.
func packageTitle(p models.Package) string {
	switch {
	case p.IsSkill():
		return p.RepoName + ": agent skills for " + p.LanguageName()
	case p.PortedFrom == nil:
		return p.RepoName + " for " + p.LanguageName()
	case p.Official:
		return p.RepoName + ": official " + p.LanguageName() + " port of " + *p.PortedFrom
	default:
		return p.RepoName + ": " + p.LanguageName() + " port of " + *p.PortedFrom
	}
}

func packageDescription(p models.Package) string {
	text := strings.TrimSpace(p.Summary())
	if text != "" && !strings.HasSuffix(text, ".") {
		text += "."
	}
	if p.PortedFrom != nil {
		text += " " + p.PortKind() + " of " + *p.PortedFrom + "."
	}
	if names := p.AlsoPortNames(); len(names) > 0 {
		text += " Also ports " + strings.Join(names, ", ") + "."
	}
	if !p.IsSkill() {
		text += " Install: " + p.InstallCommand()
	}

	return strings.TrimSpace(text)
}

type Submission struct {
	Repository string `json:"repository"`
	PortedFrom string `json:"ported_from" transform:"lowercase"`
}

func (f *Submission) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Repository, rule.Required, rule.Max(300), rule.Func(func(_ context.Context, field validation.Field) error {
			if _, ok := catalog.ParseGitHubURL(field.String()); !ok {
				return field.Fail("Enter a GitHub repository, such as https://github.com/you/your-package.")
			}

			return nil
		})),
		rule.Field(&f.PortedFrom, rule.Max(200), rule.Message(
			rule.Regex(`^[a-z0-9][a-z0-9_.-]*/[a-z0-9][a-z0-9_.-]*$`),
			"Enter the PHP package's Composer name, such as spatie/laravel-permission.",
		)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Submission]()
	if err != nil {
		return web.Fail(err)
	}

	repo, _ := catalog.ParseGitHubURL(form.Repository)

	if _, err := queue.Dispatch(r, jobs.ImportRepository{
		Owner:      repo.Owner,
		Name:       repo.Name,
		Source:     models.Submitted,
		PortedFrom: form.PortedFrom,
	}); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/").
		WithFragment("submit").
		With("status", "Thanks. Ferry is checking "+repo.FullName()+" now. If its go.mod or Cargo.toml depends on Laravel Go or Laravel Rust, it will be listed within a few minutes.")
}
