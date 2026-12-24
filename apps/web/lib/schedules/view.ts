import "server-only";
import type { Schedule } from "@prisma/client";

import { parseStoredTasks } from "./tasks";
import type { ScheduleView } from "./tasks";

export const toScheduleView = (schedule: Schedule): ScheduleView => ({
  cron: schedule.cron,
  id: schedule.id,
  isActive: schedule.isActive,
  isProcessing: schedule.isProcessing,
  lastError: schedule.lastError,
  lastRunAt: schedule.lastRunAt?.toISOString() ?? null,
  lastStatus: schedule.lastStatus,
  name: schedule.name,
  nextRunAt: schedule.nextRunAt?.toISOString() ?? null,
  onlyWhenOnline: schedule.onlyWhenOnline,
  tasks: parseStoredTasks(schedule.tasks),
  timezone: schedule.timezone,
});
