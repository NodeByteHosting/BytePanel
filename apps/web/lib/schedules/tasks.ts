import { POWER_ACTIONS } from "@bytepanel/protocol";
import { z } from "zod";

import { isValidTimezone, validateCron } from "./cron";

export const MAX_SCHEDULES_PER_SERVER = 10;
export const MAX_TASKS_PER_SCHEDULE = 10;
/** Longest wait allowed before a single task. */
export const MAX_TASK_DELAY_SECONDS = 15 * 60;

const delay = z.number().int().min(0).max(MAX_TASK_DELAY_SECONDS).default(0);

export const scheduleTaskSchema = z.discriminatedUnion("type", [
  z.object({
    action: z.enum(POWER_ACTIONS),
    delaySeconds: delay,
    type: z.literal("power"),
  }),
  z.object({
    delaySeconds: delay,
    ignored: z.string().max(10_000).default(""),
    /** When the backup limit is reached, delete the oldest unlocked backup. */
    rotate: z.boolean().default(true),
    type: z.literal("backup"),
  }),
  z.object({
    command: z.string().trim().min(1).max(1000),
    delaySeconds: delay,
    type: z.literal("command"),
  }),
]);

export type ScheduleTask = z.infer<typeof scheduleTaskSchema>;
export type ScheduleTaskType = ScheduleTask["type"];

export const scheduleInputSchema = z.object({
  cron: z
    .string()
    .trim()
    .superRefine((value, ctx) => {
      const error = validateCron(value);
      if (error) {
        ctx.addIssue({ code: "custom", message: error });
      }
    }),
  isActive: z.boolean().default(true),
  name: z.string().trim().min(1).max(100),
  onlyWhenOnline: z.boolean().default(false),
  tasks: z.array(scheduleTaskSchema).min(1).max(MAX_TASKS_PER_SCHEDULE),
  timezone: z
    .string()
    .max(64)
    .default("UTC")
    .refine(isValidTimezone, "Unknown timezone"),
});

export type ScheduleInput = z.infer<typeof scheduleInputSchema>;

/** Parses stored task JSON, dropping anything that no longer validates. */
export const parseStoredTasks = (value: unknown): ScheduleTask[] => {
  const parsed = z.array(z.unknown()).safeParse(value);
  if (!parsed.success) {
    return [];
  }
  return parsed.data.flatMap((item) => {
    const task = scheduleTaskSchema.safeParse(item);
    return task.success ? [task.data] : [];
  });
};

export const describeTask = (task: ScheduleTask): string => {
  switch (task.type) {
    case "power": {
      return `${task.action[0]?.toUpperCase()}${task.action.slice(1)} server`;
    }
    case "backup": {
      return task.rotate ? "Create backup (rotate oldest)" : "Create backup";
    }
    case "command": {
      return `Run "${task.command}"`;
    }
    default: {
      return "Unknown task";
    }
  }
};

export interface ScheduleView {
  id: string;
  name: string;
  cron: string;
  timezone: string;
  tasks: ScheduleTask[];
  isActive: boolean;
  onlyWhenOnline: boolean;
  isProcessing: boolean;
  lastRunAt: string | null;
  lastStatus: string | null;
  lastError: string | null;
  nextRunAt: string | null;
}
