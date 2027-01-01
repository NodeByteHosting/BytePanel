import { findModule } from "../modules";
import { fetchReleases, moduleVersions } from "../src/releases";

const [module, version, prerelease] = process.argv.slice(2);
if (!module || !version) {
  throw new Error("Usage: module-versions.ts <module> <version> <prerelease>");
}
findModule(module);
const { missing, versions } = moduleVersions(await fetchReleases(), {
  module,
  prerelease: prerelease === "true",
  version,
});
if (missing.length > 0) {
  console.error(
    `::warning::This release has no web installer, because it needs a release of every module and there is none of: ${missing.join(", ")}`
  );
} else {
  console.log(JSON.stringify(versions));
}
