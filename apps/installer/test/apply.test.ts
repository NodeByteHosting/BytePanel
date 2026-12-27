import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, test } from "bun:test";
import { existsSync } from "node:fs";
import { cp, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";

import { findModule, MODULES } from "../modules";
import { createApi } from "../src/api";
import type { PlanView } from "../src/api";
import { applyPlan } from "../src/apply";
import { branchSource, checksumFor, stageModule } from "../src/files";
import type { JobView } from "../src/job";
import { planChanges } from "../src/request";
import type { InstallRequest } from "../src/request";
import { run as realRun } from "../src/run";
import type { Run } from "../src/run";
import { loadState } from "../src/state";
import {
  bytepayRequest,
  gamepanelRequest,
  requestFor,
  VERSION,
} from "./helpers";

const both = { bytepay: bytepayRequest(), gamepanel: gamepanelRequest() };

/** A small checkout with one file for every path the modules list. */
let root = "";
beforeAll(async () => {
  root = await mkdtemp(path.join(tmpdir(), "bytepanel-checkout-"));
  const paths = [
    ...MODULES.flatMap((def) => def.files),
    "apps/agent",
  ].map((name) =>
    /^(?:apps|packages|patches)/u.test(name) ? `${name}/package.json` : name
  );
  for (const name of paths) {
    // oxlint-disable-next-line no-await-in-loop
    await mkdir(path.dirname(path.join(root, name)), { recursive: true });
    // oxlint-disable-next-line no-await-in-loop
    await writeFile(path.join(root, name), "{}");
  }
  Bun.spawnSync(["git", "init", "-q"], { cwd: root });
});
afterAll(() => rm(root, { force: true, recursive: true }));

let dir = "";
let calls: { command: string; env?: Record<string, string>; input?: string }[] =
  [];
let failOn: string | undefined;

/** Records commands. Docker isn't needed. */
const run: Run = (command, _log, options) => {
  const text = command.join(" ").replace("docker compose --progress plain", "dc");
  calls.push({ command: text, env: options?.env, input: options?.input });
  return failOn && text.includes(failOn)
    ? Promise.reject(new Error("it broke"))
    : Promise.resolve();
};

const apply = async (request: InstallRequest) => {
  const previous = await loadState(dir);
  const plan = planChanges(previous, request, VERSION);
  expect(plan.problems).toEqual([]);
  await applyPlan(plan, {
    commit: "abc",
    dir,
    log: () => {},
    previous,
    run,
    source: { kind: "checkout", path: root },
    step: () => {},
    version: VERSION,
  });
};

const commands = () => calls.map((c) => c.command);
const file = (name: string) => path.join(dir, name);
// "own" proxy mode with unusual ports, so the port check doesn't depend on
// what else this machine is running.
const request = (modules: InstallRequest["modules"]) =>
  requestFor(
    {
      ...modules,
      ...(modules.bytepay && {
        bytepay: { ...modules.bytepay, ports: { api: 48_123, web: 48_124 } },
      }),
      ...(modules.gamepanel && {
        gamepanel: { ...modules.gamepanel, ports: { web: 48_125 } },
      }),
    },
    "own"
  );

beforeEach(async () => {
  dir = await mkdtemp(path.join(tmpdir(), "bytepanel-test-"));
  calls = [];
  failOn = undefined;
});
afterEach(() => rm(dir, { force: true, recursive: true }));

describe("applying", () => {
  test("installs one module without the other's files", async () => {
    await apply(request({ gamepanel: gamepanelRequest() }));
    expect(existsSync(file("modules/gamepanel/apps/web/package.json"))).toBe(
      true
    );
    expect(existsSync(file("modules/gamepanel/apps/bytepay"))).toBe(false);
    expect(existsSync(file("modules/gamepanel/apps/agent"))).toBe(false);
    expect(existsSync(file("modules/bytepay"))).toBe(false);
    expect((await loadState(dir)).modules.gamepanel?.status).toBe("installed");
  });

  test("starts databases, then sets up, then starts modules", async () => {
    await apply(request(both));
    const order = [
      "dc up -d --wait redis",
      "dc exec -T gamepanel-db psql",
      "dc build bytepay-backend",
      "dc run --rm -T --no-deps",
      "dc up -d --no-build",
    ].map((start) => commands().findIndex((c) => c.startsWith(start)));
    expect(order).not.toContain(-1);
    expect(order).toEqual(order.toSorted((a, b) => a - b));
  });

  test("passes the admin password only through the environment", async () => {
    await apply(request(both));
    expect(commands().join("\n")).not.toContain("correct horse battery");
    const setup = calls.find((c) => c.command.startsWith("dc run"));
    expect(setup?.env?.SETUP_ADMIN_PASSWORD).toBe("correct horse battery");
    expect(setup?.env?.SETUP_ADMIN_LAST_NAME).toBe("King Lovelace");
    for (const name of ["state.json", "env/bytepay-backend.env"]) {
      // oxlint-disable-next-line no-await-in-loop
      expect(await readFile(file(name), "utf-8")).not.toContain("battery");
    }
  });

  test("removing keeps data, deleting removes only that module's", async () => {
    await apply(request(both));
    calls = [];
    await apply(
      request({ ...both, bytepay: bytepayRequest({ enabled: false }) })
    );
    expect(existsSync(file("modules/bytepay"))).toBe(false);
    expect(existsSync(file("env/bytepay-backend.env"))).toBe(true);
    expect(commands().join("\n")).not.toContain("volume rm");

    calls = [];
    await apply(
      request({
        ...both,
        bytepay: bytepayRequest({ deleteData: true, enabled: false }),
      })
    );
    expect(commands()).toContain(
      "docker volume rm -f bytepanel_bytepay-storage bytepanel_bytepay-db"
    );
    expect(existsSync(file("env/bytepay-backend.env"))).toBe(false);
    expect(existsSync(file("env/gamepanel.env"))).toBe(true);
    const state = await loadState(dir);
    expect(Object.keys(state.modules)).toEqual(["gamepanel"]);
    expect(Object.keys(state.databases)).toEqual(["gamepanel"]);
  });

  test("removing the last module stops everything", async () => {
    await apply(request({ gamepanel: gamepanelRequest() }));
    calls = [];
    await apply(
      request({
        gamepanel: gamepanelRequest({ deleteData: true, enabled: false }),
      })
    );
    expect(commands()).toContain("dc down --remove-orphans");
    expect((await loadState(dir)).modules).toEqual({});
  });

  test("a failed build keeps the generated passwords for the next try", async () => {
    failOn = "dc build";
    await expect(
      apply(request({ gamepanel: gamepanelRequest() }))
    ).rejects.toThrow("it broke");
    const failed = await loadState(dir);
    expect(failed.modules.gamepanel?.status).toBe("pending");

    failOn = undefined;
    await apply(request({ gamepanel: gamepanelRequest() }));
    const state = await loadState(dir);
    expect(state.modules.gamepanel?.status).toBe("installed");
    expect(state.databases).toEqual(failed.databases);
  });
});

describe("api", () => {
  const api = () =>
    createApi({
      commit: "",
      dir,
      onFinish: () => {},
      run,
      source: { kind: "checkout", path: root },
      token: "secret",
      version: VERSION,
    });
  const call = (
    target: ReturnType<typeof api>,
    route: string,
    body?: unknown,
    token = "secret"
  ) =>
    target.handle(
      new Request(`http://localhost/api/${route}`, {
        body: body === undefined ? undefined : JSON.stringify(body),
        headers: { authorization: `Bearer ${token}` },
        method: body === undefined ? "GET" : "POST",
      })
    );

  test("needs the token", async () => {
    for (const token of ["", "secre", "secret2"]) {
      // oxlint-disable-next-line no-await-in-loop
      expect((await call(api(), "overview", undefined, token)).status).toBe(401);
    }
  });

  test("applies a change and never sends saved passwords back", async () => {
    const target = api();
    const body = request({
      gamepanel: gamepanelRequest({ inputs: { smtpPass: "hunter2" } }),
    });
    expect((await call(target, "apply", body)).status).toBe(202);
    expect((await call(target, "apply", body)).status).toBe(409);
    let view: JobView;
    do {
      // oxlint-disable-next-line no-await-in-loop
      await Bun.sleep(20);
      // oxlint-disable-next-line no-await-in-loop
      view = (await (await call(target, "job?from=0")).json()) as JobView;
    } while (view.status === "running");
    expect(view.error).toBeUndefined();
    const text = await (await call(target, "overview")).text();
    expect(text).toContain('"savedPasswords":["smtpPass"]');
    expect(text).not.toContain("hunter2");
    const secrets = (await loadState(dir)).modules.gamepanel?.secrets ?? {};
    for (const secret of Object.values(secrets)) {
      expect(text).not.toContain(secret);
    }
  });

  test("doesn't apply a request with problems", async () => {
    const res = await call(
      api(),
      "apply",
      requestFor({ gamepanel: gamepanelRequest({ addresses: {} }) })
    );
    expect(res.status).toBe(422);
    expect(((await res.json()) as PlanView).problems).toHaveLength(1);
    expect(calls).toEqual([]);
  });
});

describe("branches", () => {
  const sha = "0123456789abcdef0123456789abcdef01234567";
  test("installs only a module's files from the branch's latest commit", async () => {
    const name = `BytePanel-${sha}`;
    const work = await mkdtemp(path.join(tmpdir(), "bytepanel-branch-"));
    await cp(root, path.join(work, name), { recursive: true });
    Bun.spawnSync(["tar", "-czf", "a.tar.gz", name], { cwd: work });
    const server = Bun.serve({
      fetch: ({ url }) => {
        if (url.endsWith("/branches/feat%2Fx")) {
          return Response.json({ commit: { sha } });
        }
        return url.endsWith(`/tar.gz/${sha}`)
          ? new Response(Bun.file(path.join(work, "a.tar.gz")))
          : new Response("", { status: 404 });
      },
      port: 0,
    });
    const base = `http://localhost:${server.port}`;
    try {
      const { source, version } = await branchSource("feat/x", base, base);
      expect(version).toBe("feat/x@0123456");
      await mkdir(path.join(dir, "modules"));
      await stageModule(dir, findModule("bytepay"), source, realRun, () => {});
      const staged = file("modules/.bytepay.new");
      expect(existsSync(path.join(staged, "apps/bytepay/package.json"))).toBe(
        true
      );
      expect(existsSync(path.join(staged, "apps/web"))).toBe(false);
      await expect(branchSource("nope", base, base)).rejects.toThrow(
        "no branch"
      );
      await expect(branchSource("../x", base, base)).rejects.toThrow("valid");
    } finally {
      server.stop(true);
      await rm(work, { force: true, recursive: true });
    }
  });
});

test("checksums must match the exact file name", () => {
  const hash = "a".repeat(64);
  expect(checksumFor(`${hash}  a.tar.gz\n`, "a.tar.gz")).toBe(hash);
  expect(() => checksumFor(`${hash}  ba.tar.gz\n`, "a.tar.gz")).toThrow();
});
