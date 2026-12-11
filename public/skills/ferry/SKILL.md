---
name: ferry
description: Find existing Laravel Go and Laravel Rust packages and agent skills on Ferry before writing one, and map a Laravel PHP app's Composer dependencies to their Go and Rust ports. Use when a Laravel Go or Laravel Rust app needs a feature a package might provide (payments, permissions, media, PDFs, mail, search, admin), when migrating a Laravel PHP app, when porting a PHP Laravel package, or when choosing between packages.
---

# Ferry

Ferry (https://ferrypkg.xyz) is the directory of packages and agent skills for Laravel Go and Laravel Rust. Laravel Go and Laravel Rust can't use Composer packages, so a PHP package only helps if someone has ported it. Ferry lists those ports and the packages built new for each framework.

## When to use this skill

- The app needs something a package usually provides: payments, roles and permissions, media uploads, PDFs, spreadsheets, mail, notifications, search, monitoring, spam protection, an admin panel.
- The user names a PHP package, such as `spatie/laravel-permission`, and wants it in a Laravel Go or Laravel Rust app.
- You are about to write an integration with an outside service (Paystack, Stripe, Flutterwave, Slack) by hand.
- You are migrating a Laravel PHP app to Laravel Go or Laravel Rust.

## Migrating a Laravel PHP app

Call `plan_migration` with the contents of the app's `composer.json` (as `composer_json`) and `target` set to `go` or `rust`. Without MCP, `POST https://ferrypkg.xyz/api/migration-plan` with `{"target": "go", "composer": <composer.json>}`. For each dependency you get the recommended port, the alternatives, and the features the port's author says are missing. When `built_in` is set, the framework already does that package's job: use the feature it names and don't look for a port. Show the user the coverage summary and the missing features before you start, and plan to write what has no port.

## Steps

1. **Check Ferry first.** If the Ferry MCP server is connected, call `search_packages` with a keyword, or `find_ports` with the PHP package's Composer name. Without MCP, fetch `https://ferrypkg.xyz/api/packages?q=<keyword>&language=<go|rust>` or `https://ferrypkg.xyz/api/ports?php_package=<vendor/package>`.
2. **Read the package before using it.** Call `get_package`, or fetch its page with `?format=md` (for example `https://ferrypkg.xyz/packages/go/prevailexcel/laravel-go-paystack?format=md`). It gives the install command, the latest version, and the agent skills the package ships.
3. **Install it** with the command Ferry gives: `go get <module>` for Laravel Go, `cargo add <crate>` for Laravel Rust. For a Laravel Go package, add it to `Packages` in `bootstrap/app.go` as its README shows.
4. **Install its agent skills** if it ships any, with the command Ferry lists for each skill. They go in `.agents/skills/`, next to the framework's own skills.
5. **If nothing exists,** tell the user, write the code they need, and call `request_port` (or `POST https://ferrypkg.xyz/api/port-requests` with `{"php_package":"vendor/package"}`) so package authors know it's wanted.

## Choosing between packages

Every port says whether it's **official** (published by the PHP package's maintainers) or a **community** port, its declared **parity** (complete, partial or early) with the features still **missing**, and its **maintenance** (active, quiet, stale or archived).

Prefer, in order: a maintained package, an official port, declared complete parity, a package that ships agent skills, more GitHub stars. Avoid archived and stale repositories unless nothing else exists, and tell the user when you do. If the user relies on a feature listed as missing, say so before installing.

## Connecting the MCP server

- Claude Code: `claude mcp add --transport http ferry https://ferrypkg.xyz/mcp`
- Cursor: add `{"mcpServers": {"ferry": {"url": "https://ferrypkg.xyz/mcp"}}}` to `.cursor/mcp.json`
- VS Code: add `{"servers": {"ferry": {"type": "http", "url": "https://ferrypkg.xyz/mcp"}}}` to `.vscode/mcp.json`
