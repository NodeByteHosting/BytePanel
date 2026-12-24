import { NextResponse } from "next/server";
import { ulid } from "ulid";

import { prisma } from "@/lib/db";
import { emitActivity } from "@/lib/events/emit";
import { computeNextRun } from "@/lib/schedules/runner";
import {
  MAX_SCHEDULES_PER_SERVER,
  scheduleInputSchema,
} from "@/lib/schedules/tasks";
import { toScheduleView } from "@/lib/schedules/view";
import { requestIp } from "@/lib/servers/access";
import { daemonRoute } from "@/lib/servers/route";

export const runtime = "nodejs";

export const GET = daemonRoute("admin", async ({ access }) => {
  const schedules = await prisma.schedule.findMany({
    orderBy: { createdAt: "asc" },
    where: { serverId: access.server.id },
  });
  return NextResponse.json({
    backupLimit: access.server.backupLimit,
    schedules: schedules.map(toScheduleView),
  });
});

export const POST = daemonRoute("admin", async ({ access, request }) => {
  const parsed = scheduleInputSchema.safeParse(
    await request.json().catch(() => null)
  );
  if (!parsed.success) {
    return NextResponse.json(
      { error: parsed.error.issues[0]?.message ?? "Invalid body" },
      { status: 400 }
    );
  }
  const { server } = access;
  const count = await prisma.schedule.count({ where: { serverId: server.id } });
  if (count >= MAX_SCHEDULES_PER_SERVER) {
    return NextResponse.json(
      {
        error: `A server can have at most ${MAX_SCHEDULES_PER_SERVER} schedules.`,
      },
      { status: 400 }
    );
  }
  const input = parsed.data;
  const schedule = await prisma.schedule.create({
    data: {
      cron: input.cron,
      id: ulid(),
      isActive: input.isActive,
      name: input.name,
      nextRunAt: input.isActive ? computeNextRun(input) : null,
      onlyWhenOnline: input.onlyWhenOnline,
      serverId: server.id,
      tasks: input.tasks,
      timezone: input.timezone,
    },
  });
  await emitActivity({
    actorId: access.user.id,
    ip: requestIp(request.headers),
    message: `Created schedule "${schedule.name}"`,
    phase: "server:schedule.create",
    serverId: server.id,
  });
  return NextResponse.json(
    { schedule: toScheduleView(schedule) },
    { status: 201 }
  );
});
