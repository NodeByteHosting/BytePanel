// Compiles the installer into one file per platform: bun run build [target...]
const commit =
  process.env.BYTEPANEL_COMMIT_SHA ??
  Bun.spawnSync(["git", "rev-parse", "HEAD"]).stdout.toString().trim();

// Set by install.sh --branch, so running `bytepanel` later stays on the branch.
const branch = process.env.BYTEPANEL_BRANCH ?? "";

const versions: unknown = JSON.parse(
  process.env.BYTEPANEL_MODULE_VERSIONS || "null"
);

const targets = process.argv.slice(2);

// "baseline" also runs on older x64 processors, which cheap servers often have.
const TARGETS: Record<string, string> = {
  arm64: "bun-linux-arm64",
  x64: "bun-linux-x64-baseline",
};

for (const name of targets.length > 0 ? targets : Object.keys(TARGETS)) {
  const target = TARGETS[name];
  if (!target) {
    throw new Error(`Unknown target "${name}"`);
  }
  const build = Bun.spawnSync(
    [
      process.execPath,
      "build",
      "--compile",
      "--minify",
      // Not a NODE_ENV define: Bun 1.3 then pairs development JSX with
      // production React, and the page crashes before it draws anything.
      "--production",
      `--target=${target}`,
      "--define",
      `__COMMIT__=${JSON.stringify(commit)}`,
      "--define",
      `__BRANCH__=${JSON.stringify(branch)}`,
      "--define",
      `__VERSIONS__=${JSON.stringify(versions)}`,
      "./src/index.ts",
      "--outfile",
      `dist/bytepanel-installer-linux-${name}`,
    ],
    { stderr: "inherit", stdout: "inherit" }
  );
  if (build.exitCode !== 0) {
    process.exit(build.exitCode ?? 1);
  }
}
