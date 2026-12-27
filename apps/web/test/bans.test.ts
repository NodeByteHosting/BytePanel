import { describe, expect, test } from "bun:test";

import { signedOutTarget } from "@/lib/api-fetch";
import {
  BANNED_SESSION_SECONDS,
  bannedSessionUser,
  rememberBannedSessions,
} from "@/lib/banned-sessions";
import { BANNED_ERROR, isBanned } from "@/lib/bans";
import { createSseResponse } from "@/lib/sse/stream";

describe("isBanned", () => {
  const now = new Date("2026-01-01T00:00:00Z");

  test("permanent and running bans count, expired ones don't", () => {
    expect(isBanned({ banExpires: null, banned: true }, now)).toBe(true);
    expect(
      isBanned({ banExpires: "2026-01-02T00:00:00Z", banned: true }, now)
    ).toBe(true);
    expect(
      isBanned({ banExpires: new Date("2025-12-31"), banned: true }, now)
    ).toBe(false);
  });

  test("everyone else is allowed", () => {
    expect(isBanned({ banned: false }, now)).toBe(false);
    expect(isBanned(null, now)).toBe(false);
  });
});

describe("banned sessions", () => {
  test("are recognised by cookie without storing the token", async () => {
    const values = new Map<string, string>();
    const expiries: number[] = [];
    const store = {
      get: (key: string) => Promise.resolve(values.get(key) ?? null),
      set: (key: string, value: string, _mode: string, seconds: number) => {
        values.set(key, value);
        expiries.push(seconds);
        return Promise.resolve("OK");
      },
    } as never;
    await rememberBannedSessions(store, "usr", ["tok1", "tok2"]);
    expect(await bannedSessionUser(store, "tok1.signature%3D")).toBe("usr");
    expect(await bannedSessionUser(store, "other.signature")).toBeNull();
    expect(expiries).toEqual([BANNED_SESSION_SECONDS, BANNED_SESSION_SECONDS]);
    expect([...values.keys()].join(",")).not.toContain("tok1");
  });
});

const res = (status: number, redirected = false, path = "/api/x") => ({
  redirected,
  status,
  url: `https://panel.test${path}`,
});

test("an unresponsive store fails fast instead of hanging", async () => {
  const stuck = Promise.withResolvers<never>().promise;
  const store = { get: () => stuck, set: () => stuck } as never;
  await expect(bannedSessionUser(store, "tok.sig", 10)).rejects.toThrow();
  await expect(
    rememberBannedSessions(store, "usr", ["tok"], 10)
  ).rejects.toThrow();
});

describe("signedOutTarget", () => {
  const here = {
    origin: "https://panel.test",
    pathname: "/dashboard/a",
    search: "?tab=1",
  };

  test("sends banned users to a URL with only the ban reason", () => {
    expect(
      signedOutTarget(res(200, true, `/sign-in?error=${BANNED_ERROR}`), here)
    ).toBe(`/sign-in?error=${BANNED_ERROR}`);
  });

  test("treats 401 as signed out but not 403 or other redirects", () => {
    expect(signedOutTarget(res(401), here)).toBe(
      "/sign-in?next=%2Fdashboard%2Fa%3Ftab%3D1"
    );
    expect(signedOutTarget(res(403), here)).toBeNull();
    expect(signedOutTarget(res(200), here)).toBeNull();
    expect(signedOutTarget(res(200, true, "/dashboard"), here)).toBeNull();
  });
});

describe("event streams", () => {
  test("end as soon as the user is no longer allowed", async () => {
    let fetched = false;
    const body = await createSseResponse({
      authorize: () => Promise.resolve(false),
      fetchSince: () => {
        fetched = true;
        return Promise.resolve([]);
      },
      initialCursor: 0,
    }).text();
    expect(body).toContain('"reason":"unauthorized"');
    expect(fetched).toBe(false);
  });
});
