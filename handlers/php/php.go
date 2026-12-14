// Package php serves the lineage pages: a PHP package and its Go and Rust
// ports, side by side.
package php

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/head"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/agents"
	"app/present"
)

type ShowPage struct {
	Name    string
	Vendor  string
	Ports   actions.Ports
	Answers []present.Answer
}

// Show answers /php/{vendor}/{name}.
func Show(r *web.Request) *web.Response {
	name, ok := actions.NormalizeComposerName(r.PathValue("vendor") + "/" + r.PathValue("name"))
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if path := "/php/" + name; r.URL.Path != path {
		return web.Redirect(path).WithStatus(http.StatusMovedPermanently)
	}

	ports, err := actions.LoadLineage(r, name)
	if errors.Is(err, actions.ErrPhpPackageNotFound) {
		return web.Abortf(http.StatusNotFound, "Packagist doesn't list %s.", name)
	}
	if err != nil {
		return web.Fail(err)
	}

	if agents.WantsMarkdown(r) {
		return web.Text(present.LineageMarkdown(present.NewPorts(ports, present.Base(r)))).
			WithHeader("Content-Type", "text/markdown; charset=utf-8")
	}

	// Any Packagist name has a page, so an unported package nobody has asked
	// about stays out of search indexes until it has something to show.
	robots := ""
	if len(ports.Go)+len(ports.Rust) == 0 && ports.Requests == 0 && ports.GoBuiltIn() == nil && ports.RustBuiltIn() == nil {
		robots = "noindex, follow"
	}

	head.Merge(r, head.Head{
		Robots:      robots,
		Title:       name + " in Go and Rust: Laravel Go and Laravel Rust ports",
		Description: lineageDescription(ports),
		Links:       []head.Link{{Rel: "alternate", Type: "text/markdown", Href: "/php/" + name + "?format=md"}},
		Schemas:     present.LineageSchemas(ports, present.Base(r)),
	})

	vendor, _, _ := strings.Cut(name, "/")

	return web.View("php.show", ShowPage{Name: name, Vendor: vendor, Ports: ports, Answers: present.LineageAnswers(ports)}).WithHeader("Vary", "Accept")
}

func lineageDescription(p actions.Ports) string {
	switch {
	case p.GoBuiltIn() != nil && p.RustBuiltIn() != nil:
		return "Laravel Go and Laravel Rust do what " + p.PhpPackage + " does out of the box. See which feature replaces it."
	case len(p.Go) > 0 && len(p.Rust) > 0:
		return p.PhpPackage + " has ports for Laravel Go and Laravel Rust. Compare them, see which are official, and install one."
	case len(p.Go) > 0:
		return p.PhpPackage + " has a Laravel Go port. No Laravel Rust port is listed yet."
	case len(p.Rust) > 0:
		return p.PhpPackage + " has a Laravel Rust port. No Laravel Go port is listed yet."
	default:
		return "No Laravel Go or Laravel Rust port of " + p.PhpPackage + " is listed yet. Request one, or build it."
	}
}

type IndexPage struct {
	Ported  []actions.Ports
	Wanted  []actions.Ports
	Vendors []string
}

// Index answers /php: every PHP package with a port, then the ones people
// are waiting for.
func Index(r *web.Request) *web.Response {
	all, err := actions.AllLineage(r)
	if err != nil {
		return web.Fail(err)
	}

	page := IndexPage{Vendors: actions.PortedVendors(all)}
	for _, p := range all {
		switch {
		case len(p.Go) > 0 || len(p.Rust) > 0:
			page.Ported = append(page.Ported, p)
		case p.GoBuiltIn() != nil && p.RustBuiltIn() != nil:
			// Asked for before Ferry knew both frameworks have it built in.
		default:
			page.Wanted = append(page.Wanted, p)
		}
	}

	head.Merge(r, head.Head{
		Title:       "Laravel PHP packages and their Go and Rust ports",
		Description: "Every Laravel PHP package with a Go or Rust port, official or community, and the ports developers are waiting for.",
	})

	return web.View("php.index", page)
}

type VendorPage struct {
	Vendor  string
	Ported  []actions.Ports
	Wanted  []actions.Ports
	Answers []present.Answer
}

// Vendor answers /php/{vendor}: every package from one Composer vendor, such
// as spatie, with its Laravel Go and Laravel Rust ports. People search for a
// vendor and a language together ("spatie go", "spatie rust").
func Vendor(r *web.Request) *web.Response {
	name, ok := actions.NormalizeComposerName(r.PathValue("vendor") + "/package")
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	vendor, _, _ := strings.Cut(name, "/")
	if path := "/php/" + vendor; r.URL.Path != path {
		return web.Redirect(path).WithStatus(http.StatusMovedPermanently)
	}

	lineage, err := actions.VendorLineage(r, vendor)
	if err != nil {
		return web.Fail(err)
	}

	page := VendorPage{Vendor: vendor, Answers: present.VendorAnswers(vendor, lineage)}
	var goCount, rustCount int
	for _, p := range lineage {
		if len(p.Go)+len(p.Rust) > 0 {
			page.Ported = append(page.Ported, p)
		} else {
			page.Wanted = append(page.Wanted, p)
		}
		if len(p.Go) > 0 {
			goCount++
		}
		if len(p.Rust) > 0 {
			rustCount++
		}
	}

	// Any vendor name has a page, so one with no ports stays out of search
	// indexes until it has something to show.
	robots := ""
	if len(page.Ported) == 0 {
		robots = "noindex, follow"
	}

	head.Merge(r, head.Head{
		Robots:      robots,
		Title:       vendor + " packages in Go and Rust: Laravel Go and Laravel Rust ports",
		Description: vendorDescription(vendor, len(page.Ported), goCount, rustCount),
		Schemas:     present.VendorSchemas(vendor, lineage, present.Base(r)),
	})

	return web.View("php.vendor", page)
}

func vendorDescription(vendor string, ported, goCount, rustCount int) string {
	if ported == 0 {
		return "No Laravel Go or Laravel Rust port of a " + vendor + " package is listed yet. Request one, or build it."
	}

	return fmt.Sprintf("%s: %d with a Laravel Go port and %d with a Laravel Rust port. See which are official, how complete they are, and how to install them.",
		plural(ported, vendor+" package has a Go or Rust port", vendor+" packages have Go or Rust ports"), goCount, rustCount)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}

	return fmt.Sprintf("%d %s", n, many)
}
