// Package plan serves the page where developers paste their composer.json
// and see what they can move to Laravel Go and Laravel Rust.
package plan

import (
	"encoding/json"
	"net/http"
	"strings"

	"go.laravel.com/head"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/agents"
	"app/present"
)

type Form struct {
	Composer string `json:"composer"`
	Dev      string `json:"dev"`
}

type Page struct {
	Form  Form
	Error string
	Plan  *present.Plan
	// Cut is how many dependencies were left out of an unusually long file.
	Cut int
}

// Show answers GET /plan: the empty form.
func Show(r *web.Request) *web.Response {
	return page(r, Page{})
}

// Create answers POST /plan. It renders the plan in the response instead of
// redirecting, so the pasted file never reaches the session, the database or
// a URL.
func Create(r *web.Request) *web.Response {
	form, err := r.Bind[Form]()
	if err != nil {
		return web.Fail(err)
	}

	invalid := func(message string) *web.Response {
		return page(r, Page{Form: form, Error: message}).WithStatus(http.StatusUnprocessableEntity)
	}
	if strings.TrimSpace(form.Composer) == "" {
		return invalid("Paste the contents of your composer.json.")
	}

	packages, dev, err := agents.ComposerRequirements(json.RawMessage(form.Composer))
	if err != nil {
		return invalid("That isn't valid JSON. Paste the whole composer.json, from the first { to the last }.")
	}
	if form.Dev != "" {
		packages = append(packages, dev...)
	}
	if len(packages) == 0 {
		return invalid("No packages found. Check that the file has a require section, and that it's composer.json and not composer.lock.")
	}

	plan, err := agents.BuildPlan(r, packages, "")
	if err != nil {
		return web.Fail(err)
	}

	return page(r, Page{
		Form: form,
		Plan: &plan,
		Cut:  max(0, len(packages)-len(plan.Skipped)-actions.MaxMigrationPackages),
	})
}

func page(r *web.Request, p Page) *web.Response {
	head.Merge(r, head.Head{
		Title:       "Can your Laravel app move to Go or Rust? Check your composer.json",
		Description: "Paste your composer.json and see which packages have a Laravel Go or Laravel Rust port, which are built into the framework, and which would hold you back.",
	})

	return web.View("plan.show", p)
}
