import { randomBytes } from "node:crypto";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { networkInterfaces, tmpdir } from "node:os";
import path from "node:path";
import { parseArgs } from "node:util";

import { version } from "../package.json";
import { MODULES } from "../modules";
import { createApi } from "./api";
import { branchSource, RELEASES } from "./files";
import type { Source } from "./files";
import type { Versions } from "./request";
import page from "./ui/index.html";

declare const __COMMIT__: string;
const commit = typeof __COMMIT__ === "undefined" ? "" : __COMMIT__;
/** The branch this installer was built from, if it isn't from a release. */
declare const __BRANCH__: string;
const builtFrom = typeof __BRANCH__ === "undefined" ? "" : __BRANCH__;

declare const __VERSIONS__: Versions | null;
const released = typeof __VERSIONS__ === "undefined" ? null : __VERSIONS__;

const allAt = (at: string): Versions =>
  Object.fromEntries(MODULES.map((def) => [def.id, at]));

const label = released
  ? MODULES.map((def) => `${def.name} ${released[def.id]}`).join(", ")
  : version;

const IDLE_LIMIT = 60 * 60_000;

const HELP = `BytePanel installer (${label})

Usage: bytepanel [options]

Opens a web page to install, change, update or remove BytePanel modules.

  --branch <name>  For development: install the latest commit of a branch instead of a release.
  --dir <path>     Where BytePanel lives (default /opt/bytepanel)
  --port <number>  Port for the page (default 8090)
  --https          Encrypt the page with a self-signed certificate (browsers will warn)
  --local          Only listen on this machine. Use an SSH tunnel to reach it.
  --source <path>  Use module files from a local checkout instead of a release
  --version        Print the module versions it installs
  --help           Print this help
`;

const { values } = parseArgs({
  options: {
    branch: { type: "string" },
    dir: { default: "/opt/bytepanel", type: "string" },
    help: { type: "boolean" },
    https: { type: "boolean" },
    local: { type: "boolean" },
    port: { default: "8090", type: "string" },
    source: { type: "string" },
    version: { type: "boolean" },
  },
});

const branch = values.branch ?? (values.source ? "" : builtFrom);

const chooseSource = async (): Promise<{
  commit: string;
  source: Source;
  versions: Versions;
}> => {
  if (values.branch && values.source) {
    throw new Error("Use either --branch or --source, not both");
  }
  if (values.source) {
    return {
      commit,
      source: { kind: "checkout", path: path.resolve(values.source) },
      versions: allAt(version),
    };
  }
  if (branch) {
    const found = await branchSource(branch);
    return {
      commit: found.source.commit,
      source: found.source,
      versions: allAt(found.version),
    };
  }
  if (!released) {
    throw new Error(
      "This installer wasn't built for a release. Use --branch or --source."
    );
  }
  return { commit, source: RELEASES, versions: released };
};

/** For --https: encrypts the page before the server has a domain. */
const selfSignedCertificate = async () => {
  const dir = await mkdtemp(path.join(tmpdir(), "bytepanel-tls-"));
  try {
    const openssl = Bun.spawnSync(
      [
        "openssl",
        "req",
        "-x509",
        "-newkey",
        "rsa:2048",
        "-nodes",
        "-days",
        "7",
        "-subj",
        "/CN=BytePanel installer",
        "-keyout",
        "key.pem",
        "-out",
        "cert.pem",
      ],
      { cwd: dir, stderr: "pipe" }
    );
    if (openssl.exitCode !== 0) {
      throw new Error(
        `Could not create a certificate: ${openssl.stderr.toString().trim()}`
      );
    }
    const [cert, key] = await Promise.all([
      readFile(path.join(dir, "cert.pem"), "utf-8"),
      readFile(path.join(dir, "key.pem"), "utf-8"),
    ]);
    const fingerprint = new Bun.CryptoHasher("sha256")
      .update(Buffer.from(cert.replaceAll(/-----[^-]+-----|\s/gu, ""), "base64"))
      .digest("hex")
      .toUpperCase()
      .replaceAll(/(..)(?=.)/gu, "$1:");
    return { cert, fingerprint, key };
  } finally {
    await rm(dir, { force: true, recursive: true });
  }
};

const addresses = () =>
  Object.entries(networkInterfaces())
    // Docker's own networks aren't reachable from outside.
    .filter(([name]) => !/^(?:docker|br-|veth)/u.test(name))
    .flatMap(([, list]) => list ?? [])
    .filter((a) => a.family === "IPv4" && !a.internal)
    .map((a) => a.address);

const main = async () => {
  if (values.help || values.version) {
    console.log(values.help ? HELP : label);
    return;
  }
  const port = Number(values.port);
  if (!Number.isInteger(port) || port < 1 || port > 65_535) {
    throw new Error("--port must be a number between 1 and 65535");
  }
  if (!values.source && process.getuid?.() !== 0) {
    throw new Error("Run this as root, for example: sudo bytepanel");
  }

  const chosen = await chooseSource();
  const token = randomBytes(24).toString("base64url");
  const tls = values.https ? await selfSignedCertificate() : undefined;
  let lastUsed = Date.now();
  const api = createApi({
    commit: chosen.commit,
    dir: path.resolve(values.dir),
    onFinish: () => {
      console.log("Finished. Run `bytepanel` any time to change your modules.");
      // Leaves time for the reply to reach the browser.
      setTimeout(() => process.exit(0), 500);
    },
    source: chosen.source,
    token,
    versions: chosen.versions,
  });

  Bun.serve({
    development: false,
    hostname: values.local ? "127.0.0.1" : "0.0.0.0",
    port,
    routes: {
      "/": page,
      "/*": () => new Response("Not found", { status: 404 }),
      "/api/*": (request) => {
        lastUsed = Date.now();
        return api.handle(request);
      },
    },
    tls: tls && { cert: tls.cert, key: tls.key },
  });

  setInterval(() => {
    if (!api.isBusy() && Date.now() - lastUsed > IDLE_LIMIT) {
      console.log("Closing after an hour without use. Run `bytepanel` to reopen.");
      process.exit(0);
    }
  }, 60_000);

  const hosts = values.local ? ["127.0.0.1"] : addresses();
  const scheme = tls ? "https" : "http";
  console.log(`\nBytePanel installer (${label})\n\nOpen this link in your browser:\n`);
  // The token goes after "#", which browsers never send to a server or log.
  for (const host of hosts.length > 0 ? hosts : ["<server address>"]) {
    console.log(`  ${scheme}://${host}:${port}/#${token}`);
  }
  if (!values.local) {
    console.log(
      "\nIf that is a private address, use your server's public one instead."
    );
  }
  if (!tls && !values.local) {
    console.log(
      `\nThis page isn't encrypted, so passwords you enter can be read on the network
between you and this server. Use --https, or --local with an SSH tunnel, to avoid that.`
    );
  }
  if (tls) {
    console.log(
      `\nYour browser will warn about the certificate, because it was made just now for
this page. Its SHA-256 fingerprint is:\n\n  ${tls.fingerprint}`
    );
  }
  if (branch) {
    console.log(
      `\nDevelopment mode: modules will be installed from ${Object.values(chosen.versions)[0]}, not a release.`
    );
  }
  console.log("\nAnyone with the link can change this server. Press Ctrl+C to stop.\n");
};

try {
  await main();
} catch (error) {
  console.error(error instanceof Error ? error.message : error);
  process.exit(1);
}
