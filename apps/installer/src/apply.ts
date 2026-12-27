import { mkdir, rm } from "node:fs/promises";
import path from "node:path";

import { findModule } from "../modules";
import { createDatabaseSql, dropDatabaseSql, sqlClient } from "./database";
import {
  activateModule,
  readIfExists,
  removeModuleFiles,
  stageModule,
} from "./files";
import type { Source } from "./files";
import {
  activeDatabases,
  connection,
  contextFor,
  databaseOwner,
  databaseService,
  envFiles,
  renderCaddyfile,
  renderCompose,
  renderEnv,
  volumeName,
} from "./render";
import type { Plan } from "./request";
import type { Log, Run, RunOptions } from "./run";
import { activeModules, saveState, writePrivate } from "./state";
import type { State } from "./state";

export interface ApplyOptions {
  commit: string;
  dir: string;
  log: Log;
  /** The state before this change. */
  previous: State;
  run: Run;
  source: Source;
  step: (text: string) => void;
  version: string;
}

const writeConfig = async (dir: string, state: State, commit: string) => {
  for (const [name, managed] of Object.entries(envFiles(state, commit))) {
    const file = path.join(dir, "env", `${name}.env`);
    // oxlint-disable-next-line no-await-in-loop
    await writePrivate(file, renderEnv(managed, await readIfExists(file)));
  }
  await writePrivate(path.join(dir, "caddy", "Caddyfile"), renderCaddyfile(state));
  await writePrivate(path.join(dir, "compose.yaml"), renderCompose(state, commit));
};

const portIsFree = (hostname: string, port: number) => {
  try {
    Bun.listen({ hostname, port, socket: { data: () => {} } }).stop(true);
    return true;
  } catch {
    return false;
  }
};

/** Finds port clashes before a build that takes minutes, instead of after. */
const checkPorts = async (dir: string, state: State, run: Run, log: Log) => {
  if (await readIfExists(path.join(dir, "compose.yaml"))) {
    const running: string[] = [];
    await run(
      ["docker", "compose", "ps", "--status", "running", "--services"],
      (line) => running.push(line),
      { cwd: dir }
    );
    // Our own containers may hold these ports. Docker reports real clashes.
    if (running.some((line) => line.trim())) {
      return;
    }
  }
  const wanted: [string, number][] =
    state.proxy.mode === "builtin"
      ? [
          ["0.0.0.0", 80],
          ["0.0.0.0", 443],
        ]
      : activeModules(state).flatMap(([, m]) =>
          Object.values(m.ports).map((port): [string, number] => [
            "127.0.0.1",
            port,
          ])
        );
  const taken = wanted
    .filter(([hostname, port]) => !portIsFree(hostname, port))
    .map(([, port]) => port);
  if (taken.length > 0) {
    throw new Error(
      state.proxy.mode === "builtin"
        ? `Port ${taken.join(" and ")} is already in use, probably by another web server. Stop it, or choose "I have my own reverse proxy".`
        : `Port ${taken.join(" and ")} is already in use. Choose another local port.`
    );
  }
  log("The ports are free");
};

const SOURCE_BUILD_MEMORY = 3.7 * 1024 ** 2;

/** Only releases come already built. Anything else is compiled on this server. */
const warnAboutMemory = async (log: Log) => {
  const info = await readIfExists("/proc/meminfo");
  const kilobytes = (key: string) =>
    Number(new RegExp(`^${key}:\\s+(\\d+)`, "mu").exec(info)?.[1] ?? 0);
  const total = kilobytes("MemTotal") + kilobytes("SwapTotal");
  if (total > 0 && total < SOURCE_BUILD_MEMORY) {
    log(
      `Warning: this builds from source, which needs about 4 GB of memory and swap together. This server has ${(total / 1024 ** 2).toFixed(1)} GB, so the build may fail. Add swap, or install a release instead.`
    );
  }
};

/** Names of the volumes, services and env files a module has of its own. */
const ownResources = (state: State, id: string, commit: string) => {
  const ctx = contextFor(state, id, commit);
  const services = Object.values(findModule(id).services(ctx));
  return {
    envFiles: Object.keys(findModule(id).env(ctx)),
    volumes: services.flatMap((s) =>
      (s.volumes ?? []).map((mount) => mount.split(":")[0] ?? "")
    ),
  };
};

/**
 * Carries out a plan. Downloads happen first, so a failed one changes nothing.
 * State is saved before containers change, because generated passwords must
 * survive a failure; running the same change again picks up where it stopped.
 */
export const applyPlan = async (plan: Plan, options: ApplyOptions) => {
  const { commit, dir, log, previous, run, source, step, version } = options;
  const { state } = plan;
  const active = activeModules(state);
  const compose = (args: string[], extra?: RunOptions) =>
    run(["docker", "compose", "--progress", "plain", ...args], log, {
      cwd: dir,
      ...extra,
    });

  step("Checking Docker");
  await run(["docker", "compose", "version"], log);
  await run(["docker", "info", "--format", "Docker {{.ServerVersion}}"], log);

  if (active.length > 0) {
    await checkPorts(dir, state, run, log);
  }

  step("Getting module files");
  await mkdir(path.join(dir, "modules"), { mode: 0o700, recursive: true });
  for (const [id] of active) {
    // oxlint-disable-next-line no-await-in-loop
    await stageModule(dir, findModule(id), source, run, log);
  }

  step("Writing settings");
  // Modules being deleted stay in the saved state until their data is gone.
  const deleting = Object.fromEntries(
    plan.deletes.flatMap((id) => {
      const module = previous.modules[id];
      return module ? [[id, { ...module, status: "removed" as const }]] : [];
    })
  );
  const saved = (): State => ({
    ...state,
    modules: { ...deleting, ...state.modules },
  });
  await saveState(dir, saved());
  for (const [id] of active) {
    // oxlint-disable-next-line no-await-in-loop
    await activateModule(dir, id);
  }

  if (active.length === 0) {
    step("Stopping modules");
    if (await readIfExists(path.join(dir, "compose.yaml"))) {
      await compose(["down", "--remove-orphans"]);
    }
    await writeConfig(dir, state, commit);
  } else {
    await writeConfig(dir, state, commit);

    step("Starting databases");
    const databases = activeDatabases(state);
    await compose([
      "up",
      "-d",
      "--wait",
      "redis",
      ...databases.map(databaseService),
    ]);
    for (const [id, module] of active) {
      const owner = databaseOwner(id, module);
      if (owner) {
        const { engine } = findModule(id).database;
        // oxlint-disable-next-line no-await-in-loop
        await compose(
          ["exec", "-T", databaseService(owner), ...sqlClient(engine)],
          { input: createDatabaseSql(engine, connection(id, module)) }
        );
      }
    }

    step("Building modules (this can take several minutes)");
    if (source.kind !== "release") {
      await warnAboutMemory(log);
    }
    // One at a time: two builds at once can run a small server out of memory.
    for (const [id] of active) {
      const services = findModule(id).services(contextFor(state, id, commit));
      for (const name of Object.keys(services)) {
        // oxlint-disable-next-line no-await-in-loop
        await compose(["build", name]);
      }
    }

    for (const [id] of active) {
      const def = findModule(id);
      if (def.setup) {
        step(`Preparing ${def.name}`);
        const admin = plan.admins[id];
        const env = admin && def.admin ? def.admin(admin) : {};
        // Only names on the command line, so other users on the server can't
        // read the password from the process list.
        // oxlint-disable-next-line no-await-in-loop
        await compose(
          [
            "run",
            "--rm",
            "-T",
            "--no-deps",
            ...Object.keys(env).flatMap((key) => ["-e", key]),
            def.setup.service,
            ...def.setup.command,
          ],
          { env }
        );
      }
    }

    step("Starting modules");
    await compose([
      "up",
      "-d",
      "--no-build",
      "--remove-orphans",
      "--wait",
      "--wait-timeout",
      "300",
    ]);
    if (state.proxy.mode === "builtin") {
      // The config is a mounted file, so a running Caddy won't notice changes.
      await compose(["restart", "caddy"]);
    }
  }

  for (const [id, module] of active) {
    module.status = "installed";
    module.setupDone = true;
    module.version = version;
  }
  await saveState(dir, saved());

  const inactive = Object.entries(previous.modules).filter(
    ([id]) => !active.some(([activeId]) => activeId === id)
  );
  if (inactive.length > 0) {
    step("Cleaning up");
  }
  for (const [id, module] of inactive) {
    const { envFiles: names, volumes } = ownResources(previous, id, commit);
    // oxlint-disable-next-line no-await-in-loop
    await removeModuleFiles(dir, id);
    if (!plan.deletes.includes(id)) {
      continue;
    }
    const owner = databaseOwner(id, module);
    const stillUsed =
      owner &&
      Object.entries(state.modules).some(
        ([other, m]) => databaseOwner(other, m) === owner
      );
    if (owner && stillUsed) {
      const { engine } = findModule(id).database;
      const input = dropDatabaseSql(engine, connection(id, module));
      if (activeDatabases(state).includes(owner)) {
        // oxlint-disable-next-line no-await-in-loop
        await compose(
          ["exec", "-T", databaseService(owner), ...sqlClient(engine)],
          { input }
        );
      } else {
        throw new Error(
          `${findModule(id).name}'s database is on a server that is stopped because the modules using it are removed. Bring ${findModule(owner).name} back first, or delete it as well.`
        );
      }
    } else if (owner) {
      volumes.push(databaseService(owner));
      delete state.databases[owner];
      names.push(databaseService(owner));
    }
    if (volumes.length > 0) {
      // oxlint-disable-next-line no-await-in-loop
      await run(["docker", "volume", "rm", "-f", ...volumes.map(volumeName)], log);
    }
    for (const name of names) {
      // oxlint-disable-next-line no-await-in-loop
      await rm(path.join(dir, "env", `${name}.env`), { force: true });
    }
    delete deleting[id];
    // oxlint-disable-next-line no-await-in-loop
    await saveState(dir, saved());
  }
};
