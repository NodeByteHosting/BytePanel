"use client";
import {
  ArrowUpIcon,
  CalendarClockIcon,
  ChevronDownIcon,
  Loader2Icon,
  MoreHorizontalIcon,
  PencilIcon,
  PlayIcon,
  PlusIcon,
  Trash2Icon,
  XIcon,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { toast } from "sonner";

import { Panel, PanelCard } from "@/components/panel";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  NativeSelect,
  NativeSelectOption,
} from "@/components/ui/native-select";
import { Switch } from "@/components/ui/switch";
import { upcomingRuns, validateCron } from "@/lib/schedules/cron";
import {
  describeTask,
  MAX_TASK_DELAY_SECONDS,
  MAX_TASKS_PER_SCHEDULE,
} from "@/lib/schedules/tasks";
import type { ScheduleTask, ScheduleView } from "@/lib/schedules/tasks";
import { cn } from "@/lib/utils";

const request = async <T,>(url: string, init?: RequestInit): Promise<T> => {
  const res = await fetch(url, {
    ...init,
    headers: init?.body ? { "content-type": "application/json" } : undefined,
  });
  const body = (await res.json().catch(() => ({}))) as T & { error?: string };
  if (!res.ok) {
    throw new Error(body.error ?? `Request failed (${res.status})`);
  }
  return body;
};

const WEEKDAY_NAMES = [
  "Sunday",
  "Monday",
  "Tuesday",
  "Wednesday",
  "Thursday",
  "Friday",
  "Saturday",
];

type Frequency = "hourly" | "every6h" | "daily" | "weekly" | "custom";

interface FrequencyState {
  mode: Frequency;
  time: string;
  weekday: number;
  custom: string;
}

const pad = (n: number) => String(n).padStart(2, "0");

const DAILY = /^(?<m>\d{1,2}) (?<h>\d{1,2}) \* \* \*$/u;
const WEEKLY = /^(?<m>\d{1,2}) (?<h>\d{1,2}) \* \* (?<d>[0-6])$/u;

const frequencyFromCron = (cron: string): FrequencyState => {
  const base = { custom: cron, time: "04:00", weekday: 0 };
  if (cron === "0 * * * *") {
    return { ...base, mode: "hourly" };
  }
  if (cron === "0 */6 * * *") {
    return { ...base, mode: "every6h" };
  }
  const daily = DAILY.exec(cron)?.groups;
  if (daily && Number(daily.m) < 60 && Number(daily.h) < 24) {
    return {
      ...base,
      mode: "daily",
      time: `${pad(Number(daily.h))}:${pad(Number(daily.m))}`,
    };
  }
  const weekly = WEEKLY.exec(cron)?.groups;
  if (weekly && Number(weekly.m) < 60 && Number(weekly.h) < 24) {
    return {
      ...base,
      mode: "weekly",
      time: `${pad(Number(weekly.h))}:${pad(Number(weekly.m))}`,
      weekday: Number(weekly.d),
    };
  }
  return { ...base, mode: "custom" };
};

const cronFromFrequency = (f: FrequencyState): string => {
  const [h = "0", m = "0"] = f.time.split(":");
  const time = `${Number(m)} ${Number(h)}`;
  switch (f.mode) {
    case "hourly": {
      return "0 * * * *";
    }
    case "every6h": {
      return "0 */6 * * *";
    }
    case "daily": {
      return `${time} * * *`;
    }
    case "weekly": {
      return `${time} * * ${f.weekday}`;
    }
    default: {
      return f.custom.trim();
    }
  }
};

const describeFrequency = (cron: string): string => {
  const f = frequencyFromCron(cron);
  switch (f.mode) {
    case "hourly": {
      return "Every hour";
    }
    case "every6h": {
      return "Every 6 hours";
    }
    case "daily": {
      return `Daily at ${f.time}`;
    }
    case "weekly": {
      return `${WEEKDAY_NAMES[f.weekday]}s at ${f.time}`;
    }
    default: {
      return cron;
    }
  }
};

interface Draft {
  name: string;
  frequency: FrequencyState;
  timezone: string;
  onlyWhenOnline: boolean;
  isActive: boolean;
  tasks: ScheduleTask[];
}

const browserTimezone = () => {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  } catch {
    return "UTC";
  }
};

const TEMPLATES: { label: string; draft: () => Partial<Draft> }[] = [
  {
    draft: () => ({
      frequency: frequencyFromCron("0 5 * * *"),
      name: "Daily restart",
      tasks: [{ action: "restart", delaySeconds: 0, type: "power" }],
    }),
    label: "Daily restart",
  },
  {
    draft: () => ({
      frequency: frequencyFromCron("0 5 * * *"),
      name: "Restart with warning",
      onlyWhenOnline: true,
      tasks: [
        {
          command: "say Server restarting in 1 minute",
          delaySeconds: 0,
          type: "command",
        },
        { action: "restart", delaySeconds: 60, type: "power" },
      ],
    }),
    label: "Restart with warning",
  },
  {
    draft: () => ({
      frequency: frequencyFromCron("0 4 * * *"),
      name: "Nightly backup",
      tasks: [{ delaySeconds: 0, ignored: "", rotate: true, type: "backup" }],
    }),
    label: "Nightly backup",
  },
  {
    draft: () => ({
      frequency: frequencyFromCron("0 4 * * 0"),
      name: "Weekly backup and restart",
      tasks: [
        { delaySeconds: 0, ignored: "", rotate: true, type: "backup" },
        { action: "restart", delaySeconds: 120, type: "power" },
      ],
    }),
    label: "Weekly backup and restart",
  },
];

const blankDraft = (): Draft => ({
  frequency: frequencyFromCron("0 4 * * *"),
  isActive: true,
  name: "",
  onlyWhenOnline: false,
  tasks: [{ action: "restart", delaySeconds: 0, type: "power" }],
  timezone: browserTimezone(),
});

const draftFromSchedule = (s: ScheduleView): Draft => ({
  frequency: frequencyFromCron(s.cron),
  isActive: s.isActive,
  name: s.name,
  onlyWhenOnline: s.onlyWhenOnline,
  tasks: s.tasks,
  timezone: s.timezone,
});

/** "power:restart" | "backup" | "command" — the task picker's value. */
const taskKind = (task: ScheduleTask) =>
  task.type === "power" ? `power:${task.action}` : task.type;

const taskFromKind = (kind: string, delaySeconds: number): ScheduleTask => {
  if (kind === "backup") {
    return { delaySeconds, ignored: "", rotate: true, type: "backup" };
  }
  if (kind === "command") {
    return { command: "", delaySeconds, type: "command" };
  }
  const action = kind.split(":")[1] as "start" | "stop" | "restart" | "kill";
  return { action, delaySeconds, type: "power" };
};

const formatWhen = (iso: string | null) =>
  iso
    ? new Date(iso).toLocaleString(undefined, {
        dateStyle: "medium",
        timeStyle: "short",
      })
    : "—";

const STATUS_TONE: Record<string, string> = {
  failed: "border-red-500/40 bg-red-500/10 text-red-600 dark:text-red-400",
  ok: "border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400",
  running:
    "border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400",
  skipped: "border-zinc-500/40 bg-zinc-500/10 text-zinc-500 dark:text-zinc-400",
};

const STATUS_LABEL: Record<string, string> = {
  failed: "Failed",
  ok: "Succeeded",
  running: "Running",
  skipped: "Skipped",
};

const TaskEditor = ({
  task,
  index,
  backupLimit,
  onChange,
  onRemove,
  onMoveUp,
}: {
  task: ScheduleTask;
  index: number;
  backupLimit: number;
  onChange: (task: ScheduleTask) => void;
  onRemove?: () => void;
  onMoveUp?: () => void;
}) => (
  <div className="border-border/60 flex flex-col gap-2 rounded-lg border p-3">
    <div className="flex items-center gap-2">
      <span className="text-muted-foreground w-5 text-xs tabular-nums">
        {index + 1}.
      </span>
      <NativeSelect
        aria-label="Task type"
        className="flex-1"
        size="sm"
        value={taskKind(task)}
        onChange={(e) =>
          onChange(taskFromKind(e.target.value, task.delaySeconds))
        }
      >
        <NativeSelectOption value="power:restart">
          Restart server
        </NativeSelectOption>
        <NativeSelectOption value="power:start">
          Start server
        </NativeSelectOption>
        <NativeSelectOption value="power:stop">Stop server</NativeSelectOption>
        <NativeSelectOption value="power:kill">Kill server</NativeSelectOption>
        <NativeSelectOption disabled={backupLimit === 0} value="backup">
          Create backup{backupLimit === 0 ? " (not in plan)" : ""}
        </NativeSelectOption>
        <NativeSelectOption value="command">
          Send console command
        </NativeSelectOption>
      </NativeSelect>
      {onMoveUp && (
        <Button
          aria-label="Move task up"
          className="size-8"
          size="icon"
          type="button"
          variant="ghost"
          onClick={onMoveUp}
        >
          <ArrowUpIcon />
        </Button>
      )}
      {onRemove && (
        <Button
          aria-label="Remove task"
          className="size-8"
          size="icon"
          type="button"
          variant="ghost"
          onClick={onRemove}
        >
          <XIcon />
        </Button>
      )}
    </div>
    {task.type === "command" && (
      <Input
        className="font-mono text-xs"
        maxLength={1000}
        placeholder="say Restarting soon"
        value={task.command}
        onChange={(e) => onChange({ ...task, command: e.target.value })}
      />
    )}
    {task.type === "backup" && (
      <Label className="flex items-center gap-2 text-xs font-normal">
        <Checkbox
          checked={task.rotate}
          onCheckedChange={(v) => onChange({ ...task, rotate: v === true })}
        />
        If the backup limit ({backupLimit}) is reached, delete the oldest
        unlocked backup
      </Label>
    )}
    <Label className="text-muted-foreground flex items-center gap-2 text-xs font-normal">
      {index === 0 ? "Wait before starting" : "Wait after previous task"}
      <Input
        className="h-7 w-20 text-xs"
        max={MAX_TASK_DELAY_SECONDS}
        min={0}
        type="number"
        value={task.delaySeconds}
        onChange={(e) =>
          onChange({
            ...task,
            delaySeconds: Math.min(
              MAX_TASK_DELAY_SECONDS,
              Math.max(0, Math.floor(Number(e.target.value) || 0))
            ),
          })
        }
      />
      seconds
    </Label>
  </div>
);

const ScheduleDialog = ({
  open,
  initial,
  editing,
  backupLimit,
  busy,
  onOpenChange,
  onSave,
}: {
  open: boolean;
  initial: Draft;
  editing: boolean;
  backupLimit: number;
  busy: boolean;
  onOpenChange: (open: boolean) => void;
  onSave: (draft: Draft) => void;
}) => {
  const [draft, setDraft] = useState(initial);
  const [prevInitial, setPrevInitial] = useState(initial);
  if (initial !== prevInitial) {
    setPrevInitial(initial);
    setDraft(initial);
  }

  const update = (patch: Partial<Draft>) =>
    setDraft((prev) => ({ ...prev, ...patch }));
  const setFrequency = (patch: Partial<FrequencyState>) =>
    setDraft((prev) => ({
      ...prev,
      frequency: { ...prev.frequency, ...patch },
    }));
  const setTask = (index: number, task: ScheduleTask) =>
    setDraft((prev) => ({
      ...prev,
      tasks: prev.tasks.map((t, i) => (i === index ? task : t)),
    }));

  const cron = cronFromFrequency(draft.frequency);
  const preview = useMemo(() => {
    const error = validateCron(cron);
    if (error) {
      return { error, runs: [] as Date[] };
    }
    try {
      return { error: null, runs: upcomingRuns(cron, draft.timezone, 3) };
    } catch {
      return { error: "Unknown timezone", runs: [] as Date[] };
    }
  }, [cron, draft.timezone]);

  const invalidTask = draft.tasks.some(
    (t) => t.type === "command" && t.command.trim() === ""
  );
  const canSave =
    !busy &&
    draft.name.trim() !== "" &&
    preview.error === null &&
    draft.tasks.length > 0 &&
    !invalidTask;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {editing ? "Edit schedule" : "New schedule"}
          </DialogTitle>
          <DialogDescription>
            Runs its tasks in order at the times you choose.
          </DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-4">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="schedule-name">Name</Label>
            <Input
              id="schedule-name"
              maxLength={100}
              placeholder="Nightly restart"
              value={draft.name}
              onChange={(e) => update({ name: e.target.value })}
            />
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="schedule-frequency">When</Label>
            <div className="flex flex-wrap items-center gap-2">
              <NativeSelect
                id="schedule-frequency"
                value={draft.frequency.mode}
                onChange={(e) =>
                  setFrequency({
                    custom: cron,
                    mode: e.target.value as Frequency,
                  })
                }
              >
                <NativeSelectOption value="hourly">
                  Every hour
                </NativeSelectOption>
                <NativeSelectOption value="every6h">
                  Every 6 hours
                </NativeSelectOption>
                <NativeSelectOption value="daily">Every day</NativeSelectOption>
                <NativeSelectOption value="weekly">
                  Every week
                </NativeSelectOption>
                <NativeSelectOption value="custom">
                  Custom (cron)
                </NativeSelectOption>
              </NativeSelect>
              {draft.frequency.mode === "weekly" && (
                <NativeSelect
                  aria-label="Day of week"
                  value={draft.frequency.weekday}
                  onChange={(e) =>
                    setFrequency({ weekday: Number(e.target.value) })
                  }
                >
                  {WEEKDAY_NAMES.map((day, i) => (
                    <NativeSelectOption key={day} value={i}>
                      {day}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
              {(draft.frequency.mode === "daily" ||
                draft.frequency.mode === "weekly") && (
                <Input
                  aria-label="Time"
                  className="w-32"
                  type="time"
                  value={draft.frequency.time}
                  onChange={(e) =>
                    setFrequency({ time: e.target.value || "00:00" })
                  }
                />
              )}
            </div>
            {draft.frequency.mode === "custom" && (
              <>
                <Input
                  aria-invalid={preview.error !== null}
                  className="font-mono text-xs"
                  placeholder="*/30 * * * *"
                  value={draft.frequency.custom}
                  onChange={(e) => setFrequency({ custom: e.target.value })}
                />
                <span className="text-muted-foreground text-xs">
                  minute · hour · day of month · month · day of week
                </span>
              </>
            )}
            <div className="text-muted-foreground flex flex-col gap-0.5 text-xs">
              <span>
                Timezone:{" "}
                <span className="text-foreground">{draft.timezone}</span>
                {draft.timezone !== browserTimezone() && (
                  <button
                    className="ml-2 underline"
                    type="button"
                    onClick={() => update({ timezone: browserTimezone() })}
                  >
                    use {browserTimezone()}
                  </button>
                )}
              </span>
              {preview.error ? (
                <span className="text-destructive">{preview.error}</span>
              ) : (
                <span>
                  Next runs:{" "}
                  {preview.runs.length === 0
                    ? "never"
                    : preview.runs
                        .map((d) =>
                          d.toLocaleString(undefined, {
                            dateStyle: "medium",
                            timeStyle: "short",
                            timeZone: draft.timezone,
                          })
                        )
                        .join(" · ")}
                </span>
              )}
            </div>
          </div>

          <div className="flex flex-col gap-2">
            <span className="text-sm leading-none font-medium">Tasks</span>
            {draft.tasks.map((task, index) => (
              <TaskEditor
                backupLimit={backupLimit}
                index={index}
                // Tasks have no identity beyond their position in the list.
                // oxlint-disable-next-line react/no-array-index-key
                key={index}
                task={task}
                onChange={(t) => setTask(index, t)}
                onMoveUp={
                  index > 0
                    ? () =>
                        setDraft((prev) => {
                          const tasks = [...prev.tasks];
                          const [moved] = tasks.splice(index, 1);
                          if (moved) {
                            tasks.splice(index - 1, 0, moved);
                          }
                          return { ...prev, tasks };
                        })
                    : undefined
                }
                onRemove={
                  draft.tasks.length > 1
                    ? () =>
                        setDraft((prev) => ({
                          ...prev,
                          tasks: prev.tasks.filter((_, i) => i !== index),
                        }))
                    : undefined
                }
              />
            ))}
            {draft.tasks.length < MAX_TASKS_PER_SCHEDULE && (
              <Button
                className="self-start"
                size="sm"
                type="button"
                variant="outline"
                onClick={() =>
                  update({
                    tasks: [
                      ...draft.tasks,
                      { action: "restart", delaySeconds: 0, type: "power" },
                    ],
                  })
                }
              >
                <PlusIcon />
                Add task
              </Button>
            )}
          </div>

          <div className="flex flex-col gap-2">
            <Label className="flex items-center gap-2 text-sm font-normal">
              <Checkbox
                checked={draft.onlyWhenOnline}
                onCheckedChange={(v) => update({ onlyWhenOnline: v === true })}
              />
              Only run when the server is online
            </Label>
            <div className="flex items-center gap-2">
              <Switch
                checked={draft.isActive}
                id="schedule-active"
                onCheckedChange={(v) => update({ isActive: v })}
              />
              <Label className="text-sm font-normal" htmlFor="schedule-active">
                Enabled
              </Label>
            </div>
          </div>
        </div>
        <DialogFooter>
          <Button
            disabled={busy}
            variant="ghost"
            onClick={() => onOpenChange(false)}
          >
            Cancel
          </Button>
          <Button disabled={!canSave} onClick={() => onSave(draft)}>
            {busy ? "Saving…" : "Save schedule"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
};

export const SchedulesPanel = ({ serverId }: { serverId: string }) => {
  const base = `/api/servers/${serverId}/schedules`;
  const [schedules, setSchedules] = useState<ScheduleView[] | null>(null);
  const [backupLimit, setBackupLimit] = useState(0);
  const [busy, setBusy] = useState(false);
  const [dialog, setDialog] = useState<{
    open: boolean;
    editingId: string | null;
    initial: Draft;
  }>({ editingId: null, initial: blankDraft(), open: false });
  const [deleteTarget, setDeleteTarget] = useState<ScheduleView | null>(null);

  const load = useCallback(async () => {
    try {
      const result = await request<{
        schedules: ScheduleView[];
        backupLimit: number;
      }>(base);
      setSchedules(result.schedules);
      setBackupLimit(result.backupLimit);
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : "Could not load schedules"
      );
      setSchedules([]);
    }
  }, [base]);

  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect
    void load();
  }, [load]);

  const running = schedules?.some((s) => s.isProcessing) ?? false;
  useEffect(() => {
    if (!running) {
      return;
    }
    const timer = setInterval(() => load(), 5000);
    return () => clearInterval(timer);
  }, [load, running]);

  const run = async (fn: () => Promise<unknown>, success: string) => {
    setBusy(true);
    try {
      await fn();
      toast.success(success);
      await load();
      return true;
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Action failed");
      return false;
    } finally {
      setBusy(false);
    }
  };

  const openNew = (template?: Partial<Draft>) =>
    setDialog({
      editingId: null,
      initial: { ...blankDraft(), ...template },
      open: true,
    });

  const save = async (draft: Draft) => {
    const body = JSON.stringify({
      cron: cronFromFrequency(draft.frequency),
      isActive: draft.isActive,
      name: draft.name.trim(),
      onlyWhenOnline: draft.onlyWhenOnline,
      tasks: draft.tasks,
      timezone: draft.timezone,
    });
    const ok = await run(
      () =>
        dialog.editingId
          ? request(`${base}/${dialog.editingId}`, { body, method: "PATCH" })
          : request(base, { body, method: "POST" }),
      dialog.editingId ? "Schedule updated" : "Schedule created"
    );
    if (ok) {
      setDialog((prev) => ({ ...prev, open: false }));
    }
  };

  return (
    <Panel
      action={
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button disabled={busy || schedules === null} size="sm">
              <PlusIcon />
              New schedule
              <ChevronDownIcon />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={() => openNew()}>
              Blank schedule
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuLabel className="text-muted-foreground text-xs font-normal">
              Templates
            </DropdownMenuLabel>
            {TEMPLATES.map((t) => (
              <DropdownMenuItem
                key={t.label}
                onSelect={() => openNew(t.draft())}
              >
                {t.label}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      }
      title="Schedules"
    >
      <PanelCard className="flex flex-col gap-1">
        {schedules === null && (
          <div className="text-muted-foreground px-3 py-4 text-sm">
            Loading…
          </div>
        )}
        {schedules?.length === 0 && (
          <div className="text-muted-foreground px-3 py-4 text-sm">
            No schedules yet. Automate restarts, backups and console commands on
            a timer.
          </div>
        )}
        {schedules?.map((schedule) => (
          <div
            className={cn(
              "flex items-center justify-between gap-4 rounded-lg px-3 py-2",
              !schedule.isActive && "opacity-60"
            )}
            key={schedule.id}
          >
            <div className="flex min-w-0 items-center gap-3">
              {schedule.isProcessing ? (
                <Loader2Icon className="text-muted-foreground size-4 shrink-0 animate-spin" />
              ) : (
                <CalendarClockIcon className="text-muted-foreground size-4 shrink-0" />
              )}
              <div className="flex min-w-0 flex-col gap-0.5">
                <span className="flex flex-wrap items-center gap-2 text-sm font-medium">
                  <span className="truncate">{schedule.name}</span>
                  {schedule.lastStatus && STATUS_LABEL[schedule.lastStatus] && (
                    <Badge
                      className={cn(
                        "text-[10px]",
                        STATUS_TONE[schedule.lastStatus]
                      )}
                      title={schedule.lastError ?? undefined}
                      variant="outline"
                    >
                      {STATUS_LABEL[schedule.lastStatus]}
                    </Badge>
                  )}
                </span>
                <span className="text-muted-foreground truncate text-xs">
                  {describeFrequency(schedule.cron)} ({schedule.timezone}) ·{" "}
                  {schedule.tasks.map(describeTask).join(" → ")}
                </span>
                <span className="text-muted-foreground text-xs">
                  {schedule.isActive
                    ? `Next: ${formatWhen(schedule.nextRunAt)}`
                    : "Disabled"}
                  {schedule.lastRunAt &&
                    ` · Last: ${formatWhen(schedule.lastRunAt)}`}
                </span>
                {schedule.lastError && (
                  <span className="text-destructive truncate text-xs">
                    {schedule.lastError}
                  </span>
                )}
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-2">
              <Switch
                aria-label={schedule.isActive ? "Disable" : "Enable"}
                checked={schedule.isActive}
                disabled={busy}
                onCheckedChange={(isActive) =>
                  run(
                    () =>
                      request(`${base}/${schedule.id}`, {
                        body: JSON.stringify({ isActive }),
                        method: "PATCH",
                      }),
                    isActive ? "Schedule enabled" : "Schedule disabled"
                  )
                }
              />
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    aria-label="Schedule actions"
                    size="icon"
                    variant="ghost"
                  >
                    <MoreHorizontalIcon />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem
                    disabled={schedule.isProcessing}
                    onSelect={() =>
                      run(
                        () =>
                          request(`${base}/${schedule.id}/run`, {
                            method: "POST",
                          }),
                        "Schedule started"
                      )
                    }
                  >
                    <PlayIcon />
                    Run now
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    onSelect={() =>
                      setDialog({
                        editingId: schedule.id,
                        initial: draftFromSchedule(schedule),
                        open: true,
                      })
                    }
                  >
                    <PencilIcon />
                    Edit
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    variant="destructive"
                    onSelect={() => setDeleteTarget(schedule)}
                  >
                    <Trash2Icon />
                    Delete
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </div>
        ))}
      </PanelCard>

      <ScheduleDialog
        backupLimit={backupLimit}
        busy={busy}
        editing={dialog.editingId !== null}
        initial={dialog.initial}
        open={dialog.open}
        onOpenChange={(open) => setDialog((prev) => ({ ...prev, open }))}
        onSave={save}
      />

      <AlertDialog
        open={deleteTarget !== null}
        onOpenChange={(open) => !open && setDeleteTarget(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              Delete &quot;{deleteTarget?.name}&quot;?
            </AlertDialogTitle>
            <AlertDialogDescription>
              The schedule stops running. Backups it already made are kept.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                const target = deleteTarget;
                setDeleteTarget(null);
                if (target) {
                  void run(
                    () => request(`${base}/${target.id}`, { method: "DELETE" }),
                    "Schedule deleted"
                  );
                }
              }}
            >
              Delete
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Panel>
  );
};
