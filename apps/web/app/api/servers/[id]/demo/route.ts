import { POWER_ACTIONS, WS_EVENTS } from "@bytepanel/protocol";
import type { DaemonPermission } from "@bytepanel/protocol";
import { NextResponse } from "next/server";
import { z } from "zod";

import { isDemoNode } from "@/lib/demo/constants";
import { demoCommand, demoPower, demoSnapshot } from "@/lib/demo/daemon";
import { emitActivity } from "@/lib/events/emit";
import { getServerAccess, requestIp } from "@/lib/servers/access";
import { daemonPermissionsFor } from "@/lib/servers/permissions";

// Stands in for the daemon websocket on the demo node: the browser polls GET
// for console lines, power state and stats, and POSTs commands and power
// actions.

export const runtime = "nodejs";

const demoAccess = async (id: string) => {
  const access = await getServerAccess(id, "viewer");
  return access && isDemoNode(access.server.node) ? access : null;
};

const notFound = () =>
  NextResponse.json({ error: "Not found" }, { status: 404 });

export const GET = async (
  request: Request,
  context: { params: Promise<{ id: string }> }
) => {
  const { id } = await context.params;
  const access = await demoAccess(id);
  if (!access) {
    return notFound();
  }
  const after = new URL(request.url).searchParams.get("after");
  const cursor = after === null ? Number.NaN : Math.trunc(Number(after));
  return NextResponse.json(
    await demoSnapshot(
      access.server.uuid,
      Number.isFinite(cursor) ? cursor : null
    ),
    { headers: { "cache-control": "no-store" } }
  );
};

const bodySchema = z.discriminatedUnion("event", [
  z.object({
    args: z.tuple([z.string().trim().min(1).max(2048)]),
    event: z.literal(WS_EVENTS.SEND_COMMAND),
  }),
  z.object({
    args: z.tuple([z.enum(POWER_ACTIONS)]),
    event: z.literal(WS_EVENTS.SET_STATE),
  }),
]);

const POWER_PERMISSION: Record<string, DaemonPermission> = {
  kill: "control.stop",
  restart: "control.restart",
  start: "control.start",
  stop: "control.stop",
};

export const POST = async (
  request: Request,
  context: { params: Promise<{ id: string }> }
) => {
  const { id } = await context.params;
  const access = await demoAccess(id);
  if (!access) {
    return notFound();
  }
  const parsed = bodySchema.safeParse(await request.json().catch(() => null));
  if (!parsed.success) {
    return NextResponse.json({ error: "Invalid request" }, { status: 400 });
  }
  const { server, role, isSystemAdmin, user } = access;
  if (server.status) {
    return NextResponse.json(
      { error: `Server is ${server.status.replaceAll("_", " ")}` },
      { status: 409 }
    );
  }
  const permissions = daemonPermissionsFor(role, isSystemAdmin);
  const [arg] = parsed.data.args;
  const needed =
    parsed.data.event === WS_EVENTS.SEND_COMMAND
      ? "control.console"
      : POWER_PERMISSION[arg];
  if (!needed || !permissions.includes(needed)) {
    return NextResponse.json(
      { error: "You don't have permission to do that" },
      { status: 403 }
    );
  }

  if (parsed.data.event === WS_EVENTS.SEND_COMMAND) {
    demoCommand(server.uuid, arg);
  } else {
    demoPower(server.uuid, parsed.data.args[0]);
    await emitActivity({
      actorId: user.id,
      ip: requestIp(request.headers),
      message: `Sent power action: ${arg}`,
      phase: `server:power.${arg}`,
      serverId: server.id,
    });
  }
  return NextResponse.json({ ok: true });
};
