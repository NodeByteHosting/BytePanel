// Packs each module's files for a release: bun run pack <output folder> <version>
// Modules with Next.js apps must be built first. Their output is packed too,
// because building needs about 4 GB of memory and many servers have less.
import {
  copyFileSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
} from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { MODULES } from "../modules";
import type { NextApp } from "../modules/types";
import { archiveName, listModuleFiles } from "../src/files";

const [output, version] = process.argv.slice(2);
if (!output || !version) {
  throw new Error("Usage: bun run pack <output folder> <version>");
}
const checkout = path.resolve(import.meta.dir, "../../..");
const target = path.resolve(output);
mkdirSync(target, { recursive: true });

// Only useful while building, and most of the size.
const BUILD_ONLY = new Set(["cache", "dev", "diagnostics", "types"]);

const addPrebuilt = (staging: string, app: NextApp) => {
  const built = path.join(checkout, app.path, ".next");
  if (!existsSync(path.join(built, "BUILD_ID"))) {
    throw new Error(`Build ${app.path} before packing it`);
  }
  const prebuilt = path.join(staging, app.path, "prebuilt");
  // Next.js copies env files into its output; those must never be published.
  const filter = (source: string) =>
    !path.basename(source).startsWith(".env");
  if (app.standalone) {
    for (const part of ["standalone", "static"]) {
      cpSync(path.join(built, part), path.join(prebuilt, "next", part), {
        filter,
        recursive: true,
        verbatimSymlinks: true,
      });
    }
  } else {
    cpSync(built, path.join(prebuilt, "next"), {
      filter: (source) => {
        const [top = ""] = path.relative(built, source).split(path.sep);
        return !BUILD_ONLY.has(top) && !top.startsWith("trace") && filter(source);
      },
      recursive: true,
      verbatimSymlinks: true,
    });
  }
  copyFileSync(
    path.join(import.meta.dir, "unpack-next.mjs"),
    path.join(prebuilt, "unpack-next.mjs")
  );
};

for (const def of MODULES) {
  const staging = mkdtempSync(path.join(tmpdir(), `bytepanel-pack-${def.id}-`));
  try {
    for (const file of listModuleFiles(checkout, def)) {
      const copy = path.join(staging, file);
      mkdirSync(path.dirname(copy), { recursive: true });
      copyFileSync(path.join(checkout, file), copy);
    }
    for (const app of def.nextApps) {
      addPrebuilt(staging, app);
    }
    const name = archiveName(def.id, version);
    const tar = Bun.spawnSync(["tar", "-czf", name, "-C", staging, "."], {
      cwd: target,
      stderr: "inherit",
    });
    if (tar.exitCode !== 0) {
      throw new Error(`Could not create ${name}`);
    }
    const size = Bun.file(path.join(target, name)).size / 1024 ** 2;
    console.log(`${name}: ${size.toFixed(1)} MB`);
  } finally {
    rmSync(staging, { force: true, recursive: true });
  }
}
