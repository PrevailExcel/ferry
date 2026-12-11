// Package sitemap serves sitemap.xml, robots.txt and the IndexNow key, the
// files search engines and AI crawlers read first.
package sitemap

import (
	"encoding/xml"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/home"
	"app/models"
	"app/present"
	"app/services"
)

type urlset struct {
	XMLName xml.Name `xml:"urlset"`
	XMLNS   string   `xml:"xmlns,attr"`
	URLs    []entry  `xml:"url"`
}

type entry struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

// Show answers /sitemap.xml: the browse pages, every listed package, every
// category, and the page of every PHP package that has a port or a request.
func Show(r *web.Request) *web.Response {
	packages, err := model.Query[models.Package]().Scope(models.ListedPackages).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	lineage, err := actions.AllLineage(r)
	if err != nil {
		return web.Fail(err)
	}
	categories, err := home.ListedCategories(r)
	if err != nil {
		return web.Fail(err)
	}

	root := present.Base(r)
	set := urlset{
		XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9",
		URLs: []entry{
			{Loc: root + "/"},
			{Loc: root + "/php"},
			{Loc: root + "/plan"},
			{Loc: root + "/packages"},
			{Loc: root + "/packages?language=go"},
			{Loc: root + "/packages?language=rust"},
			{Loc: root + "/packages?kind=skill"},
			{Loc: root + "/packages?origin=official"},
			{Loc: root + "/agents"},
		},
	}
	for _, c := range categories {
		set.URLs = append(set.URLs, entry{Loc: root + "/packages?category=" + c.Slug})
	}

	newest := map[string]time.Time{}
	for _, pkg := range packages {
		updated := pkg.UpdatedAt
		set.URLs = append(set.URLs, entry{Loc: root + pkg.Path(), LastMod: updated.Format("2006-01-02")})
		if pkg.PortedFrom != nil && updated.After(newest[*pkg.PortedFrom]) {
			newest[*pkg.PortedFrom] = updated
		}
	}
	for _, p := range lineage {
		e := entry{Loc: root + "/php/" + p.PhpPackage}
		if t, ok := newest[p.PhpPackage]; ok {
			e.LastMod = t.Format("2006-01-02")
		}
		set.URLs = append(set.URLs, e)
	}

	body, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(xml.Header+string(body)).WithHeader("Content-Type", "application/xml; charset=utf-8")
}

// aiCrawlers are the crawlers that feed AI search and answers. Ferry names
// them so there's no doubt they're welcome.
var aiCrawlers = []string{
	"GPTBot", "OAI-SearchBot", "ChatGPT-User",
	"ClaudeBot", "Claude-SearchBot", "Claude-User",
	"PerplexityBot", "Perplexity-User",
	"Google-Extended", "Applebot-Extended", "Bingbot", "DuckAssistBot", "CCBot",
}

// Robots answers /robots.txt. On a copy of Ferry with SEARCH_INDEXING=false
// it turns every crawler away.
func Robots(r *web.Request) *web.Response {
	var b strings.Builder
	if !services.From(r).Indexing {
		b.WriteString("User-agent: *\nDisallow: /\n")
		return web.Text(b.String())
	}

	b.WriteString("User-agent: *\nAllow: /\nDisallow: /api/\nDisallow: /mcp\nAllow: /api/lineage\n\n")
	for _, bot := range aiCrawlers {
		b.WriteString("User-agent: " + bot + "\n")
	}
	b.WriteString("Allow: /\n\n")
	b.WriteString("Sitemap: " + present.Base(r) + "/sitemap.xml\n")

	return web.Text(b.String())
}

// IndexNowKey answers /indexnow.txt with the key, which proves to IndexNow
// engines that pings for this site come from its owner.
func IndexNowKey(r *web.Request) *web.Response {
	key := services.From(r).IndexNowKey
	if key == "" {
		return web.Abort(http.StatusNotFound)
	}

	return web.Text(key)
}
