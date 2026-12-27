# BytePay

NodeByte's billing platform: storefront, client area, admin panel, invoicing, payments and server provisioning.

- **Panel:** [billing.nodebyte.host](https://billing.nodebyte.host)
- **API:** `core.nodebyte.host`, with reference docs in [backend/docs/api.md](backend/docs/api.md)
- **Backend image:** `ghcr.io/nodebytehosting/bytepay-backend`

## What's in this repo

| Folder | What it is | Built with |
|---|---|---|
| [`backend/`](backend) | The API, billing logic, payment webhooks, provisioning, email, scheduled jobs and Discord bot | Go, MariaDB, Redis |
| [`frontend/`](frontend) | The storefront, client area and admin panel | Next.js, React, Tailwind CSS, Bun |

The browser only ever talks to the panel. The panel calls the backend from its server, using a shared key and the user's session.

```text
Browser ──► Panel (Next.js) ──► Backend (Go) ──► MariaDB, Redis
                                     ├──► Stripe, PayPal, Mollie
                                     ├──► Pterodactyl, Virtfusion, Alarik
                                     └──► Discord, email
```

## Features

- **Store and checkout:** products, plans, configurable options, coupons, tax, carts and free trials.
- **Billing:** invoices and PDFs, account credit, renewals, saved payment methods and refunds.
- **Provisioning:** creates, suspends, unsuspends, upgrades and terminates services through a background job queue.
- **Support:** tickets with attachments and email-to-ticket, plus a knowledge base and announcements.
- **Accounts:** two-factor login, social login, sessions, data export, browser push and an OAuth server.
- **Fraud screening:** FraudLabs Pro checks at checkout, with an admin review queue.
- **Affiliates:** referral links and rewards.
- **Discord:** a slash-command bot, account linking, DMs and staff alerts.
- **Admin:** a full admin panel and a REST API using API keys.

Production runs Stripe and PayPal, with Pterodactyl, Virtfusion and ObjectStorage (Alarik) for provisioning. Other server extensions have checkout support only and aren't fully ported.

## Getting started

You need Go 1.26, [Bun](https://bun.sh), MariaDB and Redis.

```powershell
Set-Location backend
Copy-Item .env.example .env
go run ./cmd/billing
```

```powershell
Set-Location frontend
bun install
Copy-Item .env.example .env.local
bun run dev
```

Set `PANEL_API_KEY` on the backend and the same value as `BACKEND_PANEL_KEY` on the panel. The [backend](backend/README.md) and [frontend](frontend/README.md) READMEs have the details.

## Testing

```powershell
Set-Location backend; go vet ./...; go test ./...
Set-Location frontend; bun run lint; bun run typecheck
```

CI runs these on every push and pull request, in the BytePanel monorepo's [`ci.yml`](../../.github/workflows/ci.yml).

## Documentation

| Document | Covers |
|---|---|
| [backend/DEPLOY.md](backend/DEPLOY.md) | Configuration, deployment and running without Laravel |
| [backend/docs/api.md](backend/docs/api.md) | The admin REST API |
| [backend/docs/migration-plan.md](backend/docs/migration-plan.md) | How the move from Laravel to Go was done |

## Status

The Go backend now serves production traffic. The original Laravel app stays available during the final cutover and is then retired. Until that's finished, some older extensions and edge cases still rely on it, as listed in [DEPLOY.md](backend/DEPLOY.md).

## History and licence

BytePay began in 2026 as a fork of [Paymenter](https://paymenter.org), then became its own panel and Go backend. Paymenter's MIT licence is kept in [NOTICE](NOTICE).
