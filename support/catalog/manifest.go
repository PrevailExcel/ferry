// Package catalog holds Ferry's rules for recognising Laravel Go and Laravel
// Rust packages. It uses only the standard library so the rules can be tested
// without a database or the network.
package catalog

import (
	"bufio"
	"strings"
)

type Language string

const (
	Go   Language = "go"
	Rust Language = "rust"
)

// The dependency each language's packages must declare to be listed.
const (
	GoFramework   = "go.laravel.com"
	RustFramework = "laravel-rust"
)

// Manifest is what Ferry reads from a repository's go.mod or Cargo.toml.
type Manifest struct {
	Language Language
	Module   string
}

// ParseGoMod reads a go.mod and returns the module it declares when the
// module requires Laravel Go. Applications are skipped: Laravel Go names
// every application's module "app".
func ParseGoMod(contents string) (Manifest, bool) {
	var module string
	requiresLaravel := false

	scanner := bufio.NewScanner(strings.NewReader(contents))
	for scanner.Scan() {
		line := strings.TrimSpace(stripComment(scanner.Text(), "//"))
		if line == "" {
			continue
		}

		if rest, ok := strings.CutPrefix(line, "module "); ok {
			module = strings.Trim(strings.TrimSpace(rest), `"`)
			continue
		}

		fields := strings.Fields(strings.TrimPrefix(line, "require "))
		if len(fields) > 0 && fields[0] == GoFramework {
			requiresLaravel = true
		}
	}

	if module == "" || module == "app" || module == GoFramework || strings.HasPrefix(module, GoFramework+"/") {
		return Manifest{}, false
	}
	if !requiresLaravel {
		return Manifest{}, false
	}

	return Manifest{Language: Go, Module: module}, true
}

// ParseCargoToml reads a Cargo.toml and returns the crate it declares when the
// crate depends on Laravel Rust. Unpublished crates (publish = false) are
// applications, so they're skipped.
func ParseCargoToml(contents string) (Manifest, bool) {
	var name, section string
	published := true
	requiresLaravel := false

	scanner := bufio.NewScanner(strings.NewReader(contents))
	for scanner.Scan() {
		line := strings.TrimSpace(stripComment(scanner.Text(), "#"))
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "[") {
			section = strings.Trim(line, "[] ")
			if isDependencySection(section) && strings.HasSuffix(section, "."+RustFramework) {
				requiresLaravel = true
			}
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		switch {
		case section == "package" && key == "name":
			name = strings.Trim(value, `"'`)
		case section == "package" && key == "publish" && value == "false":
			published = false
		case isDependencySection(section) && (key == RustFramework || strings.HasPrefix(key, RustFramework+".")):
			requiresLaravel = true
		// A renamed dependency: laravel = { package = "laravel-rust", ... }
		case isDependencySection(section) && renamesTo(value, RustFramework):
			requiresLaravel = true
		// The same rename as its own table: [dependencies.laravel] package = "laravel-rust"
		case isDependencySection(section) && strings.Contains(section, ".") && key == "package" && strings.Trim(value, `"'`) == RustFramework:
			requiresLaravel = true
		}
	}

	if name == "" || !published || !requiresLaravel || name == RustFramework {
		return Manifest{}, false
	}

	return Manifest{Language: Rust, Module: name}, true
}

func isDependencySection(section string) bool {
	return section == "dependencies" || strings.HasPrefix(section, "dependencies.") ||
		strings.HasSuffix(section, ".dependencies")
}

func stripComment(line, marker string) string {
	if i := strings.Index(line, marker); i >= 0 && !strings.Contains(line[:i], `"`) {
		return line[:i]
	}

	return line
}

// InstallCommand is the one line a developer runs to add the package.
func InstallCommand(language Language, module string) string {
	if language == Rust {
		return "cargo add " + module
	}

	return "go get " + module
}

// EscapeModulePath escapes a Go module path for the module proxy, which
// writes each upper-case letter as "!" and its lower-case form...
func EscapeModulePath(path string) string {
	var b strings.Builder
	for _, r := range path {
		if r >= 'A' && r <= 'Z' {
			b.WriteByte('!')
			b.WriteRune(r + ('a' - 'A'))
			continue
		}
		b.WriteRune(r)
	}

	return b.String()
}

// renamesTo reports whether an inline dependency table names crate as its
// package, as in { package = "laravel-rust", version = "0.2" }.
func renamesTo(value, crate string) bool {
	if !strings.HasPrefix(value, "{") {
		return false
	}
	for _, field := range strings.Split(strings.Trim(value, "{} "), ",") {
		key, val, ok := strings.Cut(field, "=")
		if ok && strings.TrimSpace(key) == "package" && strings.Trim(strings.TrimSpace(val), `"'`) == crate {
			return true
		}
	}

	return false
}
