package packages

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/head"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/home"
	"app/models"
	"app/present"
	"app/support/catalog"
)

// Hub is what a browse page adds when it's one of the pages search engines
// should rank: a language (/go), a category in a language (/rust/payments),
// or a language's agent skills (/go/skills). These are the lists people
// search for by name, such as "laravel rust packages" or "laravel go mcp".
type Hub struct {
	Heading string
	Intro   string
	Answers []present.Answer
	Links   []HubLink
	Other   HubLink
}

// HubLink is one link from a hub to a neighbouring hub.
type HubLink struct {
	Name   string
	Href   string
	Count  int
	Active bool
}

// skillsSlug is the path segment for a language's agent skills. No category
// uses it.
const skillsSlug = "skills"

// HubPath is the hub that shows exactly what these filters show, or "" when
// they're a search or a combination no hub covers. Browse redirects to it, so
// each list has one address for search engines to rank.
func HubPath(f Filters) string {
	if f.Q != "" || f.Origin != "" || f.Agent != "" || (f.Sort != "" && f.Sort != "stars") {
		return ""
	}
	if f.Language != string(catalog.Go) && f.Language != string(catalog.Rust) {
		return ""
	}

	switch {
	case f.Kind == "" && f.Category == "":
		return "/" + f.Language
	case f.Kind == "":
		if _, ok := findCategory(f.Category); ok {
			return "/" + f.Language + "/" + f.Category
		}
	case f.Kind == "skill" && f.Category == "":
		return "/" + f.Language + "/" + skillsSlug
	}

	return ""
}

// Language answers /go and /rust.
func Language(language catalog.Language) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		return showHub(r, Filters{Language: string(language), Sort: "stars"})
	}
}

// LanguageSection answers /go/{category} and /rust/{category}, and
// /go/skills and /rust/skills.
func LanguageSection(language catalog.Language) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		filters := Filters{Language: string(language), Sort: "stars"}
		slug := r.PathValue("category")
		if slug == skillsSlug {
			filters.Kind = "skill"
		} else if _, ok := findCategory(slug); ok {
			filters.Category = slug
		} else {
			return web.Abort(http.StatusNotFound)
		}

		return showHub(r, filters)
	}
}

func showHub(r *web.Request, f Filters) *web.Response {
	query := actions.PackageQuery{Language: f.Language, Category: f.Category, Kind: f.Kind, Sort: f.Sort}

	packages, err := actions.SearchPackages(query).With("category").WithCount("skills").Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	total, err := actions.SearchPackages(query).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	top, err := actions.SearchPackages(query).Limit(10).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	ported, err := actions.SearchPackages(actions.PackageQuery{Language: f.Language, Category: f.Category, Kind: f.Kind, Origin: "ported"}).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	languageTotal, err := actions.SearchPackages(actions.PackageQuery{Language: f.Language}).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	skills, err := actions.SearchPackages(actions.PackageQuery{Language: f.Language, Kind: "skill"}).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	categories, err := home.ListedCategoriesIn(r, f.Language)
	if err != nil {
		return web.Fail(err)
	}
	requests, err := actions.MostRequestedPorts(r, 5)
	if err != nil {
		return web.Fail(err)
	}

	name := languageName(f.Language)
	stats := hubStats{Total: total, Ported: ported, Top: top}
	base := present.Base(r)

	var (
		hub         Hub
		title       string
		description string
		trail       = []present.Crumb{{Name: name, Path: "/" + f.Language}}
		path        = "/" + f.Language
	)

	switch {
	case f.Kind == "skill":
		path += "/" + skillsSlug
		trail = append(trail, present.Crumb{Name: "Agent skills", Path: path})
		hub.Heading = "Agent skills for " + name
		title = name + " agent skills for coding agents"
		description = fmt.Sprintf("%s for %s: SKILL.md folders that teach Claude Code, Codex and other coding agents to build with %s and its packages.", count(total, "collection of agent skills", "collections of agent skills"), name, name)
		hub.Intro = skillsIntro(name, total)
		hub.Answers = skillsAnswers(name, stats)

	case f.Category != "":
		category, _ := findCategory(f.Category)
		lead := leadFor(category)
		path += "/" + category.Slug
		trail = append(trail, present.Crumb{Name: category.Name, Path: path})
		hub.Heading = lead.Noun + " packages for " + name
		title = hub.Heading
		description = fmt.Sprintf("%d %s packages for %s, with install commands, port status and maintenance: ports of the Laravel PHP packages you know, and packages built new.", total, name, lead.Blurb)
		hub.Intro = categoryIntro(name, lead, stats)
		hub.Answers = categoryAnswers(name, lead, stats)

	default:
		hub.Heading = name + " packages"
		title = name + " packages and agent skills"
		description = fmt.Sprintf("Browse %d %s packages and agent skills: %s ports of the Laravel PHP packages you already use, packages built new for %s, and skills for coding agents.", total, name, shortLanguage(f.Language), name)
		hub.Intro = languageIntro(name, stats, skills)
		hub.Answers = languageAnswers(name, f.Language, stats, base)
	}

	// Neighbouring hubs: the whole language, its skills, and its categories.
	if f.Category != "" || f.Kind != "" {
		hub.Links = append(hub.Links, HubLink{Name: "All " + name + " packages", Href: "/" + f.Language, Count: languageTotal})
	}
	if skills > 0 {
		hub.Links = append(hub.Links, HubLink{Name: "Agent skills", Href: "/" + f.Language + "/" + skillsSlug, Count: skills, Active: f.Kind == "skill"})
	}
	for _, c := range categories {
		hub.Links = append(hub.Links, HubLink{Name: c.Name, Href: "/" + f.Language + "/" + c.Slug, Count: c.PackagesCount, Active: c.Slug == f.Category})
	}

	other := otherLanguage(f.Language)
	hub.Other = HubLink{Name: languageName(other), Href: "/" + other + strings.TrimPrefix(path, "/"+f.Language)}

	page := IndexPage{
		Filters:    f,
		Packages:   packages.Appends(url.Values{}),
		Categories: categories,
		Requests:   requests,
		Hub:        &hub,
	}
	if f.Category != "" {
		category, _ := findCategory(f.Category)
		page.CategoryName = category.Name
	}

	// A category with nothing in this language yet is a dead end for
	// searchers: show it, but keep it out of the index.
	robots := ""
	if total == 0 {
		robots = "noindex, follow"
	}

	head.Merge(r, head.Head{
		Robots:      robots,
		Title:       title,
		Description: description,
		Canonical:   head.CurrentURL("page"),
		Schemas:     present.HubSchemas(base, trail, hub.Heading, top, hub.Answers),
	})

	return web.View("packages.index", page)
}

type hubStats struct {
	Total  int
	Ported int
	Top    []models.Package
}

func languageIntro(name string, s hubStats, skills int) string {
	text := fmt.Sprintf("Ferry lists %s for %s.", count(s.Total, "package", "packages"), name)
	if s.Ported > 0 {
		text += portedSentence(s.Ported)
	}
	if skills > 0 {
		text += fmt.Sprintf(" %s teach coding agents to build with them.", count(skills, "collection of agent skills", "collections of agent skills"))
	}

	return text + " Each page shows whether a port is official or community-built, how complete it is, and when it was last maintained."
}

func categoryIntro(name string, lead categoryLead, s hubStats) string {
	if s.Total == 0 {
		return fmt.Sprintf("Ferry doesn't list any %s packages for %s yet. Know one? Submit it, and it's listed within minutes.", name, lead.Blurb)
	}

	text := fmt.Sprintf("%s for %s, sorted by GitHub stars.", count(s.Total, name+" package", name+" packages"), lead.Blurb)
	if s.Ported > 0 {
		text += portedSentence(s.Ported)
	}

	return text
}

// portedSentence says how many of a list are ports, as a sentence that
// follows another.
func portedSentence(ported int) string {
	if ported == 1 {
		return " One of them is a port of a Laravel PHP package."
	}

	return fmt.Sprintf(" %d of them are ports of Laravel PHP packages.", ported)
}

func skillsIntro(name string, total int) string {
	if total == 0 {
		return fmt.Sprintf("Ferry doesn't list any agent skills for %s yet.", name)
	}

	return fmt.Sprintf("%s for %s. A skill is a folder with a SKILL.md file that teaches coding agents, such as Claude Code and Codex, how to work with a framework or package. Copy one into your app's .agents/skills folder.", count(total, "repository of agent skills", "repositories of agent skills"), name)
}

func languageAnswers(name, language string, s hubStats, base string) []present.Answer {
	manifest := "go.mod"
	if language == string(catalog.Rust) {
		manifest = "Cargo.toml"
	}

	var answers []present.Answer
	if s.Total > 0 {
		answer := fmt.Sprintf("Ferry lists %d.", s.Total)
		if best := topNames(s.Top, 3); best != "" {
			answer += " The most-starred are " + best + "."
		}
		if s.Ported > 0 {
			answer += portedSentence(s.Ported)
		}
		answers = append(answers, present.Answer{
			Question: "What packages are there for " + name + "?",
			Answer:   answer,
		})
	}

	return append(answers,
		present.Answer{
			Question: "How do I find the " + name + " version of a Laravel PHP package?",
			Answer:   "Search Ferry for the package's Composer name, such as spatie/laravel-permission, or open " + base + "/php/vendor/package. Ferry shows its Laravel Go and Laravel Rust ports side by side, or lets you request a port when there is none.",
		},
		present.Answer{
			Question: "How do I get my " + name + " package listed?",
			Answer:   "Submit its GitHub repository on Ferry. If its " + manifest + " depends on " + name + ", Ferry lists it within a few minutes.",
		},
	)
}

func categoryAnswers(name string, lead categoryLead, s hubStats) []present.Answer {
	if s.Total == 0 {
		return nil
	}

	answer := fmt.Sprintf("Ferry lists %d.", s.Total)
	if best := topNames(s.Top, 3); best != "" {
		answer += " By GitHub stars, the top ones are " + best + "."
	}

	return []present.Answer{
		{
			Question: "What are the best " + lowerFirst(lead.Noun) + " packages for " + name + "?",
			Answer:   answer,
		},
		{
			Question: "Is there a " + name + " version of my Laravel PHP " + lowerFirst(lead.Noun) + " package?",
			Answer:   "Search Ferry for its Composer name, such as vendor/package. Ferry shows its Laravel Go and Laravel Rust ports, official or community, or lets you request one.",
		},
	}
}

func skillsAnswers(name string, s hubStats) []present.Answer {
	answers := []present.Answer{{
		Question: "What are " + name + " agent skills?",
		Answer:   "Folders with a SKILL.md file that teach coding agents, such as Claude Code and Codex, how to work with " + name + " or one of its packages. " + fmt.Sprintf("Ferry lists %s.", count(s.Total, "repository of them", "repositories of them")),
	}}
	if s.Total > 0 {
		answers = append(answers, present.Answer{
			Question: "How do I install a " + name + " agent skill?",
			Answer:   "Copy the skill's folder into your app's .agents/skills folder. Each skill repository's page on Ferry has a copy command for every skill.",
		})
	}

	return answers
}

// topNames lists up to n packages as "a/b (12 stars), c/d (3 stars) and
// e/f (1 star)".
func topNames(packages []models.Package, n int) string {
	var names []string
	for _, p := range packages[:min(n, len(packages))] {
		names = append(names, fmt.Sprintf("%s/%s (%s)", p.RepoOwner, p.RepoName, count(int(p.Stars), "star", "stars")))
	}

	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	default:
		return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}

	return fmt.Sprintf("%d %s", n, many)
}

func languageName(language string) string {
	if language == string(catalog.Rust) {
		return "Laravel Rust"
	}

	return "Laravel Go"
}

func shortLanguage(language string) string {
	if language == string(catalog.Rust) {
		return "Rust"
	}

	return "Go"
}

func otherLanguage(language string) string {
	if language == string(catalog.Rust) {
		return string(catalog.Go)
	}

	return string(catalog.Rust)
}

func findCategory(slug string) (catalog.Category, bool) {
	if slug == catalog.Other.Slug {
		return catalog.Other, true
	}
	for _, c := range catalog.Categories {
		if c.Slug == slug {
			return c, true
		}
	}

	return catalog.Category{}, false
}

// categoryLead is how a hub names its category in a heading ("AI, LLM and
// MCP packages for Laravel Rust") and what it says the packages are for.
// Headings use the words people search with.
type categoryLead struct {
	Noun  string
	Blurb string
}

var categoryLeads = map[string]categoryLead{
	"payments":                {"Payment", "payment gateways such as Paystack and Stripe, billing and subscriptions"},
	"auth-and-permissions":    {"Auth and permission", "authentication, roles and permissions, OAuth and two-factor login"},
	"spam-protection":         {"Spam protection", "honeypots, CAPTCHA and Turnstile"},
	"security-and-privacy":    {"Security and privacy", "security headers, encryption, rate limiting and privacy compliance"},
	"multi-tenancy":           {"Multi-tenancy", "multi-tenant SaaS apps"},
	"database-and-models":     {"Database and model", "models, migrations, relationships, slugs, tags and audit logs"},
	"queues-and-jobs":         {"Queue, job and event", "queues, scheduling, events, broadcasting and websockets"},
	"caching-and-performance": {"Caching and performance", "caching, Redis and performance tuning"},
	"mail-and-notifications":  {"Mail and notification", "email, SMS, WhatsApp, Slack and push notifications"},
	"pdf-and-documents":       {"PDF and document", "PDFs, Excel and CSV exports, and QR codes"},
	"media-and-files":         {"Media and file", "uploads, images, video and file storage"},
	"ai-and-agents":           {"AI, LLM and MCP", "AI SDKs, LLM clients, embeddings, RAG and MCP servers"},
	"http-and-apis":           {"HTTP, API and webhook", "HTTP clients, REST and GraphQL APIs, webhooks and user agent detection"},
	"frontend-and-views":      {"Frontend and view", "templates, components, Inertia, Vue, React and Tailwind"},
	"content-and-seo":         {"Content and SEO", "SEO, sitemaps, feeds, CMS and blogs"},
	"localization":            {"Localization", "translations, locales, time zones, countries and phone numbers"},
	"analytics":               {"Analytics and tracking", "analytics, visitor tracking and conversion pixels"},
	"monitoring-and-health":   {"Monitoring and health", "logging, health checks, metrics, backups and error tracking"},
	"validation":              {"Validation", "validation rules and sanitizers"},
	"admin-panels":            {"Admin panel", "admin panels, dashboards, CRUD and data tables"},
	"search":                  {"Search", "full-text search with Meilisearch, Algolia, Typesense and Elasticsearch"},
	"integrations":            {"Integration", "SDKs and clients for third-party services"},
	"deployment-and-servers":  {"Deployment and server", "deployment, Docker, tunnels and desktop apps"},
	"starter-kits":            {"Starter kit", "starter kits and app skeletons"},
	"developer-tools":         {"Developer tool", "debugging, testing, code generation and IDE helpers"},
}

// lowerFirst lowercases a heading's first word for use mid-sentence, unless
// it's an acronym such as AI or PDF.
func lowerFirst(s string) string {
	first, rest, _ := strings.Cut(s, " ")
	if strings.ToUpper(first) == first {
		return s
	}
	if rest == "" {
		return strings.ToLower(first)
	}

	return strings.ToLower(first) + " " + rest
}

func leadFor(c catalog.Category) categoryLead {
	if lead, ok := categoryLeads[c.Slug]; ok {
		return lead
	}

	return categoryLead{Noun: c.Name, Blurb: strings.ToLower(c.Name)}
}
