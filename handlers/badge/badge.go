// Package badge serves the "Ferry" README badge for a listed package. Each
// badge is a link back to Ferry from the package's GitHub page.
package badge

import (
	"fmt"
	"html"
	"net/http"

	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support/catalog"
)

// Show answers /badge/{language}/{owner}/{name}.
func Show(r *web.Request) *web.Response {
	language := r.PathValue("language")
	if language != string(catalog.Go) && language != string(catalog.Rust) {
		return web.Abort(http.StatusNotFound)
	}

	pkg, err := actions.FindPackage(r, language, r.PathValue("owner"), r.PathValue("name"))
	if err != nil {
		return web.Fail(err)
	}

	color := "#0B6E8F"
	if !pkg.IsGo() {
		color = "#9A3412"
	}

	return web.Text(SVG("Ferry", Label(pkg), color)).
		WithHeader("Content-Type", "image/svg+xml; charset=utf-8").
		WithHeader("Cache-Control", "public, max-age=3600")
}

// Label says what the package is, in the fewest words.
func Label(p models.Package) string {
	switch {
	case p.IsSkill():
		return p.LanguageName() + " agent skills"
	case p.PortedFrom != nil && p.Official:
		return "official " + p.LanguageName() + " port"
	case p.PortedFrom != nil:
		return p.LanguageName() + " port"
	default:
		return p.LanguageName() + " package"
	}
}

// SVG draws a flat two-part badge, 20px high, in the style READMEs already
// use. Widths are estimated from the text at 11px.
func SVG(left, right, color string) string {
	lw, rw := textWidth(left)+12, textWidth(right)+12
	w := lw + rw

	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="20" role="img" aria-label="%s: %s">`+
		`<title>%s: %s</title>`+
		`<linearGradient id="s" x2="0" y2="100%%"><stop offset="0" stop-color="#bbb" stop-opacity=".1"/><stop offset="1" stop-opacity=".1"/></linearGradient>`+
		`<clipPath id="r"><rect width="%d" height="20" rx="3" fill="#fff"/></clipPath>`+
		`<g clip-path="url(#r)"><rect width="%d" height="20" fill="#0F1B2D"/><rect x="%d" width="%d" height="20" fill="%s"/><rect width="%d" height="20" fill="url(#s)"/></g>`+
		`<g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" font-size="11">`+
		`<text x="%d" y="14">%s</text><text x="%d" y="14">%s</text></g></svg>`,
		w, esc(left), esc(right), esc(left), esc(right),
		w, lw, lw, rw, color, w,
		lw/2, esc(left), lw+rw/2, esc(right))
}

func textWidth(s string) int {
	width := 0.0
	for _, r := range s {
		switch {
		case r == ' ':
			width += 3.6
		case r == 'i' || r == 'l' || r == 'I' || r == '.' || r == 'f' || r == 't' || r == 'r':
			width += 4.2
		case r == 'm' || r == 'w' || r == 'M' || r == 'W':
			width += 9.5
		case r >= 'A' && r <= 'Z':
			width += 7.6
		default:
			width += 6.6
		}
	}

	return int(width + 0.5)
}

func esc(s string) string { return html.EscapeString(s) }
