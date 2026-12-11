package catalog

import "testing"

func TestParseGoModFindsLaravelPackages(t *testing.T) {
	cases := []struct {
		name, gomod, module string
		ok                  bool
	}{
		{"single require", "module github.com/PrevailExcel/laravel-go-paystack\n\ngo 1.27\n\nrequire go.laravel.com v0.2.0\n", "github.com/PrevailExcel/laravel-go-paystack", true},
		{"require block", "module github.com/spatie/permission\n\nrequire (\n\tgo.laravel.com v0.2.0 // indirect\n\tgithub.com/x/y v1.0.0\n)\n", "github.com/spatie/permission", true},
		{"application", "module app\n\nrequire go.laravel.com v0.2.0\n", "", false},
		{"framework itself", "module go.laravel.com\n", "", false},
		{"not laravel", "module github.com/a/b\n\nrequire github.com/gin-gonic/gin v1.9.0\n", "", false},
		{"laravel only in a comment", "module github.com/a/b // go.laravel.com\n", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, ok := ParseGoMod(tc.gomod)
			if ok != tc.ok || m.Module != tc.module {
				t.Fatalf("got %+v %v, want %q %v", m, ok, tc.module, tc.ok)
			}
			if ok && m.Language != Go {
				t.Fatalf("language = %q", m.Language)
			}
		})
	}
}

func TestParseCargoTomlFindsLaravelCrates(t *testing.T) {
	cases := []struct {
		name, toml, crate string
		ok                bool
	}{
		{"plain dependency", "[package]\nname = \"laravel-pdf-rust\"\nversion = \"0.1.0\"\n\n[dependencies]\nlaravel-rust = \"0.2\"\n", "laravel-pdf-rust", true},
		{"table dependency", "[package]\nname = \"permission\"\n\n[dependencies]\nlaravel-rust = { version = \"0.2\", features = [\"redis\"] }\n", "permission", true},
		{"dotted section", "[package]\nname = \"honeypot\"\n\n[dependencies.laravel-rust]\nversion = \"0.2\"\n", "honeypot", true},
		{"workspace dependency", "[package]\nname = \"health\"\n\n[dependencies]\nlaravel-rust.workspace = true\n", "health", true},
		{"third-party crate named after the framework", "[package]\nname = \"laravel-rust-admin\"\n\n[dependencies]\nlaravel-rust = \"0.2\"\n", "laravel-rust-admin", true},
		{"renamed dependency", "[package]\nname = \"laravel-passkeys-rust\"\n\n[dependencies]\nlaravel = { package = \"laravel-rust\", version = \"0.2\", features = [\"database\"] }\n", "laravel-passkeys-rust", true},
		{"renamed dependency table", "[package]\nname = \"passkeys\"\n\n[dependencies.laravel]\npackage = \"laravel-rust\"\nversion = \"0.2\"\n", "passkeys", true},
		{"renamed dev dependency only", "[package]\nname = \"x\"\n\n[dev-dependencies]\nlaravel = { package = \"laravel-rust\", version = \"0.2\" }\n", "", false},
		{"unpublished app", "[package]\nname = \"laravel-rust-skeleton\"\npublish = false\n\n[dependencies]\nlaravel-rust = \"0.2\"\n", "", false},
		{"dev dependency only", "[package]\nname = \"x\"\n\n[dev-dependencies]\nlaravel-rust = \"0.2\"\n", "", false},
		{"not laravel", "[package]\nname = \"x\"\n\n[dependencies]\naxum = \"0.8\"\n", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, ok := ParseCargoToml(tc.toml)
			if ok != tc.ok || m.Module != tc.crate {
				t.Fatalf("got %+v %v, want %q %v", m, ok, tc.crate, tc.ok)
			}
		})
	}
}

func TestParseGitHubURL(t *testing.T) {
	want := Repository{Owner: "prevailexcel", Name: "laravel-go-paystack"}
	for _, raw := range []string{
		"https://github.com/PrevailExcel/laravel-go-paystack",
		"https://github.com/PrevailExcel/laravel-go-paystack/tree/main/client",
		"https://www.github.com/PrevailExcel/laravel-go-paystack.git",
		"git@github.com:PrevailExcel/laravel-go-paystack.git",
		"git+https://github.com/PrevailExcel/laravel-go-paystack",
		"github.com/PrevailExcel/laravel-go-paystack",
		"PrevailExcel/laravel-go-paystack",
	} {
		got, ok := ParseGitHubURL(raw)
		if !ok || got != want {
			t.Errorf("%q: got %+v %v", raw, got, ok)
		}
	}

	for _, raw := range []string{"", "https://gitlab.com/a/b", "https://github.com/onlyowner", "not a url at all"} {
		if _, ok := ParseGitHubURL(raw); ok {
			t.Errorf("%q should be rejected", raw)
		}
	}
}

func TestDetectPortedFrom(t *testing.T) {
	self := Repository{Owner: "prevailexcel", Name: "laravel-go-paystack"}
	cases := []struct{ name, text, want string }{
		{"packagist link", "See https://packagist.org/packages/unicodeveloper/laravel-paystack for the PHP version.", "unicodeveloper/laravel-paystack"},
		{"port of phrase", "It is a port of unicodeveloper/laravel-paystack to Laravel Go.", "unicodeveloper/laravel-paystack"},
		{"markdown link", "A port of [unicodeveloper/laravel-paystack](https://github.com/unicodeveloper/laravel-paystack).", "unicodeveloper/laravel-paystack"},
		{"github link", "Ported from github.com/spatie/laravel-permission.", "spatie/laravel-permission"},
		{"nothing", "Paystack payments for Laravel Go.", ""},
		{"only itself", "A port of prevailexcel/laravel-go-paystack.", ""},
		{"titled github link", "A community port of [Laravel Sanctum](https://github.com/laravel/sanctum) to [Laravel Go](https://laravel.com/go).", "laravel/sanctum"},
		{"titled third-party link", "Ported from [Laravel Excel](https://github.com/SpartnerNL/Laravel-Excel.git).", "maatwebsite/excel"},
		{"product name", "A port of Laravel Horizon.", "laravel/horizon"},
		{"product for a framework", "Laravel Sanctum for Laravel Go: personal access tokens", "laravel/sanctum"},
		{"a product it works with", "Works alongside Laravel Horizon in Laravel Go apps.", ""},
		{"titled link to itself", "A port of [this](https://github.com/prevailexcel/laravel-go-paystack).", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DetectPortedFrom(self, tc.text); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCategorize(t *testing.T) {
	cases := []struct{ name, description, want string }{
		{"laravel-go-paystack", "Paystack payments for Laravel Go", "payments"},
		{"permission", "Associate users with roles and permissions", "auth-and-permissions"},
		{"laravel-pdf-rust", "Create PDF files in Rust apps", "pdf-and-documents"},
		{"laravel-honeypot-rust", "Preventing spam submitted through forms", "spam-protection"},
		{"thing", "Does something unusual", "other"},

		// Listings that used to land in Other.
		{"laravel-csp-go", "Set content security policy headers in a Laravel Go app", "security-and-privacy"},
		{"laravel-feed-rust", "Easily generate RSS feeds in a Laravel Rust app", "content-and-seo"},
		{"laravel-analytics-go", "Retrieve data from Google Analytics", "analytics"},
		{"ziggy-go", "Use your Laravel Go named routes in JavaScript", "http-and-apis"},
		{"laravel-go-tenancy", "Multi-tenancy for Laravel Go", "multi-tenancy"},
		{"laravel-tenancy-rs", "Automatic multi-tenancy, a port of stancl/tenancy", "multi-tenancy"},
		{"laravel-go-zapier", "Zapier API client for Laravel Go", "integrations"},
		{"laravel-go-webflow", "Webflow Data API client", "integrations"},
		{"posthog-rs", "The official PostHog SDK for Rust", "analytics"},
		{"laravel-casts-rust", "Eloquent-style attribute casts", "database-and-models"},
		{"laravel-closure-table-rs", "Closure table hierarchies for models", "database-and-models"},
		{"laravel-fast-paginate-rs", "Fast deferred-join pagination", "database-and-models"},
		{"laravel-webhook-client-go", "Receive webhooks in Laravel Go apps", "http-and-apis"},
		{"laravel-webhook-server-go", "Send signed webhooks from a Laravel Go app", "http-and-apis"},
		{"laravel-go-blade", "Blade template support for Laravel Go", "frontend-and-views"},
		{"modal", "Open any route in a modal or slideover", "frontend-and-views"},
		{"livewire-rust", "Livewire 4 protocol as Rust components with Jinja views", "frontend-and-views"},
		{"laravel-go-auto-translate", "Free machine translation via MyMemory", "localization"},
		{"laravel-go-brazil-holidays", "Brazilian holidays and business-day math", "localization"},
		{"laravel-timezones-rs", "DST-aware timezone dropdowns and validation", "localization"},
		{"laravisit-rs", "Page view and visitor tracking, ranked by popularity", "analytics"},
		{"laravel-trend-go", "Generate trends for your models over time", "analytics"},
		{"laravel-rust-tauri", "Build native desktop apps with Laravel Rust and Tauri v2", "deployment-and-servers"},
		{"caddy-laravel", "Caddy handler for Laravel Go apps", "deployment-and-servers"},
		{"laravel-go-react-starter-kit", "Full-stack starter kit with Laravel Go, Inertia.js and React", "starter-kits"},
		{"otellix", "OpenTelemetry LLM cost tracking and budgets for Go", "ai-and-agents"},
		{"laravel-markdown-go", "A highly configurable markdown renderer", "pdf-and-documents"},
		{"laravel-codicefiscale-go", "Italian codice fiscale parsing and validation", "localization"},
		{"laravel-vat-rust", "VAT number validation, rates and decimal calculations", "payments"},
		{"laravel-comments-rs", "Threaded comments with moderation", "content-and-seo"},
		{"laravel-datatables-go", "Server-side processing for DataTables", "admin-panels"},
		{"laravel-typescript-transformer-rs", "TypeScript types from models and enums", "frontend-and-views"},

		// Words that only look like keywords.
		{"laravel-author-profiles", "Author profiles with a logo, an idea board and a testimonial block", "other"},
	}
	for _, tc := range cases {
		if got := Categorize(tc.name, tc.description, nil); got.Slug != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got.Slug, tc.want)
		}
	}
}

func TestEveryCategorySlugIsUnique(t *testing.T) {
	seen := map[string]bool{Other.Slug: true}
	for _, c := range Categories {
		if seen[c.Slug] {
			t.Errorf("%s appears twice", c.Slug)
		}
		seen[c.Slug] = true
	}
}

func TestEscapeModulePathAndInstall(t *testing.T) {
	if got := EscapeModulePath("github.com/PrevailExcel/laravel-go-paystack"); got != "github.com/!prevail!excel/laravel-go-paystack" {
		t.Fatalf("escaped = %q", got)
	}
	if got := InstallCommand(Rust, "laravel-pdf-rust"); got != "cargo add laravel-pdf-rust" {
		t.Fatalf("rust install = %q", got)
	}
	if got := InstallCommand(Go, "github.com/a/b"); got != "go get github.com/a/b" {
		t.Fatalf("go install = %q", got)
	}
}
func TestDetectPortedFromCargoDescription(t *testing.T) {
	cargo := `[package]
name = "laravel-passkeys-rust"
version = "0.4.0"
description = "Rust port of laravel/passkeys: same table, routes and JavaScript client"

[dependencies]
laravel-rust = { version = "0.2", features = ["database"] }
`
	repo, _ := ParseGitHubURL("mischasigtermans/laravel-passkeys-rust")
	if got := DetectPortedFrom(repo, "", cargo, ""); got != "laravel/passkeys" {
		t.Fatalf("got %q", got)
	}
}
