"use client";

import { BANNED_ERROR, BANNED_SIGN_IN_PATH } from "@/lib/bans";

export const signedOutTarget = (
  res: Pick<Response, "redirected" | "status" | "url">,
  location: Pick<Location, "origin" | "pathname" | "search">
): string | null => {
  const url = new URL(res.url || "/", location.origin);
  const redirected =
    res.redirected &&
    url.origin === location.origin &&
    url.pathname === "/sign-in";
  if (!redirected && res.status !== 401) {
    return null;
  }
  if (redirected && url.searchParams.get("error") === BANNED_ERROR) {
    return BANNED_SIGN_IN_PATH;
  }
  const next = `${location.pathname}${location.search}`;
  return `/sign-in?${new URLSearchParams({ next })}`;
};

export const apiFetch = async (
  input: string,
  init?: RequestInit
): Promise<Response> => {
  const res = await fetch(input, init);
  const target = signedOutTarget(res, window.location);
  if (!target) {
    return res;
  }
  window.location.assign(target);
  return Promise.race<never>([]);
};
