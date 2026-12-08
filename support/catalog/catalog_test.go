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
	}
	for _, tc := range cases {
		if got := Categorize(tc.name, tc.description, nil); got.Slug != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got.Slug, tc.want)
		}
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
