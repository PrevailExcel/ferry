package present

import (
	"fmt"
	"strings"

	"go.laravel.com/head"
	"go.laravel.com/head/jsonld"

	"app/actions"
	"app/models"
	"app/support/catalog"
)

// Answer is a question people ask search engines and AI assistants, with
// the answer Ferry gives. Pages show the same answers they mark up, since
// structured data must match what's visible.
type Answer struct {
	Question string
	Answer   string
}

// SiteSchemas describe Ferry itself, with a search box that search engines
// can show under the result.
func SiteSchemas(base string) []head.Schema {
	return []head.Schema{
		jsonld.Thing{
			"@type":       "WebSite",
			"name":        "Ferry",
			"url":         base + "/",
			"description": "The directory of Laravel Go and Laravel Rust packages, and the migration map from Laravel PHP packages to their Go and Rust ports.",
			"potentialAction": map[string]any{
				"@type":       "SearchAction",
				"target":      map[string]any{"@type": "EntryPoint", "urlTemplate": base + "/packages?q={search_term_string}"},
				"query-input": "required name=search_term_string",
			},
		},
		jsonld.Organization{
			Name:   "Ferry",
			URL:    base + "/",
			Logo:   base + "/brand/ferry-icon-512.png",
			SameAs: []string{"https://github.com/PrevailExcel/ferry"},
		},
	}
}

// PackageSchemas describe a package as source code, with its place in the
// site and, for a port, the PHP package it's based on.
func PackageSchemas(p models.Package, base string) []head.Schema {
	code := jsonld.Thing{
		"@type":               "SoftwareSourceCode",
		"name":                p.RepoName,
		"url":                 base + p.Path(),
		"codeRepository":      p.RepoURL(),
		"programmingLanguage": p.ShortLanguage(),
		"runtimePlatform":     p.LanguageName(),
		"author":              map[string]any{"@type": "Person", "name": p.RepoOwner, "url": "https://github.com/" + p.RepoOwner},
	}
	setIf(code, "description", p.Summary())
	if p.LatestVersion != nil {
		setIf(code, "version", *p.LatestVersion)
	}
	if p.License != nil {
		setIf(code, "license", *p.License)
	}
	if m := p.Maintenance(); m.Since != nil {
		code["dateModified"] = m.Since.Format("2006-01-02")
	}
	if p.PortedFrom != nil {
		code["isBasedOn"] = map[string]any{
			"@type": "SoftwareSourceCode",
			"name":  *p.PortedFrom,
			"url":   "https://packagist.org/packages/" + *p.PortedFrom,
		}
	}

	crumbs := jsonld.Breadcrumbs{
		{Name: "Ferry", URL: base + "/"},
		{Name: p.LanguageName(), URL: base + "/packages?language=" + string(p.Language)},
	}
	if p.Category != nil {
		crumbs = append(crumbs, jsonld.Breadcrumb{Name: p.Category.Name, URL: base + "/packages?category=" + p.Category.Slug})
	}
	crumbs = append(crumbs, jsonld.Breadcrumb{Name: p.RepoName, URL: base + p.Path()})

	schemas := []head.Schema{code, crumbs}
	if answers := PackageAnswers(p); len(answers) > 0 {
		schemas = append(schemas, faq(answers))
	}

	return schemas
}

// PackageAnswers are the questions a package page answers directly.
func PackageAnswers(p models.Package) []Answer {
	if p.IsSkill() {
		return []Answer{{
			Question: fmt.Sprintf("How do I install the %s agent skills?", p.RepoName),
			Answer:   fmt.Sprintf("Copy each skill folder into your app's .agents/skills folder. Ferry lists a copy command for each of the %d skills on this page.", len(p.Skills)),
		}}
	}

	answers := []Answer{{
		Question: fmt.Sprintf("How do I install %s?", p.RepoName),
		Answer:   fmt.Sprintf("Run %s in your %s app.", p.InstallCommand(), p.LanguageName()),
	}}

	if p.PortedFrom != nil {
		who := "a community port, not published by the PHP package's maintainers"
		if p.Official {
			who = "an official port, published by the maintainers of the PHP package"
		}
		answer := fmt.Sprintf("Yes. %s/%s ports the PHP package %s to %s. It is %s.", p.RepoOwner, p.RepoName, *p.PortedFrom, p.LanguageName(), who)
		if level := p.ParityLevel(); level != "" {
			answer += fmt.Sprintf(" Its author declares %s.", strings.ToLower(p.ParityLabel()))
		}
		if missing := p.MissingList(); len(missing) > 0 {
			answer += " Not ported yet: " + strings.Join(missing, ", ") + "."
		}
		answers = append(answers, Answer{
			Question: fmt.Sprintf("Is %s a port of %s?", p.RepoName, *p.PortedFrom),
			Answer:   answer,
		})
	}

	m := p.Maintenance()
	maintained := fmt.Sprintf("Ferry rates it %s", strings.ToLower(m.Label))
	if m.Since != nil {
		maintained += fmt.Sprintf(", with its last commit or release on %s", m.Since.Format("2 January 2006"))
	}
	answers = append(answers, Answer{
		Question: fmt.Sprintf("Is %s maintained?", p.RepoName),
		Answer:   maintained + ".",
	})

	return answers
}

// LineageSchemas describe a PHP package's page: its ports as a list, the
// trail back to the map, and the answers the page gives.
func LineageSchemas(ports actions.Ports, base string) []head.Schema {
	page := base + "/php/" + ports.PhpPackage

	var items []map[string]any
	for _, p := range append(append([]models.Package{}, ports.Go...), ports.Rust...) {
		items = append(items, map[string]any{
			"@type":    "ListItem",
			"position": len(items) + 1,
			"url":      base + p.Path(),
			"name":     p.RepoOwner + "/" + p.RepoName + " (" + p.LanguageName() + ")",
		})
	}

	schemas := []head.Schema{
		jsonld.Breadcrumbs{
			{Name: "Ferry", URL: base + "/"},
			{Name: "Migration map", URL: base + "/php"},
			{Name: ports.PhpPackage, URL: page},
		},
		faq(LineageAnswers(ports)),
	}
	if len(items) > 0 {
		schemas = append(schemas, jsonld.Thing{
			"@type":           "ItemList",
			"name":            "Laravel Go and Laravel Rust ports of " + ports.PhpPackage,
			"numberOfItems":   len(items),
			"itemListElement": items,
		})
	}

	return schemas
}

// LineageAnswers are the questions a PHP package's page answers: is there a
// Go or Rust version, which one to use, and how to get one made.
func LineageAnswers(ports actions.Ports) []Answer {
	php := ports.PhpPackage
	answers := []Answer{
		languageAnswer(php, "Laravel Go", ports.Go, ports.GoBuiltIn(), ports.Requests),
		languageAnswer(php, "Laravel Rust", ports.Rust, ports.RustBuiltIn(), ports.Requests),
	}

	if len(ports.Go)+len(ports.Rust) == 0 && ports.GoBuiltIn() == nil && ports.RustBuiltIn() == nil {
		answers = append(answers, Answer{
			Question: fmt.Sprintf("How do I get %s ported to Go or Rust?", php),
			Answer:   "Request a port on Ferry so package authors can see it's wanted, or port it yourself and add a ferry.json naming " + php + " so Ferry lists it here.",
		})
	}

	return answers
}

func languageAnswer(php, framework string, ports []models.Package, builtIn *catalog.BuiltIn, requests int64) Answer {
	question := fmt.Sprintf("Is there a %s version of %s?", framework, php)
	if builtIn != nil {
		answer := fmt.Sprintf("You don't need one. %s has this built in: see %s in its docs.", framework, builtIn.Feature)
		if builtIn.Note != "" {
			answer += " " + builtIn.Note
		}

		return Answer{Question: question, Answer: answer}
	}
	if len(ports) == 0 {
		answer := fmt.Sprintf("Not yet. Ferry lists no %s port of %s.", framework, php)
		if requests > 0 {
			answer += fmt.Sprintf(" %d developers have asked for one.", requests)
		}

		return Answer{Question: question, Answer: answer}
	}

	best := choose(NewPackages(ports, "")).Recommended
	answer := fmt.Sprintf("Yes. %s/%s is %s, %s.", best.Owner, best.Name, articleFor(OriginLabel(*best)), strings.ToLower(best.Maintenance.Label))
	if best.Parity != nil {
		answer += fmt.Sprintf(" Its author declares %s.", strings.ToLower(best.Parity.Label))
	}
	answer += fmt.Sprintf(" Install it with %s.", best.Install)
	if len(ports) > 1 {
		answer += fmt.Sprintf(" Ferry lists %d %s ports in all.", len(ports), framework)
	}

	return Answer{Question: question, Answer: answer}
}

func articleFor(origin string) string {
	switch {
	case strings.HasPrefix(origin, "Official port"):
		return "the official port, published by the PHP package's maintainers, and it is"
	case strings.HasPrefix(origin, "Community port"):
		return "a community port, and it is"
	default:
		return "built for it, and it is"
	}
}

func faq(answers []Answer) jsonld.FAQ {
	questions := make(jsonld.FAQ, 0, len(answers))
	for _, a := range answers {
		questions = append(questions, jsonld.Question{Question: a.Question, Answer: a.Answer})
	}

	return questions
}

// setIf sets a property only when it has a value: empty values make the
// structured data invalid.
func setIf(t jsonld.Thing, key, value string) {
	if strings.TrimSpace(value) != "" {
		t[key] = value
	}
}
