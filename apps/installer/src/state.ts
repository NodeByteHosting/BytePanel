import { chmod, mkdir, readFile, rename, writeFile } from "node:fs/promises";
import path from "node:path";

import type { Engine } from "../modules/types";

export type DatabaseChoice =
  /** A database server the installer runs for this module. Names default to its ID. */
  | { mode: "own"; name?: string; user?: string }
  /** A separate database on the server the installer runs for another module. */
  | { mode: "shared"; with: string }
  | {
      host: string;
      mode: "external";
      name: string;
      password: string;
      port: number;
      tls: boolean;
      user: string;
    };

export interface ModuleState {
  addresses: Record<string, string>;
  database: DatabaseChoice;
  /** Password of the database user, for databases the installer manages. */
  databasePassword: string;
  inputs: Record<string, string>;
  ports: Record<string, number>;
  secrets: Record<string, string>;
  /** Whether the first install finished, and with it the first admin. */
  setupDone: boolean;
  /**
   * `pending` is an install or update that hasn't finished. `removed` keeps the
   * settings and data of a module the user took off, so it can come back.
   */
  status: "installed" | "pending" | "removed";
  version: string;
}

export interface Proxy {
  email?: string;
  mode: "builtin" | "own";
}

export interface State {
  /** Database servers the installer runs, by the module that owns them. */
  databases: Record<string, { engine: Engine; rootPassword: string }>;
  modules: Record<string, ModuleState>;
  proxy: Proxy;
  schema: 1;
}

export const emptyState = (): State => ({
  databases: {},
  modules: {},
  proxy: { mode: "builtin" },
  schema: 1,
});

/** Modules that should be running. */
export const activeModules = (state: State): [string, ModuleState][] =>
  Object.entries(state.modules).filter(([, m]) => m.status !== "removed");

/** Writes through a temporary file, so a crash can't leave half a file. */
export const writePrivate = async (file: string, content: string) => {
  await mkdir(path.dirname(file), { mode: 0o700, recursive: true });
  const temporary = `${file}.tmp`;
  await writeFile(temporary, content, { mode: 0o600 });
  await chmod(temporary, 0o600);
  await rename(temporary, file);
};

const statePath = (dir: string) => path.join(dir, "state.json");

export const loadState = async (dir: string): Promise<State> => {
  let raw: string;
  try {
    raw = await readFile(statePath(dir), "utf-8");
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "ENOENT") {
      return emptyState();
    }
    throw error;
  }
  const state = JSON.parse(raw) as State;
  if (state.schema !== 1) {
    throw new Error(
      `${statePath(dir)} was written by a newer installer. Update the installer first.`
    );
  }
  return state;
};

export const saveState = (dir: string, state: State) =>
  writePrivate(statePath(dir), `${JSON.stringify(state, null, 2)}\n`);
