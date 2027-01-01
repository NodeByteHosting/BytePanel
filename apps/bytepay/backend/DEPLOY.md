# Deploying the BytePay backend

The Go backend replaces the Laravel billing API (`nodebyte-billing`) one route group at a time. It can run in two ways:

- **Alongside Laravel** (now). Go answers `core.nodebyte.host`, serves the route groups it has taken over, and proxies everything else to Laravel on a private address. Both apps share the same MariaDB database.
- **Standalone** (later). Once nothing is handed to Laravel any more, Laravel is switched off and Go runs on its own.

Both modes run the same binary. The only difference is whether `LARAVEL_UPSTREAM` is set.

## How the pieces fit

```
                       ┌──────────────────────────────┐
 panel (Next.js) ───►  │  Go backend :8080            │
 browsers, webhooks    │  core.nodebyte.host          │
                       │                              │
                       │  ported route?  ── yes ──► Go handler ──┐
                       │        │                                │
                       │        no                               │  same DB
                       │        ▼                                │
                       │  proxy ───────────────────► Laravel ────┤
                       └──────────────────────────────┘ (private)│
                                         ▲                       ▼
                     POST /api/internal/events            MariaDB
                     (event bridge, private only)
```

- Anything Go doesn't serve is proxied unchanged to Laravel. That includes OAuth callbacks, the PayPal webhook, extension routes and the old web pages. The Stripe webhook (`POST /extensions/stripe/webhook`) is in the `webhooks` group; in `go` mode Go records payment-intent and fee events itself and hands subscription and billing-agreement events to Laravel.
- Some Go handlers send a single request on to Laravel when they hit something that isn't ported yet. Examples: a product with a server extension, an upload with attachments, checkout while FraudLabsPro is enabled. `/healthz` counts these as `deferred`.
- After a write, Go posts to Laravel's `POST /api/internal/events` (the event bridge). Laravel then fires its usual model events, listeners, emails, Discord notifications and jobs. The Go router never forwards `/api/internal/*` from outside, so the bridge can only be reached on the private network.

The [BytePanel installer](../../installer/README.md) sets up new installs in standalone mode for you. This guide is for doing it by hand, and for moving from Laravel.

## Requirements

- MariaDB 10.11 or later. Alongside Laravel, use the database Laravel already uses; Go doesn't change its tables. For a new standalone install, see [New installs](#new-installs).
- Docker, or Go 1.26 to build the binary yourself.
- Alongside Laravel: the Laravel app with `EventBridgeController` and the `/api/internal/events` route. Both are in `nodebyte-billing` from this migration onward.

## Configuration

Go reads environment variables. It also reads a `.env` file, which you can choose with `-env path`; the Docker image runs with `-env ""`, so it uses the environment only. [.env.example](.env.example) lists them all.

| Variable | Required | Notes |
|---|---|---|
| `ADDR` | no | Listen address. Default `:8080`. |
| `APP_KEY` | yes | Must be **exactly** Laravel's `APP_KEY`, `base64:` prefix included. Go uses it to read encrypted columns (2FA secrets, extension settings) and to sign and check URLs such as email verification links. |
| `APP_URL` | yes | Public URL, for example `https://core.nodebyte.host`. Used for storage and image URLs. |
| `APP_NAME` | no | Shown in the client config. Default `BytePay`. |
| `PANEL_API_KEY` | yes | Must equal Laravel's `PANEL_API_KEY`. The panel sends it as `X-Panel-Key`. |
| `PANEL_URL` | yes | Base URL of the client panel, for example `https://billing.nodebyte.host`. Password reset and email verification links point here when a request has no `X-Panel-Origin` header. Without it, those two endpoints are handed to Laravel. |
| `LARAVEL_UPSTREAM` | alongside only | Private URL of Laravel, for example `http://nodebyte-billing:80`. **Leave it empty only for standalone.** |
| `ROUTE_MODES` | no | Which route groups Go serves. See [Rolling out route groups](#rolling-out-route-groups). |
| `BRIDGE_KEY` | alongside only | A long random string. Set the same value in Laravel's `.env` as `BRIDGE_KEY`. If it's empty, Go sends no bridge calls and Laravel's endpoint returns 404. |
| `SESSION_LIFETIME` | no | Minutes. Use the same value as Laravel. Default `120`. |
| `SETTINGS_TTL` | no | Seconds Go caches the `settings` table. Default `60`. Lower it if settings change often during the migration. |
| `STORAGE_PATH` | no | Laravel's public storage directory (`storage/app/public`), mounted into the Go container. Go reads the invoice logo from it, and serves ticket attachments from its parent (`storage/app`), so mount the whole `storage/app` directory and point `STORAGE_PATH` at its `public` folder. Without it, invoice PDFs use the default logo and attachment downloads go to Laravel. |
| `CRON_ENABLED` | no | `true` runs the scheduler in Go: every minute the heartbeat and free-trial suspension and termination, every five minutes the ticket email import (IMAP), at midnight the Discord expiry reminders, and the daily cron job (renewal invoices, credit auto-pay and saved-method charges, cancelling stale orders, suspensions, terminations, closing replied tickets, pruning notifications) at the `cronjob_time` setting. Only one instance runs it at a time (MySQL `GET_LOCK`), and a run missed while Go was down is caught up the same day. **Stop Laravel's scheduler (`php artisan schedule:run`) entirely before turning this on**, or both will invoice, suspend and import ticket emails. Laravel's `app:telemetry` (usage reports to Paymenter) is intentionally not ported. `billing -cron` runs it once by hand. |
| `JOBS_SYNC` | no | `true` runs provisioning jobs inline instead of on Go's queue. Only the parity suite uses it, to match Laravel's `sync` queue. In production Go's queue worker (the `bytepay_jobs` table) runs create, suspend, unsuspend, terminate and upgrade jobs, and records failures in `failed_jobs` so they show on the admin failed-jobs page. Jobs for server extensions Go hasn't ported are handed to Laravel's queue through the bridge. |
| `MAIL_MAILER` | no | `smtp` (the default) sends through the mail settings in the admin panel. `array` or `log` renders and logs every email but sends nothing, which the parity suite and staging use. |
| `PUSH_FROM_GO` | no | `true` makes Go send browser push notifications itself (VAPID keys from the settings, the same payload as Laravel's `NotificationCreatedListener`, expired subscriptions removed) instead of handing every new notification to Laravel through the bridge. Turn it on together with `GO_MAILER_URL`, or after it. |
| `CACHE_STORE` | yes in production | Set to `redis` to share Laravel's cache. Go keeps 2FA login challenges, used 2FA codes, PayPal saved-method setup tokens and affiliate visit counts there, under the same keys as Laravel. Anything else keeps them in memory, which only works with a single Go instance and no Laravel handling the same flows. |
| `REDIS_URL`, `REDIS_HOST`, `REDIS_PORT`, `REDIS_USERNAME`, `REDIS_PASSWORD`, `REDIS_CACHE_DB` | with Redis | The same values as Laravel's `cache` Redis connection. `REDIS_CACHE_DB` defaults to `1`, as in Laravel. |
| `REDIS_PREFIX`, `CACHE_PREFIX` | with Redis | Must match Laravel's, or the two apps won't see each other's entries. When unset they are derived from `APP_NAME` the way Laravel does (`<slug>_database_` and `<slug>_cache_`), so either set them to Laravel's values or give Go the same `APP_NAME` as Laravel. |
| `STRIPE_API_BASE` | no | Stripe API host. Defaults to `https://api.stripe.com`; only the parity suite changes it. Laravel reads the same variable. |
| `PAYPAL_API_BASE` | no | PayPal API host override, for the parity suite only. Leave it empty in production so test mode picks sandbox or live. |
| `DB_HOST`, `DB_PORT`, `DB_DATABASE`, `DB_USERNAME`, `DB_PASSWORD` | yes | Same database as Laravel. |
| `DB_TIMEZONE` | no | Timezone the DB connection reads timestamps in. Default `UTC`. |
| `EVENTS_IN_GO` | no | `true` runs Laravel's model-event listeners in Go instead of replaying them on Laravel through the bridge: invoice, order, cancellation, ticket and login emails, the paid-invoice snapshot, affiliate signups, orders and rewards, immediate cancellations, the free-trial upgrade hook, browser push and Discord DMs. Always on when `LARAVEL_UPSTREAM` is empty. DiscordNotifications staff webhooks move to Go with this switch too, and their links point at the panel's admin pages. Turn it on only once Laravel's own writes have stopped for the groups involved, or listeners run twice. |
| `PASSPORT_KEY_PATH` | no | Directory holding `oauth-private.key` and `oauth-public.key` (Laravel's `storage/` folder). Defaults to two levels above `STORAGE_PATH`. `PASSPORT_PRIVATE_KEY`/`PASSPORT_PUBLIC_KEY` override the files, as in Laravel. |
| `MOLLIE_API_BASE` | no | Mollie API host override. Defaults to `https://api.mollie.com`. |
| `LOG_LEVEL` | no | `debug` logs every shadow match. Default `info`. |

To generate a bridge key, run `openssl rand -hex 32`.

## Deploying alongside Laravel

### 1. Prepare Laravel

1. Deploy the current `nodebyte-billing`, which contains the event bridge.
2. Add `BRIDGE_KEY=<the same value as Go>` to Laravel's `.env`, then run `php artisan config:cache`.
3. Make Laravel reachable **only** on the private network, for example on the Docker network or by binding it to `127.0.0.1`. The public hostname moves to Go.
4. Keep running Laravel's queue workers (`php artisan queue:work`) and its scheduler (`php artisan schedule:run` every minute) until Go takes over the cron (`CRON_ENABLED`) and email (step 5).
5. To send email from Go, add `GO_MAILER_URL=<Go's private address, e.g. http://bytepay-backend:8080>` to Laravel's `.env` and run `php artisan config:cache`. Every customer and staff notification is then rendered and sent by Go, which writes `email_logs` and in-app notifications and hands the push back to Laravel. If Go can't be reached or refuses a notification, Laravel logs a warning and sends it itself. Remove the line to go back.

Laravel already trusts `X-Panel-Client-IP` and `X-Panel-User-Agent` from the panel. Go forwards those headers untouched, along with `X-Forwarded-For`, `X-Forwarded-Host` and `X-Forwarded-Proto`.

### 2. Run Go

CI publishes the image to `ghcr.io/nodebytehosting/bytepay-backend` on pushes to `master` and `develop` and on `v*` tags. Tags are the branch name, `sha-<commit>`, `latest` for `master`, and the version for releases. Each image carries an SBOM and build provenance, and `/api/v1/client/admin/system` reports the commit or tag it was built from. Pulling needs a token with `read:packages` while the package is private.

To build it yourself, from the repository root:

```sh
docker build -t bytepay-backend backend
```

An example `docker-compose.yml` next to the existing Laravel service:

```yaml
services:
  bytepay-backend:
    image: bytepay-backend
    restart: unless-stopped
    env_file: ./bytepay-backend.env
    environment:
      LARAVEL_UPSTREAM: http://nodebyte-billing:80
      ROUTE_MODES: "*:shadow"
    ports:
      - "127.0.0.1:8080:8080"
    depends_on:
      - nodebyte-billing
```

Without Docker:

```sh
cd backend
go build -o billing ./cmd/billing
./billing -env /etc/bytepay/backend.env
```

### 3. Point the hostname at Go

Change your reverse proxy (nginx, Caddy, Traefik, or a Cloudflare tunnel) so `core.nodebyte.host` goes to Go on port 8080 instead of Laravel. Keep TLS at the proxy. Go uses `X-Forwarded-Proto` to tell Laravel the original scheme.

nginx example:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    client_max_body_size 64m;
}
```

With `ROUTE_MODES` empty, every request still reaches Laravel through Go. Make this change first, confirm the site behaves exactly as before, and only then start moving route groups.

### Rolling out route groups

`ROUTE_MODES` is a comma-separated list of `group:mode` pairs. `*` sets the default for every group not listed.

| Mode | What happens |
|---|---|
| `laravel` | Default. Requests go straight to Laravel. |
| `shadow` | Laravel answers. For `GET` requests, Go also runs its handler in the background and logs any difference as `shadow mismatch`. Writes go to Laravel only. |
| `go` | Go answers. Requests a Go handler can't serve yet are passed to Laravel one at a time and counted as `deferred`. |

A typical rollout:

1. Set `ROUTE_MODES=*:shadow` and leave it for a few days. Watch the logs for `shadow mismatch`, and watch `/healthz`.
2. Move clean groups to Go one at a time, for example: `ROUTE_MODES=*:shadow,catalog:go,store:go,knowledgebase:go`.
3. Move write-heavy groups (`checkout`, `cart`, `account`, `admin-*`) once the parity suite passes for them (`scripts/parity.ps1`, see [docs/migration-plan.md](docs/migration-plan.md)).

The route groups are: `account`, `announcements`, `auth`, `cart`, `catalog`, `checkout`, `config`, `dashboard`, `free-trials`, `invoices`, `knowledgebase`, `looking-glass`, `notifications`, `services`, `store`, `tickets`, `webhooks`, `storage` (the ObjectStorage file browser, keys and bucket settings; Go serves servers set to the Alarik provider and hands any other provider to Laravel), `invoice-pdf` (Go draws invoice PDFs itself with the same design; they can never byte-match DomPDF, so shadow mode would always report a mismatch here, and this group is best switched straight to `go` after a visual check), `internal-mail` is always served by Go and only answers Laravel's forwarded notifications (it needs `BRIDGE_KEY`), `legacy-redirects` (the old Laravel web URLs such as `/invoices/5`, redirected to the panel), `oauth` (the OAuth server: `/oauth/token`, `/api/oauth/token`, `/api/me` and the panel's authorize screen), `discord` (the Discord bot's interactions endpoint), `api-docs` (`/docs/api` and `/docs/api.json`, always served by Go; see [docs/api.md](docs/api.md)), plus the admin groups `admin-settings`, `admin-system`, `admin-extensions`, `admin-oauth-clients`, `admin-affiliates`, `admin-api` (the API-key REST API under `/api/v1/admin`), `admin-api-keys` (the API key screens), `admin-billing-settings`, `admin-cancellations`, `admin-catalog`, `admin-configuration`, `admin-content`, `admin-coupons`, `admin-cron`, `admin-dashboard`, `admin-free-trials`, `admin-invoices`, `admin-logs`, `admin-looking-glass`, `admin-orders`, `admin-roles`, `admin-services`, `admin-tickets` and `admin-users`.

**Rolling back** a group means setting it back to `laravel` or `shadow` and restarting Go. Laravel never stopped running and the database is shared, so nothing needs migrating either way.

### Health and logs

`GET /healthz` reports, for each group, its current mode and these counters since start: `go`, `laravel`, `matched`, `mismatch` and `deferred`. Use it for your load balancer's health check (it always returns 200 while Go is up) and to see how much traffic still needs Laravel.

Go writes JSON logs to stdout. Lines worth alerting on:

- `shadow mismatch`: a GET answered differently by Go and Laravel.
- `event bridge failed`: Go saved a write but couldn't tell Laravel. The data is correct, but a listener may not have run (for example an email or Discord message wasn't sent). Check `BRIDGE_KEY` and that Laravel is reachable.
- `laravel upstream failed`: Laravel is down or unreachable. Proxied routes return 502 `upstream_unavailable`.

### Running more than one Go instance

Instances don't need to share anything except the database. Sessions, carts and settings all live in MariaDB. Two things are per instance:

- **Rate limits** are kept in memory, so with N instances a client can make up to N times the limit. Laravel and Go also count separately, so a client can get up to twice the limit while a group is being moved.
- **Settings** are cached for `SETTINGS_TTL` seconds, so a change can take that long to reach every instance.

### Database migrations

Laravel still owns the schema. Run `php artisan migrate` as you do today. Deploy migrations before a Go release that relies on them; Go only reads and writes columns that already exist.

## Staging rehearsal

A staging copy of the production database still holds real customers, real saved cards and real server panel credentials. Before starting anything on it:

1. **Stop outbound effects.** Set `MAIL_MAILER=log` in Laravel's `.env` and `MAIL_MAILER=log` for Go. Switch the Stripe and PayPal gateways to their test keys in the admin panel (or point `STRIPE_API_BASE`/`PAYPAL_API_BASE` at a sandbox). Point every server row (Pterodactyl, Virtfusion, ObjectStorage) at a staging panel, or disable the products, before any job or cron runs. Leave `CRON_ENABLED` off and Laravel's scheduler stopped until that's done.
2. **Migrate.** `php artisan migrate --force` adds the `bytepay_jobs` table, the `staff_ticket_message` template and the login-notification link fix.
3. **Wire the apps.** Same `APP_KEY`, `PANEL_API_KEY` and `BRIDGE_KEY` in both. Go gets the same Redis as Laravel (`CACHE_STORE=redis`, `REDIS_HOST`/`REDIS_PORT`/`REDIS_PASSWORD`, `REDIS_CACHE_DB`, `REDIS_PREFIX`, `CACHE_PREFIX`) so 2FA challenges, PayPal setup tokens and throttles are shared, plus `STORAGE_PATH` and `PANEL_URL=https://billing.<staging host>`.
4. **Shadow first.** `ROUTE_MODES=*:shadow,invoice-pdf:go`. Click through the panel as a customer and as staff, then search Go's logs for `shadow mismatch`, `event bridge failed` and `go mailer`.
5. **Go mode.** `ROUTE_MODES=*:go`. Run a full purchase with a test card, a renewal (`billing -cron` once), a suspension and an unsuspension, a ticket reply each way, a saved-card payment and a refund. `/healthz` shows what was still deferred to Laravel.
6. **Background work.** Remove `app:cron-job` from Laravel's scheduler and set `CRON_ENABLED=true`. Set `GO_MAILER_URL` in Laravel and confirm `email_logs` rows still appear (with `MAIL_MAILER=log` nothing leaves the server).

For production, repeat steps 2 to 6 with real mail and gateway settings.

## New installs

`billing -setup` prepares an empty database: it loads the base schema and default data, and creates the OAuth keys in the storage folder. It is safe to run before every start. It leaves a database that is already in use alone, and refuses one that belongs to something else.

These variables are optional, and only read by `-setup`:

| Variable | Notes |
|---|---|
| `SETUP_ADMIN_EMAIL`, `SETUP_ADMIN_PASSWORD`, `SETUP_ADMIN_FIRST_NAME`, `SETUP_ADMIN_LAST_NAME` | Creates the first admin. Ignored once any admin exists. |
| `SETUP_OAUTH_CLIENT_ID` (a UUID), `SETUP_OAUTH_CLIENT_SECRET`, `SETUP_OAUTH_CLIENT_NAME`, `SETUP_OAUTH_CLIENT_REDIRECT` | Registers another product, such as GamePanel, to sign users in with BytePay. |

`billing -health` checks a running service and exits with 0 or 1, for container health checks.

### Regenerating the base schema

`internal/setup/schema.sql` comes from the Laravel app's migrations and seeders. While Laravel still owns the schema, regenerate it whenever a migration is added there. In the Laravel app, against an empty throwaway MariaDB database and with `DB_COLLATION=utf8mb4_unicode_ci`:

```sh
php artisan migrate --seed --force
mariadb-dump --no-tablespaces --skip-comments --skip-add-drop-table --skip-add-locks \
  --skip-disable-keys --skip-extended-insert --complete-insert --default-character-set=utf8mb4 <database> \
  | sed -e '/enable the sandbox mode/d' -e "/'app_url'/d" -e 's/Paymenter/BytePay/g' -e 's/ AUTO_INCREMENT=[0-9]*//'
```

Keep the comment at the top of the file. `go test ./internal/setup` checks the result; set `SETUP_TEST_DB` to also load it into an empty database. New installs only: databases that already exist still need the migration itself.

## Running standalone (later)

Standalone means Laravel is gone. Don't switch until all of these are true:

- **Nothing is deferred.** In `/healthz`, every group shows `deferred: 0` and `laravel: 0` over a representative period, such as a full billing cycle that includes the daily cron and a month of renewals.
- **Everything is in `go` mode** with no mismatches.
- **Events and the cron have run in Go.** `EVENTS_IN_GO=true` and `CRON_ENABLED=true` have been on through at least one daily cron, with Laravel's scheduler and queue workers stopped. Running both at once sends duplicate emails and bills twice.
- **Laravel's migrations are all applied.** Its container runs `php artisan migrate --seed --force` on every start, so the latest Laravel deploy has to have started cleanly. Go creates no tables on an existing database, so later schema changes are applied by hand.
- **Uploads are on a volume Go can read.** Laravel's `storage/app` has to be on a persistent volume mounted on Go, with `STORAGE_PATH` pointing at its `public` folder. In standalone, Go serves `/storage/` from there, replacing Laravel's nginx.
- **OAuth keys are available to Go**, through `PASSPORT_PRIVATE_KEY` and `PASSPORT_PUBLIC_KEY`, or `oauth-private.key` and `oauth-public.key` in `PASSPORT_KEY_PATH`. Keep them outside the `public` folder.

Without Laravel, these return `503 laravel_required`: server extensions other than Pterodactyl, Virtfusion and ObjectStorage (Alarik), gateways other than Stripe, PayPal and Mollie, Stripe and PayPal subscription events, retrying a failed job Laravel queued, custom-property validation rules Go doesn't evaluate, and a few malformed inputs the panel never sends.

### Switching over

1. Stop sending bridge calls. Remove `BRIDGE_KEY` from Go's environment, or leave it set; without an upstream it isn't used.
2. Remove `LARAVEL_UPSTREAM` from Go's environment. `ROUTE_MODES` is ignored in standalone; every group is served by Go.
3. Restart Go. It logs `running standalone` at startup, and `/healthz` reports `"standalone": true`. It also logs `standalone configuration problem` for each of `PANEL_URL`, `STORAGE_PATH`, `CRON_ENABLED` and `CACHE_STORE=redis` that's missing.
4. Stop Laravel's web server.
5. Keep the Laravel deployment available but stopped for a while, so you can switch back.

In standalone mode:

- **Unknown paths** return 404 with Laravel's usual message.
- **Any request a Go handler would have passed to Laravel** returns `503 {"code": "laravel_required"}` and logs `request needs laravel in standalone mode`. If you see that line, something isn't ported yet: either switch back or port it.

### Switching back

Set `LARAVEL_UPSTREAM` again, restart Go, and start Laravel's web server, workers and scheduler. The database is shared and unchanged, so traffic picks up where it left off.

## Security checklist

- Laravel isn't reachable from the internet. Only Go is.
- `APP_KEY`, `PANEL_API_KEY` and `BRIDGE_KEY` are the same in both apps, stored as secrets, and not committed.
- `BRIDGE_KEY` is long and random. Anyone who can reach Laravel's private address with it can replay allowlisted model events.
- When you rotate `APP_KEY`, rotate it in both apps at the same time. Go can't read data encrypted with a key it doesn't have.
