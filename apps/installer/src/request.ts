import { randomBytes } from "node:crypto";

import { z } from "zod";

import {
  compareVersions,
  isVersion,
} from "../../../packages/protocol/version";
import { MODULES } from "../modules";
import type { ModuleDefinition } from "../modules/types";
import type { DatabaseChoice, ModuleState, State } from "./state";

const databaseSchema = z.discriminatedUnion("mode", [
  z.object({
    mode: z.literal("own"),
    name: z.string().trim().optional(),
    /** Empty or null keeps the current password, or generates the first one. */
    password: z.string().nullish(),
    user: z.string().trim().optional(),
  }),
  z.object({ mode: z.literal("shared"), with: z.string() }),
  z.object({
    host: z.string().trim(),
    mode: z.literal("external"),
    name: z.string().trim(),
    /** Null keeps the saved password. */
    password: z.string().nullable(),
    port: z.number(),
    tls: z.boolean(),
    user: z.string().trim(),
  }),
]);

const moduleSchema = z.object({
  addresses: z.record(z.string(), z.string().trim()),
  admin: z
    .object({
      email: z.string().trim(),
      name: z.string().trim(),
      password: z.string(),
    })
    .optional(),
  database: databaseSchema,
  /** Only for a module being removed: also delete its database and files. */
  deleteData: z.boolean().default(false),
  enabled: z.boolean(),
  /** Null keeps a saved password; an empty string clears the setting. */
  inputs: z.record(z.string(), z.string().nullable()),
  ports: z.record(z.string(), z.number()),
});

export const requestSchema = z.object({
  modules: z.record(z.string(), moduleSchema),
  proxy: z.object({
    email: z.string().trim().optional(),
    mode: z.enum(["builtin", "own"]),
  }),
});

export type InstallRequest = z.infer<typeof requestSchema>;
export type ModuleRequest = InstallRequest["modules"][string];

export interface Problem {
  message: string;
  path: string;
}

export interface Action {
  kind: "configure" | "delete" | "install" | "remove" | "restore" | "update";
  module: string;
  text: string;
}

export interface Plan {
  actions: Action[];
  /** First admin details by module. Kept in memory only, never saved. */
  admins: Record<string, NonNullable<ModuleRequest["admin"]>>;
  /** Modules to remove together with their data. */
  deletes: string[];
  problems: Problem[];
  state: State;
}

const HOSTNAME =
  /^(?=.{1,253}$)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$/u;
const DATABASE_HOST = /^(?:[A-Za-z0-9._-]+|\[[0-9A-Fa-f:.]+\])$/u;
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/u;

/** Turns `panel.example.com` or a full URL into an origin, or null. */
export const toOrigin = (value: string): string | null => {
  try {
    const url = new URL(
      /^https?:\/\//iu.test(value) ? value : `https://${value}`
    );
    const bare =
      url.pathname === "/" && !url.search && !url.hash && !url.username;
    return bare && url.hostname ? url.origin : null;
  } catch {
    return null;
  }
};

const validPort = (port: number) =>
  Number.isInteger(port) && port >= 1 && port <= 65_535;
const BAD_PORT = "Enter a port between 1 and 65535.";

// Env files hold one value per line, in single quotes.
const unsafeValue = (value: string) => /['\r\n\0]/u.test(value);
const UNSAFE = "Can't contain a single quote (') or a line break.";

// Also keeps names safe to use in SQL, and within both systems' length limits.
const DATABASE_NAME = /^[a-z][a-z0-9_]{0,31}$/u;
const RESERVED_NAMES = new Set([
  "information_schema",
  "mariadb",
  "mysql",
  "none",
  "performance_schema",
  "postgres",
  "public",
  "root",
  "sys",
  "template0",
  "template1",
]);

const checkOwnDatabase = (
  def: ModuleDefinition,
  choice: Extract<ModuleRequest["database"], { mode: "own" }>,
  previous: ModuleState | undefined,
  request: InstallRequest,
  problem: (path: string, message: string) => void
): DatabaseChoice => {
  const names = { name: choice.name || def.id, user: choice.user || def.id };
  const before = previous?.database;
  for (const key of ["name", "user"] as const) {
    const value = names[key];
    if (
      previous?.setupDone &&
      before?.mode === "own" &&
      value !== (before[key] ?? def.id)
    ) {
      problem(`database.${key}`, "This can't change once the module has data.");
    } else if (!DATABASE_NAME.test(value)) {
      problem(
        `database.${key}`,
        "Use up to 32 lowercase letters, numbers and underscores, starting with a letter."
      );
    } else if (RESERVED_NAMES.has(value) || value.startsWith("pg_")) {
      problem(`database.${key}`, "The database system uses this name itself.");
    } else if (
      Object.entries(request.modules).some(
        ([id, other]) =>
          id === value &&
          other.database.mode === "shared" &&
          other.database.with === def.id
      )
    ) {
      problem(
        `database.${key}`,
        "A module that shares this server already uses this name."
      );
    }
  }
  if (choice.password) {
    if (!/^[\x20-\x7E]{12,128}$/u.test(choice.password)) {
      problem(
        "database.password",
        "Use 12 to 128 letters, numbers and common symbols."
      );
    } else if (unsafeValue(choice.password)) {
      problem("database.password", UNSAFE);
    }
  }
  return { mode: "own", ...names };
};

const checkDatabase = (
  def: ModuleDefinition,
  req: ModuleRequest,
  previous: ModuleState | undefined,
  request: InstallRequest,
  problem: (path: string, message: string) => void
): DatabaseChoice => {
  const choice = req.database;
  const before = previous?.database;
  // Until the first install finishes there is no data to lose.
  const moved =
    before &&
    previous?.setupDone &&
    (before.mode !== choice.mode ||
      (before.mode === "shared" &&
        choice.mode === "shared" &&
        before.with !== choice.with));
  if (moved) {
    problem(
      "database",
      "This module already has data in its current database, and the installer can't move it. Remove the module with its data to choose again."
    );
    return before;
  }
  if (choice.mode === "own") {
    return checkOwnDatabase(def, choice, previous, request, problem);
  }
  if (choice.mode === "shared") {
    const other = MODULES.find((m) => m.id === choice.with);
    const otherRequest = request.modules[choice.with];
    if (!other || other.id === def.id) {
      problem("database", "Choose another module to share with.");
    } else if (other.database.engine !== def.database.engine) {
      problem(
        "database",
        `${def.name} and ${other.name} use different database systems, so they can't share one.`
      );
    } else if (!before && !otherRequest?.enabled) {
      problem("database", `${other.name} isn't being installed.`);
    } else if (otherRequest?.enabled && otherRequest.database.mode !== "own") {
      problem(
        "database",
        `${other.name} doesn't run its own database server. Choose the same option as ${other.name} instead.`
      );
    }
    return choice;
  }
  const saved = before?.mode === "external" ? before.password : "";
  const password = choice.password ?? saved;
  if (!DATABASE_HOST.test(choice.host)) {
    problem("database.host", "Enter a host name or IP address.");
  } else if (/^(?:localhost|127\.|\[::1\])/iu.test(choice.host)) {
    problem(
      "database.host",
      "Modules run in containers, where this means the container itself. For a database on this server use host.docker.internal, and let it accept connections from Docker."
    );
  }
  if (!validPort(choice.port)) {
    problem("database.port", BAD_PORT);
  }
  for (const key of ["name", "user"] as const) {
    if (!choice[key] || unsafeValue(choice[key])) {
      problem(`database.${key}`, choice[key] ? UNSAFE : "Required.");
    }
  }
  if (!password || unsafeValue(password)) {
    problem("database.password", password ? UNSAFE : "Required.");
  }
  if (choice.tls && !def.database.supportsTls) {
    problem("database.tls", `${def.name} can't use TLS for its database.`);
  }
  return { ...choice, password };
};

export type Versions = Record<string, string>;

export const targetVersion = (
  id: string,
  installed: string | undefined,
  versions: Versions
): string => {
  const offered = versions[id];
  if (!offered) {
    throw new Error(`This installer has no version for "${id}"`);
  }
  return installed &&
    isVersion(installed) &&
    isVersion(offered) &&
    compareVersions(installed, offered) > 0
    ? installed
    : offered;
};

const checkModule = (
  def: ModuleDefinition,
  req: ModuleRequest,
  previous: ModuleState | undefined,
  request: InstallRequest,
  versions: Versions,
  report: (path: string, message: string) => void
): ModuleState => {
  const addresses: Record<string, string> = {};
  const ports: Record<string, number> = {};
  for (const address of def.addresses) {
    const value = req.addresses[address.key] ?? "";
    const origin = toOrigin(value);
    const field = `addresses.${address.key}`;
    addresses[address.key] = origin ?? value;
    ports[address.key] = req.ports[address.key] ?? address.localPort;
    if (request.proxy.mode === "own" && !validPort(ports[address.key] ?? 0)) {
      report(`ports.${address.key}`, BAD_PORT);
    }
    if (!value) {
      report(field, "Required.");
    } else if (!origin) {
      report(field, "Enter a domain such as panel.example.com.");
    } else if (request.proxy.mode === "builtin") {
      const url = new URL(origin);
      if (url.protocol !== "https:" || url.port) {
        report(
          field,
          "Built-in HTTPS serves https:// on the standard port. Enter only the domain."
        );
      } else if (!HOSTNAME.test(url.hostname)) {
        report(field, "Built-in HTTPS needs a domain name, not an IP address.");
      }
    }
  }

  const inputs: Record<string, string> = {};
  for (const input of def.inputs) {
    const given = req.inputs[input.key];
    const value = (given ?? previous?.inputs[input.key] ?? "").trim();
    const field = `inputs.${input.key}`;
    if (!value) {
      if (input.required) {
        report(field, "Required.");
      }
      continue;
    }
    inputs[input.key] = value;
    if (unsafeValue(value)) {
      report(field, UNSAFE);
    } else if (input.type === "email" && !EMAIL.test(value)) {
      report(field, "Enter an email address.");
    } else if (input.type === "url" && !URL.canParse(value)) {
      report(field, "Enter a full address, starting with https://.");
    } else if (input.type === "number" && !/^\d{1,5}$/u.test(value)) {
      report(field, "Enter a number.");
    }
  }

  const secrets = { ...previous?.secrets };
  for (const [key, generate] of Object.entries(def.secrets)) {
    secrets[key] ??= generate();
  }

  if (def.admin && !previous?.setupDone) {
    if (!EMAIL.test(req.admin?.email ?? "")) {
      report("admin.email", "Enter an email address.");
    }
    if (!req.admin?.name) {
      report("admin.name", "Required.");
    }
    const { length } = new TextEncoder().encode(req.admin?.password ?? "");
    if (length < 12 || length > 72) {
      report("admin.password", "Use between 12 and 72 characters.");
    }
  }

  return {
    addresses,
    database: checkDatabase(def, req, previous, request, report),
    databasePassword:
      (req.database.mode === "own" && req.database.password) ||
      (previous?.databasePassword ?? randomBytes(24).toString("hex")),
    inputs,
    ports,
    secrets,
    setupDone: previous?.setupDone ?? false,
    status: "pending",
    version: targetVersion(def.id, previous?.version, versions),
  };
};

const reportDuplicates = (
  state: State,
  problems: Problem[],
  pick: (module: ModuleState) => Record<string, number | string>,
  field: string,
  message: string
) => {
  const seen = new Set<number | string>();
  for (const [id, module] of Object.entries(state.modules)) {
    if (module.status === "removed") {
      continue;
    }
    for (const [key, value] of Object.entries(pick(module))) {
      if (value && seen.has(value)) {
        problems.push({ message, path: `${id}.${field}.${key}` });
      }
      seen.add(value);
    }
  }
};

const comparable = (
  id: string,
  { database, status: _, version: __, ...rest }: ModuleState
) =>
  JSON.stringify({
    ...rest,
    // Installs from before these names could be chosen don't have them saved.
    database:
      database.mode === "own"
        ? [database.name ?? id, database.user ?? id]
        : database,
  });

const describe = (
  def: ModuleDefinition,
  previous: ModuleState | undefined,
  next: ModuleState
): Action | undefined => {
  const { version } = next;
  const action = (kind: Action["kind"], text: string): Action => ({
    kind,
    module: def.id,
    text,
  });
  if (!previous || (previous.status === "pending" && !previous.setupDone)) {
    return action("install", `Install ${def.name} ${version}`);
  }
  if (previous.status === "removed") {
    return action("restore", `Bring back ${def.name} with its saved data`);
  }
  if (previous.version !== version) {
    return action(
      "update",
      `Update ${def.name} from ${previous.version} to ${version}`
    );
  }
  if (previous.status === "pending") {
    return action("configure", `Finish the last change to ${def.name}`);
  }
  return comparable(def.id, previous) === comparable(def.id, next)
    ? undefined
    : action("configure", `Change the settings of ${def.name}`);
};

/** Checks a request against the current state and works out the new state. */
export const planChanges = (
  current: State,
  request: InstallRequest,
  versions: Versions
): Plan => {
  const plan: Plan = {
    actions: [],
    admins: {},
    deletes: [],
    problems: [],
    state: {
      databases: structuredClone(current.databases),
      modules: {},
      proxy: { mode: request.proxy.mode },
      schema: 1,
    },
  };
  const { email } = request.proxy;
  if (request.proxy.mode === "builtin" && email) {
    plan.state.proxy.email = email;
    if (!EMAIL.test(email)) {
      plan.problems.push({
        message: "Enter an email address.",
        path: "proxy.email",
      });
    }
  }

  for (const def of MODULES) {
    const req = request.modules[def.id];
    const previous = current.modules[def.id];
    if (req?.enabled) {
      const next = checkModule(
        def,
        req,
        previous,
        request,
        versions,
        (path, message) =>
          plan.problems.push({ message, path: `${def.id}.${path}` })
      );
      plan.state.modules[def.id] = next;
      const action = describe(def, previous, next);
      if (action) {
        plan.actions.push(action);
      }
      if (def.admin && !next.setupDone && req.admin) {
        plan.admins[def.id] = req.admin;
      }
      continue;
    }
    if (!previous) {
      continue;
    }
    if (req?.deleteData) {
      plan.deletes.push(def.id);
      plan.actions.push({
        kind: "delete",
        module: def.id,
        text:
          previous.database.mode === "external"
            ? `Remove ${def.name} and delete its uploaded files and settings. Your own database server is left as it is.`
            : `Remove ${def.name} and permanently delete its database and files`,
      });
      continue;
    }
    plan.state.modules[def.id] = { ...previous, status: "removed" };
    if (previous.status !== "removed") {
      plan.actions.push({
        kind: "remove",
        module: def.id,
        text: `Remove ${def.name} and keep its data`,
      });
    }
  }

  reportDuplicates(
    plan.state,
    plan.problems,
    (m) => m.addresses,
    "addresses",
    "Each address needs its own domain."
  );
  if (request.proxy.mode === "own") {
    reportDuplicates(
      plan.state,
      plan.problems,
      (m) => m.ports,
      "ports",
      "This port is used twice."
    );
  }
  const proxyChanged =
    JSON.stringify(current.proxy) !== JSON.stringify(plan.state.proxy);
  if (proxyChanged && plan.actions.length === 0) {
    plan.actions.push({
      kind: "configure",
      module: "",
      text: "Change the HTTPS settings",
    });
  }

  // Every database server a module lives on needs an entry, including one kept
  // only because another module still shares it.
  for (const [id, module] of Object.entries(plan.state.modules)) {
    const owner =
      module.database.mode === "own"
        ? id
        : module.database.mode === "shared" && module.database.with;
    const engine = MODULES.find((m) => m.id === id)?.database.engine;
    if (owner && engine) {
      plan.state.databases[owner] ??= {
        engine,
        rootPassword: randomBytes(24).toString("hex"),
      };
    }
  }
  return plan;
};
