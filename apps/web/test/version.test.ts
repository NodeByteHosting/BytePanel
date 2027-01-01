import { afterEach, describe, expect, test } from "bun:test";

import { getLatestRelease, updateStatus } from "@/lib/version";

const realFetch = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = realFetch;
});

const release = (tag: string, version: string) => ({
  commit: { date: null, message: "", sha: "abc", url: "" },
  name: tag,
  prerelease: version.includes("-"),
  publishedAt: null,
  tag,
  url: "",
  version,
});

const answer = (body: unknown, status = 200) => {
  globalThis.fetch = (() =>
    Promise.resolve(
      Response.json(body, { status })
    )) as unknown as typeof fetch;
};

describe("update check", () => {
  test("uses the product's own release and channel", async () => {
    answer({
      generatedAt: "",
      products: {
        agent: { beta: null, stable: null },
        bytepay: {
          beta: release("bytepay-v9.0.0", "9.0.0"),
          stable: release("bytepay-v9.0.0", "9.0.0"),
        },
        panel: {
          beta: release("panel-v1.1.0-beta1", "1.1.0-beta1"),
          stable: release("panel-v1.0.0", "1.0.0"),
        },
      },
    });
    const stable = await getLatestRelease("panel");
    const beta = await getLatestRelease("panel", { beta: true });
    expect(stable.ok && stable.data.version).toBe("1.0.0");
    expect(beta.ok && beta.data.version).toBe("1.1.0-beta1");
    const agent = await getLatestRelease("agent");
    expect(agent.ok).toBe(false);
    const latest = stable.ok ? stable.data : null;
    expect(updateStatus({ version: "1.0.0-beta2" }, latest)).toBe("outdated");
    expect(updateStatus({ version: "1.0.0" }, latest)).toBe("current");
  });

  test("reports a failure instead of throwing", async () => {
    answer({}, 404);
    const missing = await getLatestRelease("panel");
    expect(missing.ok).toBe(false);
    answer({ products: {} });
    const malformed = await getLatestRelease("panel");
    expect(malformed.ok).toBe(false);
  });
});
