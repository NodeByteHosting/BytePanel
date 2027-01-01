import { buildUpdates, fetchCommit, fetchReleases } from "../src/releases";

const [output] = process.argv.slice(2);
if (!output) {
  throw new Error("Usage: bun run updates-api <file>");
}
const updates = await buildUpdates(await fetchReleases(), fetchCommit);
await Bun.write(output, `${JSON.stringify(updates, null, 2)}\n`);
for (const [id, { beta, stable }] of Object.entries(updates.products)) {
  console.log(
    `${id}: stable ${stable?.version ?? "none"}, beta ${beta?.version ?? "none"}`
  );
}
