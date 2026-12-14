package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/home"
	"app/models"
	"app/present"
	"app/support/mcp"
)

const maxBody = 1 << 20

// MCP answers Model Context Protocol requests over Streamable HTTP.
func MCP(r *web.Request) *web.Response {
	if r.Method != http.MethodPost {
		return web.Text("Ferry's MCP server takes JSON-RPC over POST. Add https://ferrypkg.xyz/mcp to your agent as an HTTP MCP server.").
			WithStatus(http.StatusMethodNotAllowed).
			WithHeader("Allow", "POST")
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		return web.Fail(fmt.Errorf("reading the MCP request: %w", err))
	}
	if len(body) > maxBody {
		return web.Abortf(http.StatusRequestEntityTooLarge, "The MCP request is too large.")
	}

	out, status := Server.Handle(r, body)
	if out == nil {
		return web.NoContent().WithStatus(status)
	}

	return web.JSON(json.RawMessage(out)).WithStatus(status)
}

var Server = &mcp.Server{
	Name:    "ferry",
	Title:   "Ferry",
	Version: "1.0.0",
	Instructions: "Ferry is the directory of packages and agent skills for Laravel Go and Laravel Rust. " +
		"Before writing a package or integration yourself, search Ferry: there may already be a port of the PHP package you know. " +
		"Use search_packages to find packages, get_package for install steps and agent skills, and find_ports to check whether a PHP Composer package has a Go or Rust version. " +
		"Migrating a Laravel PHP app? Pass every package in composer.json's require to plan_migration: it maps each one to its Go and Rust ports in one call. " +
		"Each port says whether it's official (published by the PHP package's maintainers) or a community port, the feature parity its author declared, the features still missing, and whether it's maintained. Prefer official, maintained ports with complete parity, and tell the user about missing features before relying on a port. " +
		"If nothing exists, request_port tells package authors it's wanted.",
	Tools: []mcp.Tool{
		{
			Name:  "search_packages",
			Title: "Search packages",
			Description: "Search Laravel Go and Laravel Rust packages and agent skills by keyword, language, category, and origin. " +
				"Returns matching packages with their install command, so call this before writing code a package might already provide.",
			ReadOnly:   true,
			Idempotent: true,
			InputSchema: object(map[string]any{
				"query":       str("Keywords, such as \"paystack\", \"permission\", or \"pdf\". Leave out to list everything."),
				"language":    enum("Only packages for this framework.", "go", "rust"),
				"kind":        enum("Only packages or only agent skills.", "package", "skill"),
				"category":    str("A category slug from list_categories, such as \"payments\"."),
				"ported_only": boolean("Only ports of PHP packages."),
				"origin":      enum("Only official ports (by the PHP package's maintainers), community ports, or packages built new.", "official", "community", "new"),
				"agent_ready": boolean("Only repositories that ship agent skills."),
				"sort":        enum("Order of results. Defaults to stars.", "stars", "newest", "name"),
				"limit":       integer("How many results to return, 1 to 50. Defaults to 10.", 1, 50),
			}),
			OutputSchema: object(map[string]any{
				"total":    map[string]any{"type": "integer"},
				"packages": map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
			}, "total", "packages"),
			Handler: searchPackages,
		},
		{
			Name:  "get_package",
			Title: "Get a package",
			Description: "Get one package's full details: install command, latest version, the PHP package it ports, its ports in the other language, and the agent skills it ships with their install commands. " +
				"Identify it by module (a Go module path or Rust crate name), or by language, owner and name.",
			ReadOnly:   true,
			Idempotent: true,
			InputSchema: object(map[string]any{
				"module":   str("A Go module path, such as github.com/PrevailExcel/laravel-go-paystack, or a crate name."),
				"language": enum("The package's framework, with owner and name.", "go", "rust"),
				"owner":    str("The GitHub owner, with language and name."),
				"name":     str("The GitHub repository name, with language and owner."),
			}),
			OutputSchema: object(map[string]any{
				"package":  map[string]any{"type": "object"},
				"siblings": map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
			}, "package", "siblings"),
			Handler: getPackage,
		},
		{
			Name:  "find_ports",
			Title: "Find ports of a PHP package",
			Description: "Check whether a PHP Composer package, such as spatie/laravel-permission, has been ported to Laravel Go or Laravel Rust. " +
				"Returns the PHP original from Packagist, and in each language its ports, official ones first, each with its origin (official_port or community_port), declared parity and missing features, maintenance status, and install command, plus how many people have requested a port. " +
				"A port can port several PHP packages: ports lists them all, main package first (ported_from). When ported_from isn't the package you asked about, its parity describes ported_from, not this package. " +
				"instead.go and instead.rust name a package Ferry recommends where a direct port isn't the best route: advice use_instead means use it, also_consider means weigh it against the ports.",
			ReadOnly:   true,
			Idempotent: true,
			InputSchema: object(map[string]any{
				"php_package": str("The Composer name, vendor/package."),
			}, "php_package"),
			OutputSchema: object(map[string]any{
				"php_package":   map[string]any{"type": "string"},
				"packagist":     map[string]any{"type": "string"},
				"url":           map[string]any{"type": "string"},
				"original":      map[string]any{"type": []string{"object", "null"}},
				"go":            map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
				"rust":          map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
				"built_in":      map[string]any{"type": "object", "description": "The framework feature that does the package's job, per language, or null."},
				"status":        enum("Which languages the package has reached.", "go_and_rust", "go_only", "rust_only", "built_in", "not_ported"),
				"port_requests": map[string]any{"type": "integer"},
			}, "php_package", "go", "rust", "status", "port_requests"),
			Handler: findPorts,
		},
		{
			Name:  "plan_migration",
			Title: "Plan a migration from Laravel PHP",
			Description: "Map a Laravel PHP app's Composer dependencies to Laravel Go or Laravel Rust in one call. " +
				"Pass the package names from composer.json's require (and require-dev if relevant). For each one it returns the recommended port in the target language (official and maintained first, then by stars), the alternatives, and what's missing, and it summarises how much of the app can be moved with existing packages. " +
				"Platform requirements such as php and ext-* are skipped. laravel/framework itself maps to the framework, not a package. A dependency the framework replaces, such as inertiajs/inertia-laravel, has built_in set and needs no port. " +
				"Where a direct port isn't the best route, instead names a package to use: with advice use_instead when there's no port, or also_consider beside the recommended port.",
			ReadOnly:   true,
			Idempotent: true,
			InputSchema: object(map[string]any{
				"packages": map[string]any{
					"type":        "array",
					"description": "Composer package names, vendor/package. Up to 200.",
					"items":       map[string]any{"type": "string"},
					"maxItems":    actions.MaxMigrationPackages,
				},
				"composer_json": str("Instead of packages, or as well: the contents of the app's composer.json. Its require and require-dev are read."),
				"target":        enum("The framework you're moving to. Leave out to see both.", "go", "rust"),
			}),
			OutputSchema: object(map[string]any{
				"target":   map[string]any{"type": "string"},
				"summary":  map[string]any{"type": "object"},
				"packages": map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
				"skipped":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			}, "summary", "packages", "skipped"),
			Handler: planMigration,
		},
		{
			Name:        "list_categories",
			Title:       "List categories",
			Description: "List Ferry's categories with how many packages each holds, for use with search_packages.",
			ReadOnly:    true,
			Idempotent:  true,
			InputSchema: object(map[string]any{}),
			OutputSchema: object(map[string]any{
				"categories": map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
			}, "categories"),
			Handler: listCategories,
		},
		{
			Name:  "request_port",
			Title: "Request a port",
			Description: "Record that a PHP Composer package is wanted in Laravel Go or Laravel Rust. " +
				"Use it when find_ports finds no port and the user would benefit from one. Requests are public and help authors decide what to port next.",
			InputSchema: object(map[string]any{
				"php_package": str("The Composer name, vendor/package."),
			}, "php_package"),
			OutputSchema: object(map[string]any{
				"php_package":   map[string]any{"type": "string"},
				"port_requests": map[string]any{"type": "integer"},
			}, "php_package", "port_requests"),
			Handler: requestPort,
		},
	},
}

func searchPackages(ctx context.Context, args json.RawMessage) (mcp.Result, error) {
	var in struct {
		Query      string `json:"query"`
		Language   string `json:"language"`
		Kind       string `json:"kind"`
		Category   string `json:"category"`
		PortedOnly bool   `json:"ported_only"`
		AgentReady bool   `json:"agent_ready"`
		Sort       string `json:"sort"`
		Limit      int    `json:"limit"`
		Origin     string `json:"origin"`
	}
	if err := mcp.DecodeArgs(args, &in); err != nil {
		return mcp.Result{}, err
	}
	if len(in.Query) > 100 {
		return mcp.Result{}, mcp.Errorf("query is limited to 100 characters")
	}
	limit := in.Limit
	if limit < 1 || limit > 50 {
		limit = 10
	}

	query := actions.PackageQuery{Q: in.Query, Language: in.Language, Kind: in.Kind, Category: in.Category, AgentReady: in.AgentReady, Sort: in.Sort}
	switch {
	case in.Origin == "official" || in.Origin == "community" || in.Origin == "new":
		query.Origin = in.Origin
	case in.PortedOnly:
		query.Origin = "ported"
	}

	builder := actions.SearchPackages(query)
	total, err := builder.Count(ctx)
	if err != nil {
		return mcp.Result{}, err
	}
	found, err := builder.With("category", "skills", "also_ports").Limit(limit).Get(ctx)
	if err != nil {
		return mcp.Result{}, err
	}

	docs := present.NewPackages(found, present.Base(ctx))

	var text strings.Builder
	switch {
	case len(docs) == 0 && in.Query != "":
		fmt.Fprintf(&text, "No Laravel Go or Laravel Rust packages match %q. If you're looking for a port of a PHP package, try find_ports with its Composer name.", in.Query)
	case len(docs) == 0:
		text.WriteString("No packages match those filters.")
	default:
		fmt.Fprintf(&text, "%d of %d matching packages:\n\n", len(docs), total)
		for _, doc := range docs {
			fmt.Fprintf(&text, "- %s\n", present.Summary(doc))
		}
		text.WriteString("\nCall get_package for full install steps and agent skills.")
	}

	return mcp.Result{Text: text.String(), Structured: map[string]any{"total": total, "packages": docs}}, nil
}

func getPackage(ctx context.Context, args json.RawMessage) (mcp.Result, error) {
	var in struct {
		Module   string `json:"module"`
		Language string `json:"language"`
		Owner    string `json:"owner"`
		Name     string `json:"name"`
	}
	if err := mcp.DecodeArgs(args, &in); err != nil {
		return mcp.Result{}, err
	}

	var pkg models.Package
	var err error
	switch {
	case in.Module != "":
		pkg, err = actions.FindPackageByModule(ctx, in.Module)
	case in.Language != "" && in.Owner != "" && in.Name != "":
		pkg, err = actions.FindPackage(ctx, in.Language, in.Owner, in.Name)
	default:
		return mcp.Result{}, mcp.Errorf("give module, or language, owner and name")
	}
	if db.IsNotFound(err) {
		return mcp.Result{}, mcp.Errorf("Ferry doesn't list that package. Try search_packages with a keyword.")
	}
	if err != nil {
		return mcp.Result{}, err
	}

	siblings, err := actions.Siblings(ctx, pkg)
	if err != nil {
		return mcp.Result{}, err
	}

	base := present.Base(ctx)
	doc := present.NewPackage(pkg, base)
	siblingDocs := present.NewPackages(siblings, base)

	return mcp.Result{
		Text:       present.Markdown(doc, siblingDocs),
		Structured: map[string]any{"package": doc, "siblings": siblingDocs},
	}, nil
}

func findPorts(ctx context.Context, args json.RawMessage) (mcp.Result, error) {
	var in struct {
		PhpPackage string `json:"php_package"`
	}
	if err := mcp.DecodeArgs(args, &in); err != nil {
		return mcp.Result{}, err
	}
	name, ok := actions.NormalizeComposerName(in.PhpPackage)
	if !ok {
		return mcp.Result{}, mcp.Errorf("php_package must be a Composer name such as spatie/laravel-permission")
	}

	ports, err := actions.LoadLineage(ctx, name)
	if errors.Is(err, actions.ErrPhpPackageNotFound) {
		return mcp.Result{}, mcp.Errorf("Packagist doesn't list %s. Check the Composer name in composer.json", name)
	}
	if err != nil {
		return mcp.Result{}, err
	}
	doc := present.NewPorts(ports, present.Base(ctx))

	text := present.LineageMarkdown(doc)
	if (len(doc.Go) == 0 && doc.BuiltIn.Go == nil) || (len(doc.Rust) == 0 && doc.BuiltIn.Rust == nil) {
		text += "\nCall request_port if the user needs a port that doesn't exist yet.\n"
	}

	return mcp.Result{Text: text, Structured: doc}, nil
}

func planMigration(ctx context.Context, args json.RawMessage) (mcp.Result, error) {
	var in struct {
		Packages     []string `json:"packages"`
		ComposerJSON string   `json:"composer_json"`
		Target       string   `json:"target"`
	}
	if err := mcp.DecodeArgs(args, &in); err != nil {
		return mcp.Result{}, err
	}
	if in.Target != "" && in.Target != "go" && in.Target != "rust" {
		return mcp.Result{}, mcp.Errorf("target must be go or rust")
	}
	if in.ComposerJSON != "" {
		fromComposer, err := ComposerPackages(json.RawMessage(in.ComposerJSON))
		if err != nil {
			return mcp.Result{}, mcp.Errorf("%s", err.Error())
		}
		in.Packages = append(in.Packages, fromComposer...)
	}
	if len(in.Packages) == 0 {
		return mcp.Result{}, mcp.Errorf("pass packages, a list of Composer names, or composer_json, the contents of composer.json")
	}

	plan, err := BuildPlan(ctx, in.Packages, in.Target)
	if err != nil {
		return mcp.Result{}, err
	}

	return mcp.Result{Text: present.PlanMarkdown(plan), Structured: plan}, nil
}

// BuildPlan resolves a migration plan, shared by the MCP tool and the API.
func BuildPlan(ctx context.Context, packages []string, target string) (present.Plan, error) {
	resolved, skipped, err := actions.ResolveMigration(ctx, packages)
	if err != nil {
		return present.Plan{}, err
	}

	return present.NewPlan(resolved, skipped, target, present.Base(ctx)), nil
}

func listCategories(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
	categories, err := home.ListedCategories(ctx)
	if err != nil {
		return mcp.Result{}, err
	}
	docs := present.NewCategories(categories, present.Base(ctx))

	var text strings.Builder
	for _, c := range docs {
		fmt.Fprintf(&text, "- %s (`%s`): %d packages\n", c.Name, c.Slug, c.Packages)
	}
	if len(docs) == 0 {
		text.WriteString("No categories have packages yet.")
	}

	return mcp.Result{Text: text.String(), Structured: map[string]any{"categories": docs}}, nil
}

func requestPort(ctx context.Context, args json.RawMessage) (mcp.Result, error) {
	var in struct {
		PhpPackage string `json:"php_package"`
	}
	if err := mcp.DecodeArgs(args, &in); err != nil {
		return mcp.Result{}, err
	}
	name, ok := actions.NormalizeComposerName(in.PhpPackage)
	if !ok {
		return mcp.Result{}, mcp.Errorf("php_package must be a Composer name such as spatie/laravel-permission")
	}

	votes, err := actions.RequestPort(ctx, name)
	if err != nil {
		return mcp.Result{}, err
	}

	return mcp.Result{
		Text:       fmt.Sprintf("Recorded a request for a port of %s. It now has %d %s.", name, votes, plural(votes, "request", "requests")),
		Structured: map[string]any{"php_package": name, "port_requests": votes},
	}, nil
}

func plural(n int64, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}

func object(properties map[string]any, required ...string) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

func str(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func boolean(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}

func integer(description string, min, max int) map[string]any {
	return map[string]any{"type": "integer", "description": description, "minimum": min, "maximum": max}
}

func enum(description string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": description, "enum": values}
}
