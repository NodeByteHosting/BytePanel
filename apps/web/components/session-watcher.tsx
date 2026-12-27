"use client";

import { usePathname } from "next/navigation";
import { useCallback, useEffect, useRef } from "react";

import { apiFetch } from "@/lib/api-fetch";

const CHECK_INTERVAL_MS = 5000;
const CHECK_TIMEOUT_MS = 10_000;

export const SessionWatcher = () => {
  const pathname = usePathname();
  const checkedPath = useRef(pathname);
  const checking = useRef(false);

  const check = useCallback(async () => {
    if (checking.current || document.hidden) {
      return;
    }
    checking.current = true;
    try {
      await apiFetch("/api/account/session", {
        cache: "no-store",
        signal: AbortSignal.timeout(CHECK_TIMEOUT_MS),
      });
    } catch {
      // Offline or slow: the next check tries again.
    }
    checking.current = false;
  }, []);

  useEffect(() => {
    if (checkedPath.current !== pathname) {
      checkedPath.current = pathname;
      void check();
    }
  }, [check, pathname]);

  useEffect(() => {
    const timer = setInterval(check, CHECK_INTERVAL_MS);
    document.addEventListener("visibilitychange", check);
    return () => {
      clearInterval(timer);
      document.removeEventListener("visibilitychange", check);
    };
  }, [check]);

  return null;
};
