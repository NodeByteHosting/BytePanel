import "server-only";
import {
  compareVersions,
  UPDATES_URL,
  updatesSchema,
} from "@bytepanel/protocol";
import type { Product, ProductRelease } from "@bytepanel/protocol";

import { prisma } from "@/lib/db";
import { env } from "@/lib/env";
import { SETTINGS_ID } from "@/lib/settings";

export const UPDATE_CHECK_TAG = "update-check";
const REVALIDATE_SECONDS = 60 * 60;

export const PANEL_BUILD = {
  commit: process.env.BYTEPANEL_COMMIT_SHA || null,
  version: process.env.BYTEPANEL_PANEL_VERSION ?? "0.0.0",
};

export const getUpdateBeta = async (): Promise<boolean> => {
  const row = await prisma.panelSettings.findUnique({
    select: { updateBeta: true },
    where: { id: SETTINGS_ID },
  });
  return row?.updateBeta ?? false;
};

export type Result<T> = { ok: true; data: T } | { ok: false; error: string };

export type UpdateStatus = "current" | "outdated" | "ahead" | "unknown";

export const shortSha = (sha: string | null | undefined) =>
  sha ? sha.slice(0, 7) : null;

export const commitUrl = (sha: string) =>
  `https://github.com/NodeByteHosting/BytePanel/commit/${sha}`;

export const getLatestRelease = async (
  product: Product,
  { beta = false }: { beta?: boolean } = {}
): Promise<Result<ProductRelease>> => {
  try {
    const res = await fetch(env.UPDATE_CHECK_URL ?? UPDATES_URL, {
      next: { revalidate: REVALIDATE_SECONDS, tags: [UPDATE_CHECK_TAG] },
      signal: AbortSignal.timeout(10_000),
    });
    if (!res.ok) {
      throw new Error(`the update server answered HTTP ${res.status}`);
    }
    const parsed = updatesSchema.safeParse(await res.json());
    if (!parsed.success) {
      throw new Error("the update server sent an unexpected answer");
    }
    const release = parsed.data.products[product][beta ? "beta" : "stable"];
    if (!release) {
      throw new Error(
        beta
          ? "nothing has been released yet"
          : "there is no stable release yet"
      );
    }
    return { data: release, ok: true };
  } catch (error) {
    return {
      error: error instanceof Error ? error.message : "update check failed",
      ok: false,
    };
  }
};

export const updateStatus = (
  current: { version: string },
  latest: ProductRelease | null
): UpdateStatus => {
  if (!latest) {
    return "unknown";
  }
  const cmp = compareVersions(current.version, latest.version);
  if (cmp < 0) {
    return "outdated";
  }
  return cmp > 0 ? "ahead" : "current";
};
