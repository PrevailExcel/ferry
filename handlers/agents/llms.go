package agents

import (
	"fmt"
	"strings"

	"go.laravel.com/web"

	"app/actions"
	"app/handlers/home"
	"app/models"
	"app/present"
)

const markdownType = "text/markdown; charset=utf-8"

// LLMs answers /llms.txt: a map of the site for language models, following
// the llms.txt convention, with every listed package one line each.
func LLMs(r *web.Request) *web.Response {
	return llms(r, false)
}

// LLMsFull answers /llms-full.txt: every package's full Markdown in one file,
// for agents that load the whole directory into context.
func LLMsFull(r *web.Request) *web.Response {
	return llms(r, true)
}

func llms(r *web.Request, full bool) *web.Response {
	base := present.Base(r)

	packages, err := actions.SearchPackages(actions.PackageQuery{Sort: "name"}).With("category", "skills", "also_ports").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	categories, err := home.ListedCategories(r)
	if err != nil {
		return web.Fail(err)
	}
	requests, err := actions.MostRequestedPorts(r, 20)
	if err != nil {
		return web.Fail(err)
	}

	docs := present.NewPackages(packages, base)

	var b strings.Builder
	b.WriteString("# Ferry\n\n")
	b.WriteString("> Your Laravel packages, across languages. Ferry maps Laravel PHP packages to their Laravel Go and Laravel Rust ports, marks each port official or community, shows the feature parity its author declared and whether it's maintained, and lists packages built new for Laravel Go and Laravel Rust and the agent skills that teach agents to use them.\n\n")
	b.WriteString("Laravel Go and Laravel Rust can't use Composer packages, so each PHP package needs a port. Before writing a package or integration for a Laravel Go or Laravel Rust app, check Ferry for an existing one.\n\n")

	b.WriteString("## Agent access\n\n")
	fmt.Fprintf(&b, "- [MCP server](%s/agents): Streamable HTTP at %s/mcp, with search_packages, get_package, find_ports, plan_migration, list_categories and request_port tools\n", base, base)
	fmt.Fprintf(&b, "- [JSON API](%s/agents#api): GET %s/api/packages?q=, %s/api/packages/{language}/{owner}/{name}, %s/api/ports?php_package=vendor/name, %s/api/categories\n", base, base, base, base, base)
	fmt.Fprintf(&b, "- Lineage: GET %s/api/php/{vendor}/{name} for one PHP package and its ports, GET %s/api/lineage for the whole map, POST %s/api/migration-plan with {\"composer\": <composer.json>} to map an app's dependencies\n", base, base, base)
	fmt.Fprintf(&b, "- [Check your app](%s/plan): a page where developers paste a composer.json and see what can move\n", base)
	fmt.Fprintf(&b, "- [PHP package pages](%s/php): %s/php/{vendor}/{name} for any Composer package, also as Markdown with ?format=md\n", base, base)
	fmt.Fprintf(&b, "- [Ferry agent skill](%s/skills/ferry/SKILL.md): teaches coding agents to check Ferry before writing a package\n", base)
	fmt.Fprintf(&b, "- Any package page as Markdown: add ?format=md to its URL\n")
	if !full {
		fmt.Fprintf(&b, "- [Every package in full](%s/llms-full.txt)\n", base)
	}
	b.WriteString("\n")

	if len(categories) > 0 {
		b.WriteString("## Categories\n\n")
		for _, c := range present.NewCategories(categories, base) {
			fmt.Fprintf(&b, "- [%s](%s): %d packages\n", c.Name, c.URL, c.Packages)
		}
		b.WriteString("\n")
	}

	writeSection := func(title string, keep func(present.Package) bool) {
		var lines []string
		for _, doc := range docs {
			if keep(doc) {
				lines = append(lines, "- "+present.Summary(doc))
			}
		}
		if len(lines) == 0 {
			return
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", title, strings.Join(lines, "\n"))
	}

	if full {
		b.WriteString("## Packages\n\n")
		for _, doc := range docs {
			b.WriteString(demoteHeadings(present.Markdown(doc, nil)))
			b.WriteString("\n---\n\n")
		}
	} else {
		writeSection("Laravel Go packages", func(p present.Package) bool {
			return p.Language == "go" && p.Kind != string(models.SkillKind)
		})
		writeSection("Laravel Rust packages", func(p present.Package) bool {
			return p.Language == "rust" && p.Kind != string(models.SkillKind)
		})
		writeSection("Agent skills", func(p present.Package) bool { return p.Kind == string(models.SkillKind) })
	}

	if len(requests) > 0 {
		b.WriteString("## Most requested ports\n\nPHP packages people have asked to see in Laravel Go or Laravel Rust:\n\n")
		for _, req := range requests {
			fmt.Fprintf(&b, "- %s (%d requests)\n", req.PhpPackage, req.Votes)
		}
		b.WriteString("\n")
	}

	return web.Text(strings.TrimRight(b.String(), "\n")+"\n").WithHeader("Content-Type", "text/plain; charset=utf-8")
}

// demoteHeadings moves a package's headings two levels down so it nests
// under llms-full.txt's own sections.
func demoteHeadings(markdown string) string {
	lines := strings.Split(markdown, "\n")
	inCode := false
	for i, line := range lines {
		if strings.HasPrefix(line, "```") {
			inCode = !inCode
		}
		if !inCode && strings.HasPrefix(line, "#") {
			lines[i] = "##" + line
		}
	}

	return strings.Join(lines, "\n")
}

// PackageMarkdown answers a package page asked for as Markdown.
func PackageMarkdown(r *web.Request, pkg models.Package) *web.Response {
	siblings, err := actions.Siblings(r, pkg)
	if err != nil {
		return web.Fail(err)
	}

	base := present.Base(r)
	body := present.Markdown(present.NewPackage(pkg, base), present.NewPackages(siblings, base))

	return web.Text(body).WithHeader("Content-Type", markdownType)
}

// WantsMarkdown reports whether a page was asked for as Markdown, by
// ?format=md or an Accept header that prefers it.
func WantsMarkdown(r *web.Request) bool {
	if r.URL.Query().Get("format") == "md" {
		return true
	}

	return r.Prefers("text/html", "text/markdown") == "text/markdown"
}
