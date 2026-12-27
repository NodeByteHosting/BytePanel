// Opens the compiled installer in a real browser and checks that the page draws.
// Tests run from source, so they can't catch a bundle that breaks when compiled.
// Usage: bun run smoke [binary]. Set CHROME to use another Chromium browser.
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

const binary = path.resolve(
  process.argv[2] ?? "dist/bytepanel-installer-linux-x64"
);
const chrome = process.env.CHROME ?? "google-chrome";
const port = 18_090;
const dir = mkdtempSync(path.join(tmpdir(), "bytepanel-smoke-"));

const server = Bun.spawn(
  [binary, "--local", "--source", ".", "--dir", dir, "--port", String(port)],
  { stderr: "inherit", stdout: "pipe" }
);

const readLink = async () => {
  let output = "";
  for await (const chunk of server.stdout.pipeThrough(new TextDecoderStream())) {
    output += chunk;
    const link = /http:\/\/\S+#\S+(?=\s)/u.exec(output)?.[0];
    if (link) {
      return link;
    }
  }
  throw new Error("The installer stopped before printing its link");
};

let failure: string | undefined;
try {
  const browser = Bun.spawnSync(
    [
      chrome,
      "--headless=new",
      "--no-sandbox",
      "--disable-gpu",
      `--user-data-dir=${path.join(dir, "browser")}`,
      "--virtual-time-budget=10000",
      "--dump-dom",
      await readLink(),
    ],
    { stderr: "pipe", timeout: 60_000 }
  );
  const page = browser.stdout.toString();
  if (!page.includes("Choose your modules")) {
    failure = `The page didn't draw.\n${page}\n${browser.stderr.toString()}`;
  }
} catch (error) {
  failure = String(error);
} finally {
  server.kill();
  await server.exited;
  rmSync(dir, { force: true, maxRetries: 10, recursive: true, retryDelay: 200 });
}

if (failure) {
  console.error(failure);
  process.exit(1);
}
console.log("The compiled installer page draws");
