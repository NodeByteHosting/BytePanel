// Packs each module's files for a release: bun run pack <output folder> <version>
import { mkdirSync } from "node:fs";
import path from "node:path";

import { MODULES } from "../modules";
import { archiveName, listModuleFiles } from "../src/files";

const [output, version] = process.argv.slice(2);
if (!output || !version) {
  throw new Error("Usage: bun run pack <output folder> <version>");
}
const checkout = path.resolve(import.meta.dir, "../../..");
const target = path.resolve(output);
mkdirSync(target, { recursive: true });

for (const def of MODULES) {
  const files = listModuleFiles(checkout, def);
  const name = archiveName(def.id, version);
  const tar = Bun.spawnSync(
    // Relative output, so a Windows path isn't read as a host.
    ["tar", "-czf", name, "-C", checkout, "--null", "-T", "-"],
    {
      cwd: target,
      stderr: "inherit",
      stdin: new TextEncoder().encode(files.join("\0")),
    }
  );
  if (tar.exitCode !== 0) {
    process.exit(tar.exitCode ?? 1);
  }
  console.log(`${name}: ${files.length} files`);
}
