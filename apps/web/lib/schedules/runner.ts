import "server-only";
import { setTimeout as setTimeoutPromise } from "node:timers/promises";

import type { Node, Schedule, Server } from "@prisma/client";

import type { Daemon } from "@/lib/daemon/client";
import { DaemonError, daemonFor } from "@/lib/daemon/client";
import { prisma } from "@/lib/db";
import { emitActivity } from "@/lib/events/emit";
import { defaultBackupName, startBackup } from "@/lib/servers/backups";
import { ServiceError } from "@/lib/servers/service";

import { nextRun } from "./cron";
import { describeTask, parseStoredTasks } from "./tasks";
import type { ScheduleTask } from "./tasks";

/** A run still marked processing after this long is assumed dead. */
const STALE_AFTER_MS = 3 * 60 * 60 * 1000;

export const computeNextRun = (
  schedule: Pick<Schedule, "cron" | "timezone">,
  after: Date = new Date()
): Date | null => {
  try {
    return nextRun(schedule.cron, after, schedule.timezone);
  } catch {
    return null;
  }
};

const sleep = (ms: number) => setTimeoutPromise(ms, undefined, { ref: false });

const errorMessage = (error: unknown): string => {
  if (error instanceof DaemonError || error instanceof ServiceError) {
    return error.message;
  }
  return error instanceof Error ? error.message : "Unknown error";
};

type ServerWithNode = Server & { node: Node };

/** Why a schedule can't run against this server right now, or null. */
const skipReason = async (
  server: (Server & { node: Node | null }) | null,
  schedule: Schedule,
  daemon: Daemon | null
): Promise<string | null> => {
  if (!server || server.deletedAt || !server.node || !daemon) {
    return "Server is not deployed";
  }
  if (server.status) {
    return `Server is ${server.status.replaceAll("_", " ")}`;
  }
  if (schedule.onlyWhenOnline) {
    const details = await daemon.getServer(server.uuid);
    if (details.utilization.state !== "running") {
      return "Server was offline";
    }
  }
  return null;
};

const runTask = async (
  task: ScheduleTask,
  schedule: Schedule,
  server: ServerWithNode,
  daemon: Daemon
): Promise<void> => {
  const prefix = `Schedule "${schedule.name}"`;
  const metadata = { scheduleId: schedule.id };
  switch (task.type) {
    case "power": {
      await daemon.power(server.uuid, task.action);
      await emitActivity({
        message: `${prefix}: sent power action ${task.action}`,
        metadata,
        phase: `server:power.${task.action}`,
        serverId: server.id,
      });
      return;
    }
    case "backup": {
      const { backup, rotated } = await startBackup(server, daemon, {
        ignored: task.ignored,
        name: defaultBackupName("Scheduled"),
        rotate: task.rotate,
      });
      if (rotated) {
        await emitActivity({
          message: `${prefix}: deleted oldest backup "${rotated.name}" to make room`,
          metadata,
          phase: "server:backup.delete",
          serverId: server.id,
        });
      }
      await emitActivity({
        message: `${prefix}: started backup "${backup.name}"`,
        metadata,
        phase: "server:backup.start",
        serverId: server.id,
      });
      return;
    }
    case "command": {
      await daemon.sendCommands(server.uuid, [task.command]);
      await emitActivity({
        message: `${prefix}: ran command "${task.command}"`,
        metadata,
        phase: "server:schedule.command",
        serverId: server.id,
      });
      return;
    }
    default: {
      throw new ServiceError("Unknown task type");
    }
  }
};

/**
 * Executes a schedule that has already been claimed (isProcessing = true).
 * Tasks run in order; the first failure stops the run.
 */
export const executeSchedule = async (scheduleId: string): Promise<void> => {
  const schedule = await prisma.schedule.findUnique({
    include: { server: { include: { node: true } } },
    where: { id: scheduleId },
  });
  if (!schedule) {
    return;
  }
  const { server } = schedule;
  const daemon = server.node ? daemonFor(server.node) : null;
  let status = "ok";
  let lastError: string | null = null;
  try {
    const reason = await skipReason(server, schedule, daemon);
    if (reason) {
      status = "skipped";
      lastError = reason;
    } else {
      const tasks = parseStoredTasks(schedule.tasks);
      for (const [index, task] of tasks.entries()) {
        if (task.delaySeconds > 0) {
          // Tasks run strictly in order, waiting between them.
          // oxlint-disable-next-line no-await-in-loop
          await sleep(task.delaySeconds * 1000);
        }
        try {
          // oxlint-disable-next-line no-await-in-loop
          await runTask(
            task,
            schedule,
            server as ServerWithNode,
            daemon as Daemon
          );
        } catch (error) {
          status = "failed";
          lastError = `Task ${index + 1} (${describeTask(task)}): ${errorMessage(error)}`;
          break;
        }
      }
    }
  } catch (error) {
    status = "failed";
    lastError = errorMessage(error);
  }
  await prisma.schedule.updateMany({
    data: { isProcessing: false, lastError, lastStatus: status },
    where: { id: schedule.id },
  });
  if (status === "failed") {
    await emitActivity({
      message: `Schedule "${schedule.name}" failed: ${lastError}`,
      metadata: { scheduleId: schedule.id },
      phase: "server:schedule.fail",
      serverId: server.id,
    }).catch(() => null);
  }
};

/**
 * Atomically marks a schedule as processing. Returns false if another run
 * already holds it. For cron runs, pass the nextRunAt that was seen as due
 * (so two sweepers can't both claim one occurrence) and the next one to set.
 */
export const claimSchedule = async (
  scheduleId: string,
  cron?: { due: Date | null; next: Date | null }
): Promise<boolean> => {
  const now = new Date();
  const { count } = await prisma.schedule.updateMany({
    data: {
      isProcessing: true,
      lastError: null,
      lastRunAt: now,
      lastStatus: "running",
      ...(cron ? { nextRunAt: cron.next } : {}),
    },
    where: {
      id: scheduleId,
      ...(cron ? { nextRunAt: cron.due } : {}),
      OR: [
        { isProcessing: false },
        { lastRunAt: { lt: new Date(now.getTime() - STALE_AFTER_MS) } },
      ],
    },
  });
  return count === 1;
};

/** Claims and starts every active schedule that is due. */
export const runDueSchedules = async (now: Date = new Date()) => {
  const due = await prisma.schedule.findMany({
    select: { cron: true, id: true, nextRunAt: true, timezone: true },
    take: 200,
    where: { isActive: true, nextRunAt: { lte: now } },
  });
  const runs: Promise<unknown>[] = [];
  for (const schedule of due) {
    const next = computeNextRun(schedule, now);
    // Claims are sequential so each one sees the previous run's outcome.
    if (
      // oxlint-disable-next-line no-await-in-loop
      await claimSchedule(schedule.id, { due: schedule.nextRunAt, next })
    ) {
      runs.push(executeSchedule(schedule.id).catch(() => null));
    } else {
      // Previous run still going: skip this occurrence but keep the cadence.
      // oxlint-disable-next-line no-await-in-loop
      await prisma.schedule.updateMany({
        data: { nextRunAt: next },
        where: { id: schedule.id, nextRunAt: schedule.nextRunAt },
      });
    }
  }
  return runs;
};
