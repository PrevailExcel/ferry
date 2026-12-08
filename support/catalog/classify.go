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
	githubLink    = regexp.MustCompile(`(?i)github\.com/([a-z0-9][a-z0-9_.-]*/[a-z0-9][a-z0-9_.-]*)`)
)

// DetectPortedFrom finds the PHP package a repository says it ports, from a
// Packagist link or a phrase like "port of spatie/laravel-permission" in its
// description or README. When the phrase links to GitHub rather than naming
// the package, the GitHub repository's name stands in for the package.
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
			return strings.ToLower(name)
		}
	}

	return ""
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

// Categories lists the categories in the order the site shows them. A
// package goes in the first category whose keywords its name, description,
// or topics mention.
var Categories = []Category{
	{"payments", "Payments", []string{"payment", "paystack", "flutterwave", "stripe", "paddle", "billing", "checkout", "invoice", "cashier"}},
	{"auth-and-permissions", "Auth and permissions", []string{"permission", "role", "auth", "oauth", "socialite", "jwt", "2fa", "passkey", "sanctum"}},
	{"pdf-and-documents", "PDF and documents", []string{"pdf", "document", "excel", "csv", "docx", "spreadsheet"}},
	{"media-and-files", "Media and files", []string{"media", "upload", "image", "storage", "s3", "filesystem"}},
	{"mail-and-notifications", "Mail and notifications", []string{"mail", "email", "notification", "sms", "whatsapp", "slack", "push"}},
	{"monitoring-and-health", "Monitoring and health", []string{"health", "monitor", "log", "metric", "trace", "backup", "error"}},
	{"spam-protection", "Spam protection", []string{"honeypot", "spam", "captcha", "turnstile", "recaptcha"}},
	{"admin-panels", "Admin panels", []string{"admin", "dashboard", "panel", "crud", "backoffice"}},
	{"search", "Search", []string{"search", "meilisearch", "algolia", "typesense", "elastic"}},
	{"developer-tools", "Developer tools", []string{"debug", "test", "ide", "generator", "lint", "devtool", "tooling"}},
}

// Other is where packages go when no category matches.
var Other = Category{Slug: "other", Name: "Other"}

func Categorize(name, description string, topics []string) Category {
	haystack := strings.ToLower(name + " " + description + " " + strings.Join(topics, " "))
	words := strings.FieldsFunc(haystack, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})

	for _, category := range Categories {
		for _, keyword := range category.Keywords {
			if slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, keyword) }) {
				return category
			}
		}
	}

	return Other
}
