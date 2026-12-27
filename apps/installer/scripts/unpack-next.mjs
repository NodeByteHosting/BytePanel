// Packed next to a module's prebuilt Next.js output, and run by its Dockerfile:
//   node <prebuilt folder>/unpack-next.mjs <target .next folder>
// Next.js writes random keys into each build. Everyone downloads the same build,
// so they are replaced here to keep them different on every server.
import { randomBytes } from "node:crypto";
import { cpSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";

const target = process.argv[2];
if (!target) {
  throw new Error("Usage: node unpack-next.mjs <target .next folder>");
}
cpSync(path.join(import.meta.dirname, "next"), target, {
  recursive: true,
  verbatimSymlinks: true,
});

const files = readdirSync(target, { recursive: true, withFileTypes: true })
  .filter((entry) => entry.isFile() && /\.(?:js|json)$/u.test(entry.name))
  .map((entry) => path.join(entry.parentPath, entry.name))
  .filter((file) => !file.split(path.sep).includes("node_modules"));

const replacements = new Map();
for (const file of files) {
  const name = path.basename(file);
  if (name === "prerender-manifest.json") {
    const { preview } = JSON.parse(readFileSync(file, "utf-8"));
    for (const key of Object.values(preview)) {
      replacements.set(key, randomBytes(key.length / 2).toString("hex"));
    }
  } else if (name === "server-reference-manifest.json") {
    const { encryptionKey } = JSON.parse(readFileSync(file, "utf-8"));
    if (encryptionKey) {
      replacements.set(encryptionKey, randomBytes(32).toString("base64"));
    }
  }
}
if (replacements.size < 4) {
  throw new Error("Next.js keeps its keys somewhere new; update unpack-next.mjs");
}

for (const file of files) {
  const before = readFileSync(file, "utf-8");
  let after = before;
  for (const [old, fresh] of replacements) {
    after = after.replaceAll(old, fresh);
  }
  if (after !== before) {
    writeFileSync(file, after);
  }
}
console.log(`Unpacked the prebuilt app with ${replacements.size} new keys`);
