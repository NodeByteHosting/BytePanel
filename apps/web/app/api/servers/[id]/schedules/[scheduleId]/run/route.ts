import { NextResponse } from "next/server";

import { prisma } from "@/lib/db";
import { emitActivity } from "@/lib/events/emit";
import { claimSchedule, executeSchedule } from "@/lib/schedules/runner";
import { requestIp } from "@/lib/servers/access";
import { daemonRoute } from "@/lib/servers/route";

export const runtime = "nodejs";

interface Params {
  id: string;
  scheduleId: string;
}

export const POST = daemonRoute<Params>(
  "admin",
  async ({ access, params, request }) => {
    const schedule = await prisma.schedule.findFirst({
      where: { id: params.scheduleId, serverId: access.server.id },
    });
    if (!schedule) {
      return NextResponse.json(
        { error: "Schedule not found" },
        { status: 404 }
      );
    }
    if (!(await claimSchedule(schedule.id))) {
      return NextResponse.json(
        { error: "This schedule is already running" },
        { status: 409 }
      );
    }
    await emitActivity({
      actorId: access.user.id,
      ip: requestIp(request.headers),
      message: `Manually ran schedule "${schedule.name}"`,
      phase: "server:schedule.run",
      serverId: access.server.id,
    });
    // Detached on purpose: task delays can outlast any request lifetime.
    void executeSchedule(schedule.id).catch(() => null);
    return NextResponse.json({ ok: true }, { status: 202 });
  }
);
