// Package present shapes listings for agents and the API: JSON documents and
// Markdown, built from the same fields so every interface agrees.
package present

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/config"

	"app/actions"
	"app/models"
	"app/support/catalog"
)

// Base is the site's address, from APP_URL, so links agents receive are
// absolute and stable whichever host served the request.
func Base(ctx context.Context) string {
	return config.From(ctx).App.URL
}

type Package struct {
	Name          string      `json:"name"`
	Owner         string      `json:"owner"`
	Kind          string      `json:"kind"`
	Language      string      `json:"language"`
	Framework     string      `json:"framework"`
	Module        string      `json:"module"`
	Description   string      `json:"description"`
	Install       string      `json:"install"`
	PortedFrom    *string     `json:"ported_from"`
	Ports         []string    `json:"ports"`
	Origin        string      `json:"origin"`
	Official      bool        `json:"official"`
	Parity        *Parity     `json:"parity"`
	Maintenance   Maintenance `json:"maintenance"`
	OpenIssues    int64       `json:"open_issues"`
	PushedAt      *time.Time  `json:"pushed_at"`
	PhpURL        *string     `json:"php_url"`
	Category      *string     `json:"category"`
	Stars         int64       `json:"stars"`
	LatestVersion *string     `json:"latest_version"`
	ReleasedAt    *time.Time  `json:"released_at"`
	License       *string     `json:"license"`
	Archived      bool        `json:"archived"`
	AgentReady    bool        `json:"agent_ready"`
	Repository    string      `json:"repository"`
	Docs          string      `json:"docs"`
	URL           string      `json:"url"`
	MarkdownURL   string      `json:"markdown_url"`
	Skills        []Skill     `json:"skills"`

	// covering is set on a PHP package's page when the port's main package
	// is another one: it's the PHP package the listing is for.
	covering string
}

// IsCovering reports whether the port is listed for a PHP package other
// than its main one (the first in its ferry.json ports).
func (p Package) IsCovering() bool {
	return p.covering != ""
}

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Path        string `json:"path"`
	URL         string `json:"url"`
	Install     string `json:"install"`
}

// Parity is what a port's author declared in ferry.json.
type Parity struct {
	Level   string   `json:"level"`
	Label   string   `json:"label"`
	Missing []string `json:"missing"`
}

// Maintenance is Ferry's reading of the repository's activity.
type Maintenance struct {
	Status         string     `json:"status"`
	Label          string     `json:"label"`
	LastActivityAt *time.Time `json:"last_activity_at"`
}

// Original is the PHP package on Packagist.
type Original struct {
	Description *string `json:"description"`
	Repository  *string `json:"repository"`
	Downloads   int64   `json:"downloads"`
	Favers      int64   `json:"favers"`
	Abandoned   bool    `json:"abandoned"`
	Replacement *string `json:"replacement"`
	LaraPlugins string  `json:"laraplugins"`
}

// Ports is a PHP package's lineage.
type Ports struct {
	PhpPackage string    `json:"php_package"`
	Packagist  string    `json:"packagist"`
	URL        string    `json:"url"`
	Original   *Original `json:"original"`
	Go         []Package `json:"go"`
	Rust       []Package `json:"rust"`
	BuiltIn    BuiltIns  `json:"built_in"`
	Instead    Insteads  `json:"instead"`
	Status     string    `json:"status"`
	Requests   int64     `json:"port_requests"`
}

// BuiltIns are the framework features that do a PHP package's job, null
// where the package needs a port.
type BuiltIns struct {
	Go   *catalog.BuiltIn `json:"go"`
	Rust *catalog.BuiltIn `json:"rust"`
}

// Insteads are what Ferry recommends instead of a port in each language,
// null where it recommends nothing.
type Insteads struct {
	Go   *Instead `json:"go"`
	Rust *Instead `json:"rust"`
}

// Instead is a package that does the PHP package's job another way. Advice
// is "use_instead" in a language with no port, and "also_consider" beside
// the ports in a language that has some.
type Instead struct {
	Advice  string  `json:"advice"`
	Reason  string  `json:"reason"`
	Package Package `json:"package"`
}

func newInstead(pick *actions.Instead, ports []models.Package, base string) *Instead {
	if pick == nil {
		return nil
	}
	advice := "use_instead"
	if len(ports) > 0 {
		advice = "also_consider"
	}

	return &Instead{Advice: advice, Reason: pick.Reason, Package: NewPackage(pick.Package, base)}
}

type Category struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Packages int    `json:"packages"`
	URL      string `json:"url"`
}

// NewPackage describes a package. Skills appear when the query loaded them.
func NewPackage(p models.Package, base string) Package {
	doc := Package{
		Name:          p.RepoName,
		Owner:         p.RepoOwner,
		Kind:          string(p.Kind),
		Language:      string(p.Language),
		Framework:     p.LanguageName(),
		Module:        p.Module,
		Description:   p.Summary(),
		Install:       p.InstallCommand(),
		PortedFrom:    p.PortedFrom,
		Ports:         p.PortNames(),
		Origin:        "new",
		Official:      p.Official,
		OpenIssues:    p.OpenIssues,
		PushedAt:      p.PushedAt,
		Stars:         p.Stars,
		LatestVersion: p.LatestVersion,
		ReleasedAt:    p.ReleasedAt,
		License:       p.License,
		Archived:      p.Archived,
		AgentReady:    p.IsAgentReady(),
		Repository:    p.RepoURL(),
		Docs:          p.DocsURL(),
		URL:           base + p.Path(),
		MarkdownURL:   base + p.Path() + "?format=md",
		Skills:        []Skill{},
	}
	if doc.Kind == "" {
		doc.Kind = string(models.PackageKind)
	}
	if p.PortedFrom != nil {
		doc.Origin = "community_port"
		if p.Official {
			doc.Origin = "official_port"
		}
		php := base + p.PhpPath()
		doc.PhpURL = &php
	}
	if p.Covering != nil {
		doc.covering = *p.Covering
	}
	if level := p.ParityLevel(); level != "" || len(p.MissingList()) > 0 {
		doc.Parity = &Parity{Level: level, Label: p.ParityLabel(), Missing: p.MissingList()}
		if doc.Parity.Missing == nil {
			doc.Parity.Missing = []string{}
		}
	}
	m := p.Maintenance()
	doc.Maintenance = Maintenance{Status: m.Status, Label: m.Label, LastActivityAt: m.Since}
	if p.Category != nil {
		doc.Category = &p.Category.Name
	}
	for _, s := range p.Skills {
		doc.Skills = append(doc.Skills, Skill{
			Name:        s.Name,
			Description: s.Summary(),
			Path:        s.Path,
			URL:         p.SkillURL(s),
			Install:     p.SkillInstallCommand(s),
		})
	}

	return doc
}

func NewPackages(packages []models.Package, base string) []Package {
	docs := make([]Package, 0, len(packages))
	for _, p := range packages {
		docs = append(docs, NewPackage(p, base))
	}

	return docs
}

func NewPorts(ports actions.Ports, base string) Ports {
	doc := Ports{
		PhpPackage: ports.PhpPackage,
		Packagist:  "https://packagist.org/packages/" + ports.PhpPackage,
		URL:        base + "/php/" + ports.PhpPackage,
		Go:         NewPackages(ports.Go, base),
		Rust:       NewPackages(ports.Rust, base),
		BuiltIn:    BuiltIns{Go: ports.GoBuiltIn(), Rust: ports.RustBuiltIn()},
		Instead:    Insteads{Go: newInstead(ports.GoInstead, ports.Go, base), Rust: newInstead(ports.RustInstead, ports.Rust, base)},
		Status:     LineageStatus(len(ports.Go) > 0, len(ports.Rust) > 0),
		Requests:   ports.Requests,
	}
	if doc.Status == "not_ported" && (doc.BuiltIn.Go != nil || doc.BuiltIn.Rust != nil) {
		doc.Status = "built_in"
	}
	if o := ports.Original; o != nil {
		doc.Original = &Original{
			Description: o.Description,
			Repository:  o.Repository,
			Downloads:   o.Downloads,
			Favers:      o.Favers,
			Abandoned:   o.Abandoned,
			Replacement: o.Replacement,
			LaraPlugins: o.LaraPluginsURL(),
		}
	}

	return doc
}

func NewLineage(all []actions.Ports, base string) []Ports {
	docs := make([]Ports, 0, len(all))
	for _, p := range all {
		docs = append(docs, NewPorts(p, base))
	}

	return docs
}

// LineageStatus says which languages a PHP package has reached.
func LineageStatus(hasGo, hasRust bool) string {
	switch {
	case hasGo && hasRust:
		return "go_and_rust"
	case hasGo:
		return "go_only"
	case hasRust:
		return "rust_only"
	default:
		return "not_ported"
	}
}

// LineageMarkdown describes a PHP package and its ports for agents.
func LineageMarkdown(p Ports) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# %s in Laravel Go and Laravel Rust\n\n", p.PhpPackage)
	fmt.Fprintf(&b, "The PHP package [%s](%s) on Packagist.", p.PhpPackage, p.Packagist)
	if p.Original != nil {
		if p.Original.Description != nil && *p.Original.Description != "" {
			fmt.Fprintf(&b, " %s", oneLine(*p.Original.Description))
		}
		if p.Original.Abandoned {
			b.WriteString(" Abandoned on Packagist")
			if p.Original.Replacement != nil {
				fmt.Fprintf(&b, " in favour of %s", *p.Original.Replacement)
			}
			b.WriteString(".")
		}
	}
	b.WriteString("\n\n")

	section := func(framework string, ports []Package, builtIn *catalog.BuiltIn, instead *Instead) {
		fmt.Fprintf(&b, "## %s\n\n", framework)
		if builtIn != nil {
			fmt.Fprintf(&b, "Built into %s, so no port is needed: %s.\n\n", framework, builtInLine(*builtIn))
			if len(ports) == 0 {
				return
			}
		}
		if instead != nil && instead.Advice == "use_instead" {
			fmt.Fprintf(&b, "Use %s instead. %s\n\n```sh\n%s\n```\n\n", insteadName(instead), instead.Reason, instead.Package.Install)
			return
		}
		if len(ports) == 0 {
			fmt.Fprintf(&b, "No %s port is listed yet.\n\n", framework)
			return
		}
		if instead != nil {
			fmt.Fprintf(&b, "Also consider %s. %s Install: `%s`\n\n", insteadName(instead), instead.Reason, instead.Package.Install)
		}
		for _, port := range ports {
			fmt.Fprintf(&b, "### %s/%s\n\n", port.Owner, port.Name)
			writeLineage(&b, port)
			if port.LatestVersion != nil {
				fmt.Fprintf(&b, "- Latest version: %s\n", *port.LatestVersion)
			}
			fmt.Fprintf(&b, "- Details: %s\n\n", port.MarkdownURL)
			if port.Install != "" {
				fmt.Fprintf(&b, "```sh\n%s\n```\n\n", port.Install)
			}
		}
	}
	section("Laravel Go", p.Go, p.BuiltIn.Go, p.Instead.Go)
	section("Laravel Rust", p.Rust, p.BuiltIn.Rust, p.Instead.Rust)

	if p.Requests > 0 {
		fmt.Fprintf(&b, "%d developers have asked for a port on Ferry.\n", p.Requests)
	}

	return strings.TrimRight(b.String(), "\n") + "\n"
}

// insteadName links a recommended package's Markdown page.
func insteadName(i *Instead) string {
	return fmt.Sprintf("[%s/%s](%s)", i.Package.Owner, i.Package.Name, i.Package.MarkdownURL)
}

// builtInLine is a built-in feature as Markdown, without a full stop:
// "[Search](https://laravel.com/go/docs/search). Ships with ..."
func builtInLine(f catalog.BuiltIn) string {
	line := fmt.Sprintf("[%s](%s)", f.Feature, f.Docs)
	if f.Note != "" {
		line += ". " + strings.TrimSuffix(f.Note, ".")
	}

	return line
}

func writeLineage(b *strings.Builder, p Package) {
	fmt.Fprintf(b, "- Origin: %s\n", OriginLabel(p))
	if p.covering != "" {
		fmt.Fprintf(b, "- Parity: declared for %s only\n", *p.PortedFrom)
	}
	if len(p.Ports) > 1 {
		fmt.Fprintf(b, "- Ports: %s (the first is its main package)\n", strings.Join(p.Ports, ", "))
	}
	if p.Parity != nil {
		fmt.Fprintf(b, "- Parity with the PHP package: %s (declared by the author)\n", p.Parity.Label)
		for _, m := range p.Parity.Missing {
			fmt.Fprintf(b, "  - Missing: %s\n", m)
		}
	}
	fmt.Fprintf(b, "- Maintenance: %s", p.Maintenance.Label)
	if p.Maintenance.LastActivityAt != nil {
		fmt.Fprintf(b, ", last activity %s", p.Maintenance.LastActivityAt.Format("2006-01-02"))
	}
	b.WriteString("\n")
}

// OriginLabel says whether a package is an official port, a community port
// or built new. A port listed for a package other than its main one names
// its main package.
func OriginLabel(p Package) string {
	if p.covering != "" {
		if p.Official {
			return fmt.Sprintf("Official port of %s, published by its maintainers; its main package is %s", p.covering, *p.PortedFrom)
		}
		return fmt.Sprintf("Community port of %s; its main package is %s", p.covering, *p.PortedFrom)
	}
	switch p.Origin {
	case "official_port":
		return "Official port, published by the maintainers of " + *p.PortedFrom
	case "community_port":
		return "Community port of " + *p.PortedFrom
	default:
		return "Built new for " + p.Framework
	}
}

func NewCategories(categories []models.Category, base string) []Category {
	docs := make([]Category, 0, len(categories))
	for _, c := range categories {
		docs = append(docs, Category{
			Slug:     c.Slug,
			Name:     c.Name,
			Packages: c.PackagesCount,
			URL:      base + "/packages?category=" + c.Slug,
		})
	}

	return docs
}

// Markdown describes a package for agents to read.
func Markdown(p Package, siblings []Package) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# %s\n\n", p.Name)
	kind := "package"
	if p.Kind == string(models.SkillKind) {
		kind = "agent skill"
	}
	fmt.Fprintf(&b, "A %s %s by %s.", p.Framework, kind, p.Owner)
	if p.Description != "" {
		fmt.Fprintf(&b, " %s", strings.TrimSpace(p.Description))
	}
	b.WriteString("\n\n")

	if p.Install != "" {
		fmt.Fprintf(&b, "## Install\n\n```sh\n%s\n```\n\n", p.Install)
	}
	if p.Language == "go" && p.Kind != string(models.SkillKind) {
		b.WriteString("If the module is a Laravel package, add it to `Packages` in `bootstrap/app.go` as its README shows.\n\n")
	}

	b.WriteString("## Details\n\n")
	fmt.Fprintf(&b, "- %s: `%s`\n", identifierLabel(p), p.Module)
	if p.LatestVersion != nil {
		fmt.Fprintf(&b, "- Latest version: %s", *p.LatestVersion)
		if p.ReleasedAt != nil && !p.ReleasedAt.IsZero() {
			fmt.Fprintf(&b, " (%s)", p.ReleasedAt.Format("2006-01-02"))
		}
		b.WriteString("\n")
	}
	writeLineage(&b, p)
	if p.PhpURL != nil {
		fmt.Fprintf(&b, "- The PHP original and every port of it: %s?format=md\n", *p.PhpURL)
	}
	if p.Category != nil {
		fmt.Fprintf(&b, "- Category: %s\n", *p.Category)
	}
	fmt.Fprintf(&b, "- GitHub stars: %d\n", p.Stars)
	if p.License != nil {
		fmt.Fprintf(&b, "- License: %s\n", *p.License)
	}
	if p.Archived {
		b.WriteString("- Archived: the repository is read-only and no longer maintained\n")
	}
	fmt.Fprintf(&b, "- Repository: %s\n", p.Repository)
	if p.Docs != p.Repository {
		fmt.Fprintf(&b, "- Documentation: %s\n", p.Docs)
	}
	fmt.Fprintf(&b, "- Ferry page: %s\n", p.URL)

	if len(siblings) > 0 {
		b.WriteString("\n## Other languages\n\n")
		for _, s := range siblings {
			fmt.Fprintf(&b, "- [%s/%s](%s) for %s: `%s`\n", s.Owner, s.Name, s.MarkdownURL, s.Framework, s.Install)
		}
	}

	if len(p.Skills) > 0 {
		b.WriteString("\n## Agent skills\n\n")
		for _, s := range p.Skills {
			fmt.Fprintf(&b, "### %s\n\n", s.Name)
			if s.Description != "" {
				fmt.Fprintf(&b, "%s\n\n", s.Description)
			}
			fmt.Fprintf(&b, "Source: %s\n\n```sh\n%s\n```\n\n", s.URL, s.Install)
		}
	}

	return strings.TrimRight(b.String(), "\n") + "\n"
}

// Summary is one line per package, for search results and llms.txt.
func Summary(p Package) string {
	line := fmt.Sprintf("[%s/%s](%s) (%s", p.Owner, p.Name, p.MarkdownURL, p.Framework)
	if p.Kind == string(models.SkillKind) {
		line += " skill"
	}
	line += ")"
	if p.Description != "" {
		line += ": " + oneLine(p.Description)
	}
	switch p.Origin {
	case "official_port":
		line += " Official port of " + *p.PortedFrom + "."
	case "community_port":
		line += " Community port of " + *p.PortedFrom + "."
	}
	if len(p.Ports) > 1 {
		line += " Also ports " + strings.Join(p.Ports[1:], ", ") + "."
	}
	if p.Install != "" && p.Kind != string(models.SkillKind) {
		line += " Install: `" + p.Install + "`"
	}

	return line
}

func identifierLabel(p Package) string {
	switch {
	case p.Kind == string(models.SkillKind):
		return "Repository"
	case p.Language == "rust":
		return "Crate"
	default:
		return "Module"
	}
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:199]) + "…"
	}
	if s != "" && !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "…") {
		s += "."
	}

	return s
}
