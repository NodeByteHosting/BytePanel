import { describe, expect, test } from "bun:test";

import { MODULES } from "../modules";
import { listModuleFiles } from "../src/files";
import {
  contextFor,
  envFiles,
  renderCaddyfile,
  renderCompose,
  renderEnv,
} from "../src/render";
import { planChanges, toOrigin } from "../src/request";
import { emptyState } from "../src/state";
import type { State } from "../src/state";
import {
  bytepayRequest,
  gamepanelRequest,
  requestFor,
  VERSION,
} from "./helpers";

const plan = (
  modules: Parameters<typeof requestFor>[0],
  state: State = emptyState(),
  mode?: "builtin" | "own"
) => planChanges(state, requestFor(modules, mode), VERSION);

/** What applying a plan does to its state. */
const finish = (state: State): State => {
  for (const module of Object.values(state.modules)) {
    if (module.status === "pending") {
      Object.assign(module, {
        setupDone: true,
        status: "installed",
        version: VERSION,
      });
    }
  }
  return state;
};

const installed = (modules: Parameters<typeof requestFor>[0]): State => {
  const { problems, state } = plan(modules);
  expect(problems).toEqual([]);
  return finish(state);
};

const services = (state: State) =>
  (
    Bun.YAML.parse(renderCompose(state, "abc")) as {
      services: Record<string, { ports?: string[] }>;
    }
  ).services;

const both = { bytepay: bytepayRequest(), gamepanel: gamepanelRequest() };

describe("planning", () => {
  test("installs only what was chosen", () => {
    const { actions, state } = plan({ gamepanel: gamepanelRequest() });
    expect(actions.map((a) => a.text)).toEqual([`Install GamePanel ${VERSION}`]);
    expect(Object.keys(services(state)).toSorted()).toEqual([
      "caddy",
      "gamepanel",
      "gamepanel-db",
      "redis",
    ]);
    expect(envFiles(state, "").gamepanel?.BYTEPAY_URL).toBeUndefined();
  });

  test("connects GamePanel and BytePay when both are installed", () => {
    const files = envFiles(installed(both), "");
    expect(files.gamepanel?.BYTEPAY_URL).toBe("https://billing.example.com");
    expect(files.gamepanel?.BYTEPAY_CLIENT_ID).toBe(
      files["bytepay-backend"]?.SETUP_OAUTH_CLIENT_ID
    );
    expect(files["bytepay-backend"]?.SETUP_OAUTH_CLIENT_REDIRECT).toBe(
      "https://panel.example.com/api/auth/callback/bytepay"
    );
    expect(files["bytepay-frontend"]?.BACKEND_PANEL_KEY).toBe(
      files["bytepay-backend"]?.PANEL_API_KEY
    );
  });

  test("never saves the admin password", () => {
    const { admins, state } = plan(both);
    expect(admins.bytepay?.password).toBe("correct horse battery");
    expect(JSON.stringify(state)).not.toContain("correct horse battery");
  });

  test("refuses to share a database between different engines", () => {
    const { problems } = plan({
      ...both,
      bytepay: bytepayRequest({
        database: { mode: "shared", with: "gamepanel" },
      }),
    });
    expect(problems.map((p) => p.path)).toEqual(["bytepay.database"]);
    expect(problems[0]?.message).toContain("different database systems");
  });

  test("keeps secrets and data settings when a module is removed and restored", () => {
    const before = installed(both);
    const removed = plan(
      { ...both, bytepay: bytepayRequest({ enabled: false }) },
      before
    );
    expect(removed.actions.map((a) => a.kind)).toEqual(["remove"]);
    expect(services(removed.state)["bytepay-backend"]).toBeUndefined();
    expect(services(removed.state)["bytepay-db"]).toBeUndefined();
    expect(envFiles(removed.state, "").gamepanel?.BYTEPAY_URL).toBeUndefined();

    const back = plan(both, finish(removed.state));
    expect(back.actions.map((a) => a.kind)).toEqual(["restore"]);
    expect(back.state.modules.bytepay?.secrets).toEqual(
      before.modules.bytepay?.secrets ?? {}
    );
    expect(back.state.databases).toEqual(before.databases);
  });

  test("won't move a database that has data", () => {
    const external = {
      host: "db.example.com",
      mode: "external",
      name: "panel",
      password: "p",
      port: 5432,
      tls: true,
      user: "panel",
    } as const;
    const { problems } = plan(
      { gamepanel: gamepanelRequest({ database: external }) },
      installed({ gamepanel: gamepanelRequest() })
    );
    expect(problems.map((p) => p.path)).toEqual(["gamepanel.database"]);
  });

  test("its own database can have a chosen name, user and password", () => {
    const own = (change: { name?: string; password?: string; user?: string }) =>
      gamepanelRequest({ database: { mode: "own", ...change } });
    const chosen = { name: "my_panel", password: "p@ss/w:rd#$?\\x", user: "pat" };
    const before = installed({ gamepanel: own(chosen) });
    const url = new URL(envFiles(before, "").gamepanel?.DATABASE_URL ?? "");
    expect(url.pathname).toBe("/my_panel");
    expect(url.username).toBe("pat");
    expect(decodeURIComponent(url.password)).toBe(chosen.password);

    const problems = (change: Parameters<typeof own>[0], state?: State) =>
      plan({ gamepanel: own(change) }, state).problems.map((p) => p.path);
    expect(problems({ name: "My-Panel" })).toEqual(["gamepanel.database.name"]);
    expect(problems({ user: "postgres" })).toEqual(["gamepanel.database.user"]);
    for (const password of ["short", "it's-long-enough", "long\nenough-pw"]) {
      expect(problems({ password })).toEqual(["gamepanel.database.password"]);
    }
    // With data in place the names are fixed, and an empty password keeps it.
    expect(problems({ ...chosen, name: "other" }, before)).toEqual([
      "gamepanel.database.name",
    ]);
    const same = { ...chosen, password: "" };
    expect(plan({ gamepanel: own(same) }, before).actions).toEqual([]);
    const changed = plan(
      { gamepanel: own({ ...chosen, password: "a new password" }) },
      before
    );
    expect(changed.actions.map((x) => x.kind)).toEqual(["configure"]);
    expect(changed.state.modules.gamepanel?.databasePassword).toBe(
      "a new password"
    );
  });

  test("installs from before database names could be chosen are unchanged", () => {
    const state = installed({ gamepanel: gamepanelRequest() });
    Object.assign(state.modules.gamepanel ?? {}, { database: { mode: "own" } });
    const next = plan({ gamepanel: gamepanelRequest() }, state);
    expect(next.actions).toEqual([]);
    expect(new URL(envFiles(state, "").gamepanel?.DATABASE_URL ?? "").pathname).toBe("/gamepanel");
  });

  test("keeps saved passwords on null and clears them on an empty string", () => {
    const state = installed({
      gamepanel: gamepanelRequest({ inputs: { smtpPass: "hunter2" } }),
    });
    const next = (smtpPass: string | null) =>
      plan({ gamepanel: gamepanelRequest({ inputs: { smtpPass } }) }, state);
    expect(next(null).actions).toEqual([]);
    expect(next("").state.modules.gamepanel?.inputs.smtpPass).toBeUndefined();
  });

  test("a change that failed can be run again", () => {
    const state = installed({ gamepanel: gamepanelRequest() });
    Object.assign(state.modules.gamepanel ?? {}, { status: "pending" });
    expect(
      plan({ gamepanel: gamepanelRequest() }, state).actions
    ).toHaveLength(1);
  });

  test("reports bad addresses", () => {
    const paths = (web: string, mode?: "builtin" | "own") =>
      plan(
        { gamepanel: gamepanelRequest({ addresses: { web } }) },
        emptyState(),
        mode
      ).problems.map((p) => p.path);
    for (const bad of ["", "http://panel.example.com", "10.0.0.4", "a b"]) {
      expect(paths(bad)).toEqual(["gamepanel.addresses.web"]);
    }
    expect(paths("http://10.0.0.4:3000", "own")).toEqual([]);
    const port = plan(
      { gamepanel: gamepanelRequest({ ports: { web: 300_000 } }) },
      emptyState(),
      "own"
    );
    expect(port.problems.map((p) => p.path)).toEqual(["gamepanel.ports.web"]);
    expect(toOrigin("panel.example.com/admin")).toBeNull();
    const same = plan({
      ...both,
      bytepay: bytepayRequest({
        addresses: { api: "panel.example.com", web: "billing.example.com" },
      }),
    });
    expect(same.problems).toHaveLength(1);
  });
});

describe("rendering", () => {
  test("own proxy mode only listens on this machine", () => {
    const { state } = plan(both, emptyState(), "own");
    const all = services(state);
    expect(all.caddy).toBeUndefined();
    const ports = Object.values(all).flatMap((s) => s.ports ?? []);
    expect(ports.toSorted()).toEqual([
      "127.0.0.1:3000:3000",
      "127.0.0.1:3001:3000",
      "127.0.0.1:8080:8080",
    ]);
  });

  test("routes every address", () => {
    const caddy = renderCaddyfile(plan(both).state);
    expect(caddy).toContain(
      "api.example.com {\n\treverse_proxy bytepay-backend:8080\n}"
    );
    expect(caddy.match(/reverse_proxy/gu)).toHaveLength(3);
  });

  test("env files keep the user's own lines and drop stale ones", () => {
    const text = renderEnv(
      { GONE: undefined, KEPT: "a$b" },
      "# note\nKEPT=old\nGONE=x\nNEXT_PUBLIC_SENTRY_DSN=https://x\n"
    );
    expect(text).toContain("KEPT='a$b'\n");
    expect(text).toContain("NEXT_PUBLIC_SENTRY_DSN=https://x\n");
    expect(text).not.toContain("GONE");
    expect(text).not.toContain("old");
    // Writing the same thing twice must not keep adding to the file.
    expect(renderEnv({ GONE: undefined, KEPT: "a$b" }, text)).toBe(text);
    expect(() => renderEnv({ A: "it's" })).toThrow();
  });

  test("external database passwords are escaped", () => {
    const { problems, state } = plan({
      gamepanel: gamepanelRequest({
        database: {
          host: "db.example.com",
          mode: "external",
          name: "panel",
          password: "p@ss/w:rd#?",
          port: 5432,
          tls: true,
          user: "panel",
        },
      }),
    });
    expect(problems).toEqual([]);
    const url = new URL(envFiles(state, "").gamepanel?.DATABASE_URL ?? "");
    expect(decodeURIComponent(url.password)).toBe("p@ss/w:rd#?");
    expect(url.searchParams.get("sslmode")).toBe("require");
  });
});

describe("modules", () => {
  const root = `${import.meta.dir}/../../..`;
  const state = plan(both).state;

  test.each(MODULES)("$id is consistent", (def) => {
    const ctx = contextFor(state, def.id, "");
    const defined = def.services(ctx);
    const env = def.env(ctx);
    expect(def.id).toMatch(/^[a-z][a-z0-9]*$/u);
    for (const service of Object.values(defined)) {
      expect(Object.keys(env)).toContain(service.env);
    }
    for (const address of def.addresses) {
      expect(Object.keys(defined)).toContain(address.service);
    }
    const files = listModuleFiles(root, def);
    for (const service of Object.values(defined)) {
      const dockerfile = `${service.build.context}/Dockerfile`.replace(
        /^\.\//u,
        ""
      );
      expect(files).toContain(dockerfile);
    }
    // The agent has its own install and must never come along with a module.
    expect(files.filter((f) => f.startsWith("apps/agent"))).toEqual([]);
    expect(files.filter((f) => /(?:^|\/)\.env(?!\.example)/u.test(f))).toEqual(
      []
    );
  });

  test("no two modules use the same service, env file or port", () => {
    const names = MODULES.flatMap((def) =>
      Object.keys(def.services(contextFor(state, def.id, "")))
    );
    const env = MODULES.flatMap((def) =>
      Object.keys(def.env(contextFor(state, def.id, "")))
    );
    const ports = MODULES.flatMap((def) =>
      def.addresses.map((a) => a.localPort)
    );
    for (const list of [names, env, ports]) {
      expect(new Set<number | string>(list).size).toBe(list.length);
    }
  });
});
