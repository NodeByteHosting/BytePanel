import { randomBytes } from "node:crypto";

import type { ModuleDefinition } from "./types";

export const bytepay: ModuleDefinition = {
  addresses: [
    {
      help: "The storefront, client area and admin panel.",
      key: "web",
      label: "Billing address",
      localPort: 3001,
      placeholder: "billing.example.com",
      service: "bytepay-frontend",
      servicePort: 3000,
    },
    {
      help: "Used by payment webhooks, sign-in and the API. Needs its own domain.",
      key: "api",
      label: "API address",
      localPort: 8080,
      placeholder: "billing-api.example.com",
      service: "bytepay-backend",
      servicePort: 8080,
    },
  ],
  admin: ({ email, name, password }) => {
    const [first = "", ...rest] = name.trim().split(/\s+/u);
    return {
      SETUP_ADMIN_EMAIL: email,
      SETUP_ADMIN_FIRST_NAME: first,
      SETUP_ADMIN_LAST_NAME: rest.join(" "),
      SETUP_ADMIN_PASSWORD: password,
    };
  },
  database: { engine: "mariadb", supportsTls: false },
  description:
    "Billing and client area. Sell products, take payments, send invoices and handle support tickets.",
  env: (ctx) => {
    const gamepanel = ctx.module("gamepanel");
    return {
      "bytepay-backend": {
        ADDR: ":8080",
        APP_KEY: ctx.secret("appKey"),
        APP_NAME: ctx.input("companyName"),
        APP_URL: ctx.url("api"),
        CACHE_STORE: "redis",
        CRON_ENABLED: "true",
        DB_DATABASE: ctx.db.name,
        DB_HOST: ctx.db.host,
        DB_PASSWORD: ctx.db.password,
        DB_PORT: String(ctx.db.port),
        DB_USERNAME: ctx.db.user,
        PANEL_API_KEY: ctx.secret("panelKey"),
        PANEL_URL: ctx.url("web"),
        REDIS_CACHE_DB: "1",
        REDIS_HOST: ctx.redisHost,
        REDIS_PORT: "6379",
        SETUP_OAUTH_CLIENT_ID: gamepanel?.secret("bytepayClientId"),
        SETUP_OAUTH_CLIENT_NAME: gamepanel && "GamePanel",
        SETUP_OAUTH_CLIENT_REDIRECT:
          gamepanel && `${gamepanel.url("web")}/api/auth/callback/bytepay`,
        SETUP_OAUTH_CLIENT_SECRET: gamepanel?.secret("bytepayClientSecret"),
        STORAGE_PATH: "/storage/app/public",
      },
      "bytepay-frontend": {
        ALLOWED_HOSTS: new URL(ctx.url("web")).hostname,
        BACKEND_PANEL_KEY: ctx.secret("panelKey"),
        BACKEND_URL: "http://bytepay-backend:8080",
        TRUST_PROXY: "true",
      },
    };
  },
  files: ["apps/bytepay"],
  id: "bytepay",
  inputs: [
    {
      group: "General",
      key: "companyName",
      label: "Company name",
      placeholder: "Example Hosting",
      required: true,
      type: "text",
    },
  ],
  name: "BytePay",
  nextApps: [{ path: "apps/bytepay/frontend", standalone: true }],
  nextSteps: (ctx) => [
    `Sign in at ${ctx.url("web")} with the admin account you entered.`,
    "Set up email and a payment gateway in the admin area. Email is off until you do.",
  ],
  releaseTag: "bytepay",
  secrets: {
    appKey: () => `base64:${randomBytes(32).toString("base64")}`,
    panelKey: () => randomBytes(32).toString("hex"),
  },
  services: (ctx) => ({
    "bytepay-backend": {
      build: {
        args: { VERSION: ctx.version },
        context: "apps/bytepay/backend",
      },
      env: "bytepay-backend",
      healthcheck: ["CMD", "/billing", "-env", "", "-health"],
      volumes: ["bytepay-storage:/storage"],
    },
    "bytepay-frontend": {
      build: { context: "apps/bytepay/frontend" },
      env: "bytepay-frontend",
      healthcheck: [
        "CMD",
        "node",
        "-e",
        "fetch('http://127.0.0.1:3000/login',{redirect:'manual'}).then(r=>process.exit(r.status<500?0:1),()=>process.exit(1))",
      ],
    },
  }),
  setup: { command: ["-setup"], service: "bytepay-backend" },
};
