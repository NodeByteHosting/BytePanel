import "server-only";
import { NextResponse } from "next/server";

import { DEMO_DISABLED_MESSAGE, isDemoUserId } from "./constants";

export const isDemoUser = (user: { id: string } | null | undefined): boolean =>
  isDemoUserId(user?.id);

export const demoForbidden = () =>
  NextResponse.json({ error: DEMO_DISABLED_MESSAGE }, { status: 403 });

export const demoFailure = () =>
  ({ error: DEMO_DISABLED_MESSAGE, ok: false }) as const;
