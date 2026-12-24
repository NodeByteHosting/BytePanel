import { NextResponse } from "next/server";

import { prisma } from "@/lib/db";
import { emitActivity } from "@/lib/events/emit";
import { computeNextRun } from "@/lib/schedules/runner";
import { scheduleInputSchema } from "@/lib/schedules/tasks";
import { toScheduleView } from "@/lib/schedules/view";
import { requestIp } from "@/lib/servers/access";
import { daemonRoute } from "@/lib/servers/route";

export const runtime = "nodejs";

interface Params {
  id: string;
  scheduleId: string;
}

const patchSchema = scheduleInputSchema.partial();

export const PATCH = daemonRoute<Params>(
  "admin",
  async ({ access, params, request }) => {
    const parsed = patchSchema.safeParse(
      await request.json().catch(() => null)
    );
    if (!parsed.success) {
      return NextResponse.json(
        { error: parsed.error.issues[0]?.message ?? "Invalid body" },
        { status: 400 }
      );
    }
    const existing = await prisma.schedule.findFirst({
      where: { id: params.scheduleId, serverId: access.server.id },
    });
    if (!existing) {
      return NextResponse.json(
        { error: "Schedule not found" },
        { status: 404 }
      );
    }
    const input = parsed.data;
    const merged = {
      cron: input.cron ?? existing.cron,
      isActive: input.isActive ?? existing.isActive,
      timezone: input.timezone ?? existing.timezone,
    };
    const schedule = await prisma.schedule.update({
      data: {
        ...input,
        nextRunAt: merged.isActive ? computeNextRun(merged) : null,
      },
      where: { id: existing.id },
    });
    await emitActivity({
      actorId: access.user.id,
      ip: requestIp(request.headers),
      message: `Updated schedule "${schedule.name}"`,
      phase: "server:schedule.update",
      serverId: access.server.id,
    });
    return NextResponse.json({ schedule: toScheduleView(schedule) });
  }
);

export const DELETE = daemonRoute<Params>(
  "admin",
  async ({ access, params, request }) => {
    const existing = await prisma.schedule.findFirst({
      where: { id: params.scheduleId, serverId: access.server.id },
    });
    if (!existing) {
      return NextResponse.json(
        { error: "Schedule not found" },
        { status: 404 }
      );
    }
    await prisma.schedule.delete({ where: { id: existing.id } });
    await emitActivity({
      actorId: access.user.id,
      ip: requestIp(request.headers),
      message: `Deleted schedule "${existing.name}"`,
      phase: "server:schedule.delete",
      serverId: access.server.id,
    });
    return NextResponse.json({ ok: true });
  }
);
