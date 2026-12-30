import { expect, test } from "bun:test";

import { updatesSchema } from "../../../packages/protocol/updates";
import { compareVersions } from "../../../packages/protocol/version";
import { buildUpdates, moduleVersions } from "../src/releases";
import type { GithubRelease } from "../src/releases";
import { planChanges } from "../src/request";
import { emptyState } from "../src/state";
import { gamepanelRequest, requestFor, VERSIONS } from "./helpers";

const release = (
  tag: string,
  files: string[],
  change: Partial<GithubRelease> = {}
): GithubRelease => ({
  assets: files.map((name) => ({ name })),
  draft: false,
  html_url: `https://example.com/${tag}`,
  name: tag,
  prerelease: tag.includes("beta"),
  published_at: "2026-12-30T00:00:00Z",
  tag_name: tag,
  ...change,
});
const panel = (v: string) =>
  release(`panel-v${v}`, [
    `bytepanel-panel-v${v}.zip`,
    `bytepanel-module-gamepanel-v${v}.tar.gz`,
  ]);
const bytepay = (v: string, change?: Partial<GithubRelease>) =>
  release(`bytepay-v${v}`, [`bytepanel-module-bytepay-v${v}.tar.gz`], change);

const commitOf = (tag: string) =>
  Promise.resolve({ date: null, message: tag, sha: "abc", url: "" });

test("each product gets its own newest release", async () => {
  const updates = await buildUpdates(
    [
      bytepay("9.0.0", { draft: true }),
      bytepay("0.3.0"),
      panel("1.1.0-beta10"),
      panel("1.1.0-beta2"),
      panel("1.0.0"),
      release("panel-v1.0.0-beta2", [
        "bytepanel-panel-v1.0.0-beta2.zip",
        "bytepanel-agent-v1.0.0-beta2-linux-x64.zip",
      ]),
    ],
    commitOf
  );
  const { products } = updatesSchema.parse(updates);
  expect(products.bytepay.stable?.version).toBe("0.3.0");
  expect(products.panel.stable?.version).toBe("1.0.0");
  expect(products.panel.beta?.version).toBe("1.1.0-beta10");
  expect(products.agent.beta?.version).toBe("1.0.0-beta2");
  expect(products.agent.beta?.tag).toBe("panel-v1.0.0-beta2");
  expect(products.agent.stable).toBeNull();
});

test("an installer gets the newest version of the other modules", () => {
  const releases = [panel("1.1.0-beta1"), panel("1.0.0")];
  const versions = (prerelease: boolean) =>
    moduleVersions(releases, {
      module: "bytepay",
      prerelease,
      version: "0.4.0",
    }).versions;
  expect(versions(false)).toEqual({ bytepay: "0.4.0", gamepanel: "1.0.0" });
  expect(versions(true)).toEqual({
    bytepay: "0.4.0",
    gamepanel: "1.1.0-beta1",
  });
  expect(
    moduleVersions([], { module: "gamepanel", prerelease: false, version: "1.0.0" })
      .missing
  ).toEqual(["bytepay"]);
});

test("compares pre-releases by number", () => {
  const sorted = ["1.0.0", "1.0.0-beta10", "0.9.0", "1.0.0-beta2"].toSorted(
    compareVersions
  );
  expect(sorted).toEqual(["0.9.0", "1.0.0-beta2", "1.0.0-beta10", "1.0.0"]);
});

test("updates a module, but never to an older version", () => {
  const request = requestFor({ gamepanel: gamepanelRequest() });
  const { state } = planChanges(emptyState(), request, VERSIONS);
  Object.assign(state.modules.gamepanel ?? {}, {
    setupDone: true,
    status: "installed",
  });
  const at = (gamepanel: string) =>
    planChanges(state, request, { ...VERSIONS, gamepanel });
  expect(at("1.3.0").actions.map((a) => a.text)).toEqual([
    "Update GamePanel from 1.2.0 to 1.3.0",
  ]);
  expect(at("1.1.0").actions).toEqual([]);
  expect(at("1.1.0").state.modules.gamepanel?.version).toBe("1.2.0");
  expect(at("main@0123456").actions).toHaveLength(1);
});
