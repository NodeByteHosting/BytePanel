import { randomBytes, randomUUID } from "node:crypto";

import type { DatabaseConnection, ModuleDefinition } from "./types";

const postgresUrl = (db: DatabaseConnection) => {
  const encode = (value: string) =>
    encodeURIComponent(value).replaceAll("'", "%27");
  return `postgresql://${encode(db.user)}:${encode(db.password)}@${db.host}:${db.port}/${encode(db.name)}?sslmode=${db.tls ? "require" : "disable"}`;
};

export const gamepanel: ModuleDefinition = {
  addresses: [
    {
      key: "web",
      label: "Panel address",
      localPort: 3000,
      placeholder: "panel.example.com",
      service: "gamepanel",
      servicePort: 3000,
    },
  ],
  database: { engine: "postgres", supportsTls: true },
  description:
    "The game server control panel. Create servers, manage files, consoles, backups and schedules.",
  env: (ctx) => {
    const bytepay = ctx.module("bytepay");
    const url = postgresUrl(ctx.db);
    return {
      gamepanel: {
        BETTER_AUTH_SECRET: ctx.secret("auth"),
        BETTER_AUTH_URL: ctx.url("web"),
        BYTEPAY_API_URL: bytepay?.url("api") ?? ctx.input("bytepayApiUrl"),
        BYTEPAY_CLIENT_ID: bytepay
          ? ctx.secret("bytepayClientId")
          : ctx.input("bytepayClientId"),
        BYTEPAY_CLIENT_SECRET: bytepay
          ? ctx.secret("bytepayClientSecret")
          : ctx.input("bytepayClientSecret"),
        BYTEPAY_URL: bytepay?.url("web") ?? ctx.input("bytepayUrl"),
        DATABASE_URL: url,
        DATABASE_URL_UNPOOLED: url,
        REDIS_URL: `redis://${ctx.redisHost}:6379/0`,
        S3_ACCESS_KEY_ID: ctx.input("s3AccessKeyId"),
        S3_BUCKET: ctx.input("s3Bucket"),
        S3_ENDPOINT: ctx.input("s3Endpoint"),
        S3_REGION: ctx.input("s3Region"),
        S3_SECRET_ACCESS_KEY: ctx.input("s3SecretAccessKey"),
        SMTP_FROM: ctx.input("smtpFrom"),
        SMTP_HOST: ctx.input("smtpHost"),
        SMTP_PASS: ctx.input("smtpPass"),
        SMTP_PORT: ctx.input("smtpPort"),
        SMTP_USER: ctx.input("smtpUser"),
      },
    };
  },
  
  // The agent is deliberately not here: it runs on game nodes, not with the
  // web products, and has its own install.
  files: [
    ".dockerignore",
    ".npmrc",
    "Dockerfile",
    "LICENSE",
    "apps/web",
    "bun.lock",
    "bunfig.toml",
    "package.json",
    "packages",
    "patches",
    "turbo.json",
  ],
  id: "gamepanel",
  inputs: [
    { group: "Email (SMTP)", key: "smtpHost", label: "Host", type: "text" },
    {
      group: "Email (SMTP)",
      key: "smtpPort",
      label: "Port",
      placeholder: "587",
      type: "number",
    },
    { group: "Email (SMTP)", key: "smtpUser", label: "Username", type: "text" },
    {
      group: "Email (SMTP)",
      key: "smtpPass",
      label: "Password",
      type: "password",
    },
    {
      group: "Email (SMTP)",
      key: "smtpFrom",
      label: "From address",
      type: "email",
    },
    {
      group: "File storage (S3, for avatars)",
      key: "s3Endpoint",
      label: "Endpoint",
      type: "url",
    },
    {
      group: "File storage (S3, for avatars)",
      key: "s3Region",
      label: "Region",
      placeholder: "us-east-1",
      type: "text",
    },
    {
      group: "File storage (S3, for avatars)",
      key: "s3Bucket",
      label: "Bucket",
      type: "text",
    },
    {
      group: "File storage (S3, for avatars)",
      key: "s3AccessKeyId",
      label: "Access key ID",
      type: "text",
    },
    {
      group: "File storage (S3, for avatars)",
      key: "s3SecretAccessKey",
      label: "Secret access key",
      type: "password",
    },
    {
      group: "BytePay on another server",
      help: "Leave these empty when BytePay is installed here; it is connected for you.",
      key: "bytepayUrl",
      label: "Billing address",
      type: "url",
    },
    {
      group: "BytePay on another server",
      key: "bytepayApiUrl",
      label: "API address",
      type: "url",
    },
    {
      group: "BytePay on another server",
      key: "bytepayClientId",
      label: "OAuth client ID",
      type: "text",
    },
    {
      group: "BytePay on another server",
      key: "bytepayClientSecret",
      label: "OAuth client secret",
      type: "password",
    },
  ],
  name: "GamePanel",
  nextApps: [{ path: "apps/web", standalone: false }],
  nextSteps: (ctx) => [
    `Open ${ctx.url("web")} and sign up now. The first account becomes the super admin.`,
    ...(ctx.module("bytepay")
      ? [
          "To bill through BytePay, choose it in GamePanel under Admin > Settings > Billing and generate an API key, then add a BytePanel server with that key in BytePay.",
        ]
      : []),
    "Install the agent on each machine that will run game servers. It is separate from this installer.",
  ],
  releaseTag: "panel",
  secrets: {
    auth: () => randomBytes(32).toString("hex"),
    bytepayClientId: () => randomUUID(),
    bytepayClientSecret: () => randomBytes(20).toString("hex"),
  },
  services: (ctx) => ({
    gamepanel: {
      build: {
        args: { BYTEPANEL_COMMIT_SHA: ctx.commit },
        context: ".",
      },
      env: "gamepanel",
      healthcheck: [
        "CMD",
        "node",
        "-e",
        "fetch('http://127.0.0.1:3000/sign-in',{redirect:'manual'}).then(r=>process.exit(r.status<500?0:1),()=>process.exit(1))",
      ],
    },
  }),
};
