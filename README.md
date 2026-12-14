# Ferry

Your Laravel packages. Across languages. [Ferry](https://ferrypkg.xyz) is the migration map from Laravel PHP to Laravel Go and Laravel Rust: look up any Composer package and see its ports in each language, whether each is official or a community port, the feature parity its author declares, and whether it's maintained. Packages built new for Laravel Go and Laravel Rust are listed too, clearly marked. Ferry finds new packages on its own.

Built with Laravel Go, server-rendered with Go templates. No Node build step.

Ferry is built for coding agents as much as for people: Laravel Go and Laravel Rust are written to be developed with agents, so Ferry gives them an MCP server, a JSON API, `llms.txt` and Markdown pages, and lists the agent skills packages ship.

## How Ferry finds packages

- **Submissions.** Anyone pastes a GitHub link on the home page. Ferry reads the repository's `go.mod` or `Cargo.toml` and lists it only if it depends on `go.laravel.com` or the `laravel-rust` crate. Applications are skipped (Laravel Go apps use the module name `app`; Laravel Rust apps set `publish = false`).
- **crates.io, every hour.** Every published crate that depends on `laravel-rust`.
- **GitHub, every hour.** Repositories tagged `laravel-go` or `laravel-go-package`, and, when `GITHUB_TOKEN` is set, every public `go.mod` that requires `go.laravel.com`.
- **Daily sync.** Stars, descriptions, licences and latest versions are refreshed from GitHub, the Go module proxy and crates.io.

- **Agent skills.** Every import reads the repository's `SKILL.md` files. Packages that ship skills are marked Agent-ready, and repositories of skills alone are listed as agent skills when they mention Laravel Go or Laravel Rust.

## Lineage

- **PHP originals.** Every PHP package has a page at `/php/{vendor}/{name}`, read from Packagist on demand and refreshed daily, showing its Go and Rust ports side by side, or a request button where there are none. Searching for a Composer name opens that page.
- **Ports.** A package counts as a port when its `ferry.json` says so, or its description or README links to Packagist, says "port of vendor/package", or links a title to the original's GitHub repository. Laravel's own packages are also recognised by product name, such as "port of Laravel Sanctum" or a repository called `laravel-sanctum-go`. After changing these rules, run `ferry:link-ports` to link packages already listed. Submitters can also name the PHP package, and you can set it by hand (below).
- **Official or community.** A port is official when its GitHub owner is the PHP package's GitHub owner or Composer vendor. Ferry works this out itself; nobody can claim it.
- **Built in.** Some PHP packages need no port because the framework does their job: Inertia, Socialite, Scout, Pennant and a few others. The list is in `support/catalog/builtin.go`. Add to it only what the framework's docs cover.
- **Use instead.** A few PHP packages are better replaced than ported, such as dompdf, whose engine is written in PHP: Ferry points to Spatie's laravel-pdf for Go and Rust. In a language with no port it says "Use instead" and plans count the package as covered; where ports exist it shows "Also consider" beside them. The list is in `support/catalog/instead.go`, one line per PHP package, and a recommendation only shows once its package is listed. The API returns it as `instead.go` and `instead.rust`, each with `advice` (`use_instead` or `also_consider`), `reason` and `package`.
- **Parity.** Port authors declare how complete a port is in `ferry.json` at the repository root:

  ```json
  { "ports": "unicodeveloper/laravel-paystack", "parity": "partial", "missing": ["Split payments"] }
  ```

  `parity` is `complete`, `partial` or `early`. A malformed file is reported on the package page rather than failing the import.
- **One port, several PHP packages.** `ports` may be a list, main package first, up to 30:

  ```json
  { "ports": ["spatie/laravel-pdf", "barryvdh/laravel-dompdf"], "parity": "partial" }
  ```

  The port shows on each package's page, in the migration map and in migration plans. `parity` and `missing` describe the main package. Ferry stores the main package in `packages.ported_from` and the rest in the `also_ports` table, synced on every import. The API gives every package a `ports` list in the same order. Official is worked out for each PHP package separately. Where a package has its own port too, Ferry lists and recommends that one first.
- **Maintenance.** Active (activity in the last 90 days), quiet (the last year), stale, or archived, from the latest push or release.

## Check your app

`/plan` takes a pasted `composer.json` and shows which packages have a port, which are built into the framework, and which have neither. The file is read to build the page and isn't stored.

## For agents

| Interface | Address |
| --- | --- |
| MCP server (Streamable HTTP, no auth) | `POST /mcp` — tools: `search_packages`, `get_package`, `find_ports`, `plan_migration`, `list_categories`, `request_port` |
| JSON API (120 requests a minute) | `GET /api/packages`, `GET /api/packages/{language}/{owner}/{name}`, `GET /api/ports?php_package=`, `GET /api/categories`, `POST /api/port-requests` |
| Lineage API | `GET /api/php/{vendor}/{name}`, `GET /api/lineage` (the whole map), `POST /api/migration-plan` with `{"composer": <composer.json>, "target": "go"}` |
| llms.txt | `/llms.txt`, `/llms-full.txt` |
| Markdown pages | any package or `/php/…` URL with `?format=md`, or `Accept: text/markdown` |
| Ferry skill | `/skills/ferry/SKILL.md` |

Connect Claude Code with `claude mcp add --transport http ferry https://ferrypkg.xyz/mcp`. The `/agents` page has setup for Cursor, VS Code and Claude.

## Running locally

You need Go 1.27+ and PostgreSQL. (Laravel Go also supports MySQL: switch `postgres.Driver` to `mysql.Driver` from `go.laravel.com/db/mysql` in `bootstrap/app.go` and use a `mysql://` `DATABASE_URL`.)

```sh
cp .env.example .env
go mod tidy
go run . key:generate
go run . migrate --seed      # creates the tables and the categories
go run . ferry:import PrevailExcel/laravel-go-paystack
go run .                      # http://localhost:8000
```

In a second terminal, run a queue worker so submissions get processed:

```sh
go run . queue:work
```

Run the tests with `go test ./...`. They need a PostgreSQL database at `DATABASE_URL`.

## Commands

| Command | What it does |
| --- | --- |
| `ferry:import <repo>...` | Lists GitHub repositories right away (URLs or `owner/name`) |
| `ferry:discover` | Runs discovery now instead of waiting for the hour |
| `ferry:hide <repo>` | Takes a package off the site; discovery won't re-list it |
| `ferry:show <repo>` | Lists a hidden package again |
| `ferry:link-ports` | Links listed packages to the PHP package their name says they port |
| `ferry:ported-from <repo> <vendor/package>` | Records which PHP package a package ports |
| `ferry:indexnow [path...]` | Pings Bing and the other IndexNow engines with every page in the sitemap, or the paths given |

## Deploying to a VPS

Ferry compiles to one binary. These steps assume Ubuntu with PostgreSQL and nginx installed (Ferry sits happily next to PHP apps), and DNS for `ferrypkg.xyz` pointing at the server. Ferry listens on `127.0.0.1:8010`, so it won't clash with PHP-FPM or other apps.

**Once, on the server:**

```sh
adduser --system --group --home /var/www/html/ferry ferry
mkdir -p /var/www/html/ferry/storage/{app,framework,logs}
sudo -u postgres createuser -P ferry && sudo -u postgres createdb -O ferry ferry
```

Create `/var/www/html/ferry/.env` from `.env.example` with:

```ini
APP_ENV=production
APP_DEBUG=false
APP_URL=https://ferrypkg.xyz
APP_KEY=            # from ./app key:generate --show
DATABASE_URL=postgres://ferry:YOUR_DB_PASSWORD@127.0.0.1/ferry
SERVER_PORT=8010
GITHUB_TOKEN=       # a token with no scopes, from github.com/settings/tokens
```

Install the services, the scheduler and the nginx site:

```sh
cp deploy/ferry.service deploy/ferry-worker.service /etc/systemd/system/
cp deploy/ferry.cron /etc/cron.d/ferry
cp deploy/nginx.conf /etc/nginx/sites-available/ferrypkg.xyz
ln -s /etc/nginx/sites-available/ferrypkg.xyz /etc/nginx/sites-enabled/
systemctl daemon-reload
systemctl enable --now ferry ferry-worker
nginx -t && systemctl reload nginx
certbot --nginx -d ferrypkg.xyz -d www.ferrypkg.xyz
```

Certbot adds HTTPS to the nginx site and renews it automatically.

**Every deploy, from your machine:**

```sh
SERVER=root@your-vps-ip ./deploy/deploy.sh
```

It runs the tests, builds for Linux, uploads the binary and `public/`, migrates, refreshes the categories, and restarts the web server and the worker.

**First launch:** after the first deploy, run `./app ferry:discover` on the server, and `./app ferry:import` for any packages you know about that discovery misses.

## Search engines and AI answers

- Every package and PHP page carries JSON-LD (SoftwareSourceCode with `isBasedOn` for ports, BreadcrumbList, ItemList, FAQPage) and shows the same questions and answers as "Quick answers" on the page.
- Landing pages answer the searches people make by name: `/go` and `/rust` ("laravel go packages"), `/{go|rust}/{category}` ("laravel rust mcp", "laravel go starter kit"), `/{go|rust}/skills` ("laravel rust skills"), and `/php/{vendor}` for a Composer vendor's ports ("spatie go"). Each has an intro, links to its neighbours, and Quick answers. Browse URLs that show the same list (`/packages?language=go&category=payments`) redirect to them with a 301, so each list has one address. A category with nothing in a language yet, and a vendor with no ports, is `noindex, follow`.
- `/robots.txt` names the AI crawlers (GPTBot, OAI-SearchBot, ClaudeBot, PerplexityBot and others) and points at `/sitemap.xml`, which lists every package, every landing page with something on it, and every PHP page with a port or a request.
- Search results and PHP pages with no port and no requests are `noindex, follow`.
- New packages are pushed to Bing and the other IndexNow engines as soon as they're listed. Set `INDEXNOW_KEY` to turn it on. After a deploy that adds or changes pages, run `./app ferry:indexnow` to ping every page in the sitemap, or `./app ferry:indexnow /go /php/spatie` for just those. Google doesn't read IndexNow: submit `/sitemap.xml` in Search Console for it.
- Package pages offer a README badge, `/badge/{language}/{owner}/{name}`, linking back to Ferry.
- Set `SEARCH_INDEXING=false` on a staging copy to keep it out of search engines.

## Sponsor

Ferry is free and independent. If it saves you or your team time, [sponsor it on GitHub](https://github.com/sponsors/PrevailExcel). Sponsorship never changes how packages are ranked.

## Licence

MIT.
