# Ferry

Ferry (ferrypkg.xyz) is a Laravel Go application: a directory of Laravel Go and Laravel Rust packages and agent skills, readable by people (HTML) and by agents (MCP, JSON API, llms.txt, Markdown pages). Pages are server-rendered Go templates in `resources/views`, styled by `public/css/ferry.css`. There is no Node build.

## Layout

- `support/catalog/` — the rules for recognising packages and skills (go.mod and Cargo.toml parsing, SKILL.md front matter, GitHub URLs, PHP origins, categories) and for lineage (Composer names, official ports, features built into the framework, maintenance, ferry.json, whose ports may list several PHP packages). Standard library only.
- `support/mcp/` — a stateless Model Context Protocol server over Streamable HTTP (JSON-RPC framing, tools/list, tools/call). Standard library only.
- `present/` — turns listings into JSON documents and Markdown, shared by the API, the MCP tools, llms.txt and `?format=md` pages, including lineage and migration plans.
- `actions/` — importing a repository (its skills and ferry.json), reading PHP originals from Packagist, discovering new packages on crates.io and GitHub, lineage and migration plans, and the directory queries every interface shares.
- `jobs/` — `ImportRepository`, `DiscoverPackages` (hourly), `SyncPackages` (daily).
- `handlers/` — `home`, `packages` (browse, show, submit, and the `/go`, `/rust`, `/{language}/{category}` and `/{language}/skills` landing pages), `php` (lineage pages for PHP originals and Composer vendors), `plan` (paste a composer.json), `portrequests`, `sitemap`, and `agents` (MCP endpoint, JSON API, llms.txt, the For agents page).
- `commands/` — `ferry:*` console commands and the schedule.
- `deploy/` — systemd units, cron entry, nginx site and deploy script for a VPS.

## Commands

- Tests: `go test ./...` (needs PostgreSQL at `DATABASE_URL`)
- Format and vet: `gofmt -w . && go vet ./...`

## Conventions

Read the framework's bundled docs for the installed `go.laravel.com` version before using an API, rather than guessing from Laravel PHP. Keep handlers thin, push external calls into `actions/` and `jobs/`, and fake GitHub, crates.io, Packagist and the Go module proxy with `httpclienttest` in tests.
