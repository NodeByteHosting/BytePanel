import { createHash } from "node:crypto";
import {
  copyFile,
  mkdir,
  readFile,
  rename,
  rm,
  writeFile,
} from "node:fs/promises";
import path from "node:path";

import type { ModuleDefinition } from "../modules/types";
import type { Log, Run } from "./run";

export const REPO = "NodeByteHosting/BytePanel";

export const archiveName = (id: string, version: string) =>
  `bytepanel-module-${id}-v${version}.tar.gz`;

/** Where module files come from: a release, a branch's commit, or a checkout. */
export type Source =
  | { commit: string; kind: "commit"; url: string }
  | { kind: "checkout"; path: string }
  | { kind: "release"; url: string; version: string };

export const releaseSource = (version: string): Source => ({
  kind: "release",
  url: `https://github.com/${REPO}/releases/download/panel-v${version}`,
  version,
});

/** Finds a branch's latest commit. For trying out changes before a release. */
export const branchSource = async (
  branch: string,
  api = "https://api.github.com",
  downloads = "https://codeload.github.com"
): Promise<{ source: Extract<Source, { kind: "commit" }>; version: string }> => {
  if (!/^[\w][\w./-]*$/u.test(branch)) {
    throw new Error(`"${branch}" isn't a valid branch name`);
  }
  const res = await fetch(
    `${api}/repos/${REPO}/branches/${encodeURIComponent(branch)}`,
    {
      headers: { Accept: "application/vnd.github+json" },
      signal: AbortSignal.timeout(30_000),
    }
  );
  if (res.status === 404) {
    throw new Error(`${REPO} has no branch called "${branch}"`);
  }
  if (!res.ok) {
    throw new Error(`Could not look up the branch (HTTP ${res.status})`);
  }
  const { commit } = (await res.json()) as { commit?: { sha?: string } };
  const sha = commit?.sha ?? "";
  if (!/^[0-9a-f]{40}$/u.test(sha)) {
    throw new Error("GitHub didn't say which commit the branch is on");
  }
  return {
    source: {
      commit: sha,
      kind: "commit",
      url: `${downloads}/${REPO}/tar.gz/${sha}`,
    },
    version: `${branch}@${sha.slice(0, 7)}`,
  };
};

/** The module's files in a checkout, leaving out everything git ignores. */
export const listModuleFiles = (
  checkout: string,
  def: ModuleDefinition
): string[] => {
  const git = Bun.spawnSync(
    [
      "git",
      "ls-files",
      "-z",
      "--cached",
      "--others",
      "--exclude-standard",
      "--",
      ...def.files,
    ],
    { cwd: checkout }
  );
  if (git.exitCode !== 0) {
    throw new Error(`git ls-files failed: ${git.stderr.toString().trim()}`);
  }
  const files = git.stdout.toString().split("\0").filter(Boolean);
  for (const wanted of def.files) {
    if (!files.some((f) => f === wanted || f.startsWith(`${wanted}/`))) {
      throw new Error(`${def.name} lists "${wanted}", which has no files`);
    }
  }
  return files;
};

export const checksumFor = (sums: string, file: string): string => {
  for (const line of sums.split("\n")) {
    const [hash, name] = line.trim().split(/\s+\*?/u);
    if (name === file && hash && /^[0-9a-f]{64}$/u.test(hash)) {
      return hash;
    }
  }
  throw new Error(`SHA256SUMS has no entry for ${file}`);
};

const download = async (url: string) => {
  const res = await fetch(url, { signal: AbortSignal.timeout(10 * 60_000) });
  if (!res.ok) {
    throw new Error(`Could not download ${url} (HTTP ${res.status})`);
  }
  return Buffer.from(await res.arrayBuffer());
};

const stagingPath = (dir: string, id: string) =>
  path.join(dir, "modules", `.${id}.new`);
const modulePath = (dir: string, id: string) => path.join(dir, "modules", id);

const extract = async (
  dir: string,
  id: string,
  archive: Buffer,
  args: string[],
  run: Run,
  log: Log
) => {
  const file = path.join(dir, "modules", `.${id}.tar.gz`);
  await writeFile(file, archive);
  try {
    await run(
      [
        "tar",
        "-xzf",
        path.basename(file),
        "-C",
        path.basename(stagingPath(dir, id)),
        ...args,
      ],
      log,
      { cwd: path.dirname(file) }
    );
  } finally {
    await rm(file, { force: true });
  }
};

/** Puts a module's files next to the live ones, without touching those yet. */
export const stageModule = async (
  dir: string,
  def: ModuleDefinition,
  source: Source,
  run: Run,
  log: Log
) => {
  const staging = stagingPath(dir, def.id);
  await rm(staging, { force: true, recursive: true });
  await mkdir(staging, { recursive: true });

  if (source.kind === "checkout") {
    log(`Copying ${def.name} from ${source.path}`);
    await Promise.all(
      listModuleFiles(source.path, def).map(async (file) => {
        const target = path.join(staging, file);
        await mkdir(path.dirname(target), { recursive: true });
        await copyFile(path.join(source.path, file), target);
      })
    );
    return;
  }

  if (source.kind === "commit") {
    log(`Downloading ${def.name} from commit ${source.commit}`);
    // The archive holds the whole repository in one folder. Only the module's
    // own paths are taken out of it.
    const top = `${REPO.split("/")[1]}-${source.commit}`;
    await extract(
      dir,
      def.id,
      await download(source.url),
      ["--strip-components=1", ...def.files.map((file) => `${top}/${file}`)],
      run,
      log
    );
    return;
  }

  const name = archiveName(def.id, source.version);
  log(`Downloading ${name}`);
  const [sums, archive] = await Promise.all([
    download(`${source.url}/SHA256SUMS`),
    download(`${source.url}/${name}`),
  ]);
  const actual = createHash("sha256").update(archive).digest("hex");
  if (actual !== checksumFor(sums.toString(), name)) {
    throw new Error(`${name} doesn't match its checksum, so it wasn't used`);
  }
  await extract(dir, def.id, archive, [], run, log);
};

/** Swaps staged files in. Env files and data live elsewhere and aren't touched. */
export const activateModule = async (dir: string, id: string) => {
  const live = modulePath(dir, id);
  await rm(live, { force: true, recursive: true });
  await rename(stagingPath(dir, id), live);
};

export const removeModuleFiles = (dir: string, id: string) =>
  rm(modulePath(dir, id), { force: true, recursive: true });

export const readIfExists = async (file: string): Promise<string> => {
  try {
    return await readFile(file, "utf-8");
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === "ENOENT") {
      return "";
    }
    throw error;
  }
};
