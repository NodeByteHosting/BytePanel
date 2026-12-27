# BytePay panel

NodeByte's billing panel (client area + admin), built with Next.js on the same stack and design system as [nodebyte.host](../../nodebyte.host). The [BytePay backend](../backend) is the billing engine: this app never touches the database and talks to the backend's client API from the server only.

## How it fits together

```
Browser ──► Panel (Next.js) ──► Backend /api/v1/client/*
```

- The browser only talks to this app. The backend's session token is held in an httpOnly cookie and attached server-side.
- Every request to the backend carries `X-Panel-Key` (shared secret) plus the end user's IP, user agent and origin, so rate limits, the "active sessions" list and email links reflect the real user and domain.
- Panel logins are ordinary user sessions: they show up in (and can be revoked from) the user's sessions, and follow the same idle / "remember me" expiry.

## Development

Requirements: [Bun](https://bun.sh) (or Node 22+), and a running [backend](../backend).

1. In the backend's env, set a shared key and the panel's address:

   ```env
   PANEL_API_KEY=<openssl rand -hex 32>
   PANEL_URL=http://localhost:3000
   ```

2. Here, create `.env.local` from `.env.example`:

   ```env
   BACKEND_URL=http://localhost:8080     # wherever the backend is served
   BACKEND_PANEL_KEY=<same key>
   ALLOWED_HOSTS=                         # empty = any host in development
   ```

3. Install and run:

   ```bash
   bun install
   bun dev
   ```

| Script | |
|---|---|
| `bun dev` | Development server |
| `bun run build` / `bun start` | Production build / server (`output: 'standalone'`) |
| `bun run lint` | ESLint |
| `bun run typecheck` | TypeScript |

## Domains

Nothing is tied to one domain. `billing.nodebyte.host` is the primary host, but any domain pointed at the deployment works:

- Cookies are host-only (`__Host-` prefixed over HTTPS), so each domain has its own login.
- Links in emails (password reset, email verification) use the domain the user is on, **if** it is listed in `ALLOWED_HOSTS` (exact names or `*.example.com`). Otherwise they fall back to the backend's `PANEL_URL`. The allow-list keeps a spoofed `Host` header from producing reset links to someone else's domain.
- Behind a reverse proxy (Traefik, Caddy, Cloudflare…) set `TRUST_PROXY=true` so the client IP and scheme come from `X-Forwarded-*` / `CF-Connecting-IP`.

## Layout

```
app/
  (auth)/            login, two-factor, register, password reset, email verification + server actions
  (panel)/           authenticated area (sidebar shell, dashboard, …)
  auth/expired/      clears a dead session cookie, then back to login
packages/
  core/lib/server/   Backend client, session cookies, request context, auth helpers (server-only)
  core/types/        API response types
  i18n/              locale config + next-intl request config
  ui/components/     UI kit copied from nodebyte.host (ui/), plus auth/ and panel/ components
messages/            translations; en.json is the source of truth
proxy.ts             redirects visitors without a session to /login
```

## Translations

All UI text goes through `next-intl` (`useTranslations` / `getTranslations`); never hard-code strings in components. English (`messages/en.json`) is the only locale for now. To add one, add its code to `packages/i18n/config.ts` and create `messages/<code>.json`; missing keys fall back to English. The locale is cookie-based (`NEXT_LOCALE`, shared with nodebyte.host), so URLs stay locale-free.

## UI kit

`packages/ui/components/ui/*`, `app/globals.css` (tokens + all themes) and the theme toggle are copied from nodebyte.host on purpose (no shared package). Theme choice uses the same `theme` cookie as the site.

## License

AGPL-3.0-only
