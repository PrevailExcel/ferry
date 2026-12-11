package catalog

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Repository names a GitHub repository by owner and name, lower-cased.
type Repository struct {
	Owner string
	Name  string
}

func (r Repository) FullName() string {
	return r.Owner + "/" + r.Name
}

func (r Repository) URL() string {
	return "https://github.com/" + r.FullName()
}

// IsFrameworkRepository reports whether a repository is Laravel Go or
// Laravel Rust itself, whose own crates and modules aren't packages.
func IsFrameworkRepository(repo Repository) bool {
	switch strings.ToLower(repo.FullName()) {
	case "laravel/rust-framework", "laravel/go-framework", "laravel/rust", "laravel/go":
		return true
	}

	return false
}

// ParseGitHubURL accepts a repository's web, git, or ssh URL, or a bare
// "owner/name", and returns the repository it names.
func ParseGitHubURL(raw string) (Repository, bool) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "git@github.com:")
	raw = strings.TrimPrefix(raw, "git+")

	path := raw
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || !strings.EqualFold(strings.TrimPrefix(u.Host, "www."), "github.com") {
			return Repository{}, false
		}
		path = u.Path
	} else if rest, ok := strings.CutPrefix(strings.ToLower(raw), "github.com/"); ok {
		path = rest
	}

	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 {
		return Repository{}, false
	}

	owner := strings.ToLower(parts[0])
	name := strings.ToLower(strings.TrimSuffix(parts[1], ".git"))
	if !githubName.MatchString(owner) || !githubName.MatchString(name) {
		return Repository{}, false
	}

	return Repository{Owner: owner, Name: name}, true
}

var githubName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}$`)

var (
	packagistLink = regexp.MustCompile(`(?i)packagist\.org/packages/([a-z0-9][a-z0-9_.-]*/[a-z0-9][a-z0-9_.-]*)`)
	portOfPhrase  = regexp.MustCompile(`(?i)\bport(?:ed)?\s+(?:of|from)\s+(?:the\s+)?(?:php\s+package\s+)?\[?` + "`?" + `([a-z0-9][a-z0-9_.-]*/[a-z0-9][a-z0-9_.-]*)`)
	// "port of [Laravel Sanctum](https://github.com/laravel/sanctum)"
	portOfLink = regexp.MustCompile(`(?i)\bport(?:ed)?\s+(?:of|from)\s+(?:the\s+)?\[[^\]\n]{1,80}\]\(https?://(?:www\.)?github\.com/([a-z0-9][a-z0-9_.-]*/[a-z0-9][a-z0-9_.-]*)`)
	githubLink = regexp.MustCompile(`(?i)github\.com/([a-z0-9][a-z0-9_.-]*/[a-z0-9][a-z0-9_.-]*)`)
)

// DetectPortedFrom finds the PHP package a repository says it ports, from a
// Packagist link or a phrase like "port of spatie/laravel-permission" in its
// description or README. When the phrase links to GitHub rather than naming
// the package, the GitHub repository's name stands in for the package.
// Laravel's own packages are often called by their product name, so "port of
// Laravel Sanctum" counts too.
func DetectPortedFrom(self Repository, texts ...string) string {
	for _, text := range texts {
		if m := packagistLink.FindStringSubmatch(text); m != nil && !isSelf(self, m[1]) {
			return strings.ToLower(m[1])
		}
	}

	for _, text := range texts {
		m := portOfPhrase.FindStringSubmatchIndex(text)
		if m == nil {
			continue
		}

		name := text[m[2]:m[3]]
		if strings.EqualFold(name, "github.com") || strings.HasPrefix(strings.ToLower(name), "github.com/") {
			if link := githubLink.FindStringSubmatch(text[m[0]:]); link != nil {
				name = link[1]
			}
		}
		name = strings.TrimSuffix(strings.TrimRight(name, ".,)`]"), ".git")
		if !isSelf(self, name) {
			return composerNameOf(name)
		}
	}

	for _, text := range texts {
		if m := portOfLink.FindStringSubmatch(text); m != nil && !isSelf(self, m[1]) {
			return composerNameOf(strings.TrimSuffix(m[1], ".git"))
		}
	}

	for _, text := range texts {
		for _, phrase := range firstPartyPhrases {
			if m := phrase.FindStringSubmatch(text); m != nil {
				return "laravel/" + strings.ToLower(m[1])
			}
		}
	}

	return ""
}

// renamedOnPackagist are popular PHP packages whose GitHub repository and
// Composer name differ.
var renamedOnPackagist = map[string]string{
	"archtechx/tenancy":                "stancl/tenancy",
	"filamentphp/filament":             "filament/filament",
	"spartnernl/laravel-excel":         "maatwebsite/excel",
	"thephpleague/flysystem-aws-s3-v3": "league/flysystem-aws-s3-v3",
}

// composerNameOf turns a GitHub repository's name into its Composer name.
func composerNameOf(repository string) string {
	name := strings.ToLower(repository)
	if composer, ok := renamedOnPackagist[name]; ok {
		return composer
	}

	return name
}

func isSelf(self Repository, name string) bool {
	return strings.EqualFold(strings.TrimSuffix(name, ".git"), self.FullName())
}

// Category is one of Ferry's fixed categories.
type Category struct {
	Slug     string
	Name     string
	Keywords []string
}

// Categories lists the categories in the order the site shows them.
//
// A keyword matches a whole word, or its plural ("role" matches "roles").
// A keyword ending in "*" matches any word starting with it ("upload*"
// matches "uploads" and "uploading"). A keyword with a space matches that
// phrase.
var Categories = []Category{
	{"payments", "Payments", []string{
		"payment*", "paystack", "flutterwave", "stripe", "paddle", "billing", "checkout", "invoic*", "cashier",
		"paypal", "razorpay", "mollie", "lemonsqueezy", "subscription*", "vat", "tax", "currenc*", "money",
		"wallet*", "cart", "ecommerce", "refund*", "monnify", "korapay", "squad",
	}},
	{"auth-and-permissions", "Auth and permissions", []string{
		"permission*", "role", "auth", "authentication", "authenticat*", "authoriz*", "oauth*", "socialite",
		"jwt", "2fa", "totp", "otp", "passkey*", "webauthn", "sanctum", "passport", "login", "logout",
		"impersonat*", "acl", "password*", "sso", "saml", "fortify", "breeze", "jetstream", "ban", "verification",
	}},
	{"spam-protection", "Spam protection", []string{
		"honeypot", "spam", "captcha", "turnstile", "recaptcha", "hcaptcha",
	}},
	{"security-and-privacy", "Security and privacy", []string{
		"security", "csp", "privacy", "gdpr", "ccpa", "consent", "cookie*", "encrypt*", "firewall", "cors",
		"throttl*", "ratelimit*", "rate limit*", "sanitiz*", "xss", "fingerprint*", "vulnerab*", "secret*",
	}},
	{"multi-tenancy", "Multi-tenancy", []string{
		"tenan*", "multitenan*", "saas",
	}},
	{"database-and-models", "Database and models", []string{
		"eloquent", "orm", "model", "migration*", "database", "db", "sql", "postgres*", "mysql", "sqlite",
		"mongodb", "query", "querybuilder", "paginat*", "cast", "relation*", "relationship*", "schema",
		"seeder*", "hierarch*", "nested", "closure", "cte", "compoships", "slug*", "sluggable", "uuid", "ulid",
		"softdelete*", "tag", "tagging", "taggable", "sortable", "dto", "data object*", "enum", "audit*",
		"versioning", "revision*", "activitylog",
	}},
	{"queues-and-jobs", "Queues, jobs and events", []string{
		"queue*", "job", "schedul*", "cron", "horizon", "worker*", "batch*", "event*", "broadcast*",
		"websocket*", "reverb", "pusher", "realtime", "pubsub", "listener*",
	}},
	{"caching-and-performance", "Caching and performance", []string{
		"cache*", "caching", "redis", "memcache*", "octane", "performance", "optimi*", "lazy", "compression",
	}},
	{"mail-and-notifications", "Mail and notifications", []string{
		"mail", "mailer", "email*", "notification*", "notif*", "sms", "whatsapp", "slack", "telegram",
		"discord", "push", "fcm", "twilio", "newsletter*", "mailchimp", "postmark", "resend", "ses", "termii",
	}},
	{"pdf-and-documents", "PDF and documents", []string{
		"pdf", "document*", "excel", "csv", "docx", "spreadsheet*", "xlsx", "xls", "export*", "qr", "qrcode",
		"barcode*", "invoice pdf", "word", "markdown",
	}},
	{"media-and-files", "Media and files", []string{
		"media", "medialibrary", "upload*", "image*", "storage", "s3", "filesystem", "file", "fileable",
		"video*", "audio", "thumbnail*", "avatar*", "attachment*", "gallery", "cdn", "glide", "imagick", "svg",
	}},
	{"ai-and-agents", "AI and LLMs", []string{
		"ai", "llm*", "openai", "anthropic", "claude", "gpt", "chatgpt", "gemini", "ollama", "mistral",
		"embedding*", "rag", "prism", "mcp", "chatbot*", "copilot", "vector*",
	}},
	{"http-and-apis", "HTTP, APIs and webhooks", []string{
		"webhook*", "graphql", "rest", "openapi", "swagger", "http", "route", "routing", "ziggy", "json",
		"jsonapi", "api resource*", "transformer*", "fractal", "grpc", "rpc", "proxy", "middleware",
		"redirect*", "url", "urls", "signed url*", "user agent*", "useragent", "browser*", "device*", "ip",
	}},
	{"frontend-and-views", "Frontend and views", []string{
		"inertia*", "livewire", "blade", "vue", "react", "svelte", "view", "template*", "component*", "ui",
		"icon*", "tailwind*", "shadcn", "minijinja", "jinja", "htmx", "alpine", "vite", "asset*", "modal*",
		"breadcrumb*", "frontend", "css", "javascript", "typescript", "form", "forms", "datepicker",
	}},
	{"content-and-seo", "Content and SEO", []string{
		"seo", "sitemap*", "feed", "rss", "atom", "cms", "blog*", "comment*", "post", "page", "pages",
		"opengraph", "og", "meta tag*", "schema org", "jsonld", "json ld", "robots", "menu*", "wiki",
	}},
	{"localization", "Localization", []string{
		"translat*", "locali*", "i18n", "l10n", "language*", "locale*", "timezone*", "holiday*", "countr*",
		"postal", "postcode*", "address*", "phone", "province*", "geo*", "codicefiscale", "cpf", "cnpj",
	}},
	{"analytics", "Analytics and tracking", []string{
		"analytic*", "tracking", "tracker", "visit*", "visitor*", "pageview*", "trend*", "stats", "statistic*",
		"posthog", "plausible", "matomo", "umami", "mixpanel", "conversion*", "pixel",
	}},
	{"monitoring-and-health", "Monitoring and health", []string{
		"health", "healthcheck*", "monitor*", "logging", "logger", "logs", "log", "metric*", "tracing",
		"telemetry", "opentelemetry", "otel", "observab*", "telescope", "pulse", "backup*", "error*",
		"exception*", "sentry", "bugsnag", "uptime", "alert*",
	}},
	{"validation", "Validation and rules", []string{
		"validat*", "validator*", "rule", "sanitizer", "iban", "vat number*",
	}},
	{"admin-panels", "Admin panels", []string{
		"admin", "dashboard*", "panel*", "crud", "backoffice", "filament", "nova", "datatable*",
		"backpack", "orchid",
	}},
	{"search", "Search", []string{
		"search*", "meilisearch", "algolia", "typesense", "elastic*", "scout", "fulltext", "fuzzy",
	}},
	{"integrations", "Third-party integrations", []string{
		"sdk", "api client*", "client for", "integration*", "google", "aws", "cloudflare", "shipping", "shipment*", "courier*", "kargo", "github", "gitlab",
		"shopify", "woocommerce", "hubspot", "salesforce", "zapier", "webflow", "notion", "airtable",
		"trustpilot", "tiktok", "facebook", "instagram", "twitter", "linkedin", "youtube", "spotify",
		"ahrefs", "zoom", "calendly", "dropbox", "firebase", "supabase", "affiliate*", "crm",
	}},
	{"deployment-and-servers", "Deployment and servers", []string{
		"deploy*", "docker*", "caddy", "nginx", "kubernetes", "k8s", "sst", "serverless", "lambda", "tunnel*",
		"cloudflared", "forge", "vapor", "hosting", "server", "servers", "desktop", "tauri", "electron",
		"systemd", "ci", "github actions",
	}},
	{"starter-kits", "Starter kits", []string{
		"starter*", "kit", "full stack", "boilerplate*", "skeleton", "scaffold*", "starterkit*",
	}},
	{"developer-tools", "Developer tools", []string{
		"debug*", "debugbar", "test", "tests", "testing", "pest", "phpunit", "mock*", "fake*", "faker",
		"factory", "factories", "ide", "generator*", "codegen", "lint*", "devtool*", "tooling", "cli",
		"artisan", "console", "repl", "tinker", "stub*", "profiler", "profiling", "benchmark*", "refactor*", "porting",
		"migrate", "rewrite*", "static analysis", "analyzer*", "formatter*", "dump",
	}},
}

// Other is where packages go when no category matches.
var Other = Category{Slug: "other", Name: "Other"}

// Categorize picks the category whose keywords the package mentions most.
// A match in the package's name counts three times, in its topics twice,
// and in its description once; ties go to the category listed first.
func Categorize(name, description string, topics []string) Category {
	sources := []struct {
		text   string
		weight int
	}{
		{name, 3},
		{strings.Join(topics, " "), 2},
		{description, 1},
	}

	best, bestScore := Other, 0
	for _, category := range Categories {
		score := 0
		for _, source := range sources {
			words := tokenize(source.text)
			if len(words) == 0 {
				continue
			}
			for _, keyword := range category.Keywords {
				if keywordMatches(keyword, words) {
					score += source.weight
				}
			}
		}
		if score > bestScore {
			best, bestScore = category, score
		}
	}

	return best
}

// ignoredWords appear in almost every listing, so they say nothing about
// what a package does.
var ignoredWords = map[string]bool{
	"laravel": true, "go": true, "golang": true, "rust": true, "rs": true, "php": true, "package": true,
	"packages": true, "port": true, "ported": true, "crate": true, "module": true, "library": true,
	"for": true, "the": true, "and": true, "a": true, "an": true, "of": true, "with": true, "in": true,
	"to": true, "your": true, "app": true, "apps": true, "application": true,
}

func tokenize(text string) []string {
	text = strings.ToLower(text)
	words := strings.FieldsFunc(text, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})

	kept := words[:0]
	for _, w := range words {
		if !ignoredWords[w] {
			kept = append(kept, w)
		}
	}

	return kept
}

func keywordMatches(keyword string, words []string) bool {
	if strings.Contains(keyword, " ") {
		phrase := tokenize(strings.TrimSuffix(keyword, "*"))
		prefix := strings.HasSuffix(keyword, "*")
		for i := 0; i+len(phrase) <= len(words); i++ {
			matched := true
			for j, part := range phrase {
				last := j == len(phrase)-1
				if words[i+j] != part && !(last && (prefix && strings.HasPrefix(words[i+j], part) || words[i+j] == part+"s")) {
					matched = false
					break
				}
			}
			if matched {
				return true
			}
		}
		return false
	}

	if stem, ok := strings.CutSuffix(keyword, "*"); ok {
		return slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, stem) })
	}

	return slices.ContainsFunc(words, func(w string) bool {
		return w == keyword || w == keyword+"s" || w == keyword+"es"
	})
}
