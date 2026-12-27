import { createHash } from "node:crypto";
import { setTimeout as delay } from "node:timers/promises";

import type { Redis } from "ioredis";

export const BANNED_SESSION_SECONDS = 60 * 60 * 24 * 30;

type SessionStore = Pick<Redis, "get" | "set">;

const STORE_TIMEOUT_MS = 1000;

const orTimeOut = <T>(work: Promise<T>, ms: number): Promise<T> =>
  Promise.race([
    work,
    delay(ms).then(() => {
      throw new Error("Timed out waiting for Redis");
    }),
  ]);

const storageKey = (token: string) =>
  `bytepanel:banned-session:${createHash("sha256").update(token).digest("hex")}`;

export const rememberBannedSessions = async (
  store: SessionStore,
  userId: string,
  tokens: string[],
  timeoutMs = STORE_TIMEOUT_MS
): Promise<void> => {
  await orTimeOut(
    Promise.all(
      tokens.map((token) =>
        store.set(storageKey(token), userId, "EX", BANNED_SESSION_SECONDS)
      )
    ),
    timeoutMs
  );
};

export const bannedSessionUser = (
  store: SessionStore,
  cookie: string,
  timeoutMs = STORE_TIMEOUT_MS
): Promise<string | null> =>
  orTimeOut(store.get(storageKey(cookie.split(".")[0] ?? "")), timeoutMs);
