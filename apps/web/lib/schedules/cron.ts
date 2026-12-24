/**
 * Minimal, dependency-free 5-field cron parser ("minute hour day month weekday")
 * with timezone-aware next-run calculation. Pure: safe to import client-side.
 *
 * Supports `*`, numbers, ranges (`1-5`), steps (`*\/15`, `0-30/5`, `5/10`) and
 * comma lists. Weekday accepts 0-7 (0 and 7 are Sunday). Day-of-month and
 * day-of-week follow standard cron semantics: when both are restricted a day
 * matches if either matches.
 */

interface FieldSpec {
  min: number;
  max: number;
  name: string;
}

const FIELDS: readonly FieldSpec[] = [
  { max: 59, min: 0, name: "minute" },
  { max: 23, min: 0, name: "hour" },
  { max: 31, min: 1, name: "day of month" },
  { max: 12, min: 1, name: "month" },
  { max: 7, min: 0, name: "day of week" },
];

export interface CronExpression {
  minutes: ReadonlySet<number>;
  hours: ReadonlySet<number>;
  days: ReadonlySet<number>;
  months: ReadonlySet<number>;
  weekdays: ReadonlySet<number>;
  daysRestricted: boolean;
  weekdaysRestricted: boolean;
}

export class CronError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "CronError";
  }
}

const INT = /^\d+$/u;

const toInt = (value: string, spec: FieldSpec): number => {
  if (!INT.test(value)) {
    throw new CronError(`Invalid ${spec.name} value "${value}"`);
  }
  const n = Number(value);
  if (n < spec.min || n > spec.max) {
    throw new CronError(
      `${spec.name} must be between ${spec.min} and ${spec.max}`
    );
  }
  return n;
};

const parseField = (raw: string, spec: FieldSpec): Set<number> => {
  const values = new Set<number>();
  for (const part of raw.split(",")) {
    if (part === "") {
      throw new CronError(`Empty item in ${spec.name}`);
    }
    const [range, stepRaw, extra] = part.split("/");
    if (extra !== undefined || range === undefined || range === "") {
      throw new CronError(`Invalid ${spec.name} "${part}"`);
    }
    let step = 1;
    if (stepRaw !== undefined) {
      if (!INT.test(stepRaw) || Number(stepRaw) < 1) {
        throw new CronError(`Invalid step in ${spec.name} "${part}"`);
      }
      step = Number(stepRaw);
    }
    let start: number;
    let end: number;
    if (range === "*") {
      start = spec.min;
      end = spec.max;
    } else if (range.includes("-")) {
      const [a, b, more] = range.split("-");
      if (more !== undefined || a === undefined || b === undefined) {
        throw new CronError(`Invalid range in ${spec.name} "${part}"`);
      }
      start = toInt(a, spec);
      end = toInt(b, spec);
      if (start > end) {
        throw new CronError(`Range start after end in ${spec.name}`);
      }
    } else {
      start = toInt(range, spec);
      end = stepRaw === undefined ? start : spec.max;
    }
    for (let v = start; v <= end; v += step) {
      values.add(v);
    }
  }
  return values;
};

export const parseCron = (expression: string): CronExpression => {
  const parts = expression.trim().split(/\s+/u);
  if (parts.length !== 5) {
    throw new CronError(
      "Expected 5 fields: minute hour day-of-month month day-of-week"
    );
  }
  const [m, h, dom, mon, dow] = parts as [
    string,
    string,
    string,
    string,
    string,
  ];
  const weekdays = parseField(dow, FIELDS[4] as FieldSpec);
  if (weekdays.has(7)) {
    weekdays.delete(7);
    weekdays.add(0);
  }
  return {
    days: parseField(dom, FIELDS[2] as FieldSpec),
    daysRestricted: dom !== "*" && !dom.startsWith("*/"),
    hours: parseField(h, FIELDS[1] as FieldSpec),
    minutes: parseField(m, FIELDS[0] as FieldSpec),
    months: parseField(mon, FIELDS[3] as FieldSpec),
    weekdays,
    weekdaysRestricted: dow !== "*" && !dow.startsWith("*/"),
  };
};

export const validateCron = (expression: string): string | null => {
  try {
    parseCron(expression);
    return null;
  } catch (error) {
    return error instanceof Error ? error.message : "Invalid cron expression";
  }
};

export const isValidTimezone = (timezone: string): boolean => {
  try {
    return Boolean(new Intl.DateTimeFormat("en-US", { timeZone: timezone }));
  } catch {
    return false;
  }
};

interface WallClock {
  minute: number;
  hour: number;
  day: number;
  month: number;
  weekday: number;
}

const WEEKDAYS: Record<string, number> = {
  Fri: 5,
  Mon: 1,
  Sat: 6,
  Sun: 0,
  Thu: 4,
  Tue: 2,
  Wed: 3,
};

const formatters = new Map<string, Intl.DateTimeFormat>();

const formatterFor = (timezone: string): Intl.DateTimeFormat => {
  let formatter = formatters.get(timezone);
  if (!formatter) {
    formatter = new Intl.DateTimeFormat("en-US", {
      day: "numeric",
      hour: "numeric",
      hourCycle: "h23",
      minute: "numeric",
      month: "numeric",
      timeZone: timezone,
      weekday: "short",
    });
    formatters.set(timezone, formatter);
  }
  return formatter;
};

const wallClock = (date: Date, timezone: string): WallClock => {
  const out: WallClock = { day: 0, hour: 0, minute: 0, month: 0, weekday: 0 };
  for (const part of formatterFor(timezone).formatToParts(date)) {
    switch (part.type) {
      case "minute": {
        out.minute = Number(part.value);
        break;
      }
      case "hour": {
        out.hour = Number(part.value) % 24;
        break;
      }
      case "day": {
        out.day = Number(part.value);
        break;
      }
      case "month": {
        out.month = Number(part.value);
        break;
      }
      case "weekday": {
        out.weekday = WEEKDAYS[part.value] ?? 0;
        break;
      }
      default: {
        break;
      }
    }
  }
  return out;
};

const dayMatches = (cron: CronExpression, clock: WallClock): boolean => {
  const dom = cron.days.has(clock.day);
  const dow = cron.weekdays.has(clock.weekday);
  if (cron.daysRestricted && cron.weekdaysRestricted) {
    return dom || dow;
  }
  return dom && dow;
};

const MINUTE = 60_000;
/** Search horizon: long enough for Feb 29 schedules. */
const HORIZON = 5 * 366 * 24 * 60 * MINUTE;

/**
 * Returns the first instant strictly after `after` that matches `cron` in the
 * given IANA timezone, or null if none occurs within ~5 years.
 */
export const nextRun = (
  cron: CronExpression | string,
  after: Date,
  timezone = "UTC"
): Date | null => {
  const expr = typeof cron === "string" ? parseCron(cron) : cron;
  let t = Math.floor(after.getTime() / MINUTE) * MINUTE + MINUTE;
  const limit = t + HORIZON;
  while (t < limit) {
    const clock = wallClock(new Date(t), timezone);
    if (
      !(
        expr.months.has(clock.month) &&
        dayMatches(expr, clock) &&
        expr.hours.has(clock.hour)
      )
    ) {
      t += (60 - clock.minute) * MINUTE;
      continue;
    }
    if (expr.minutes.has(clock.minute)) {
      return new Date(t);
    }
    let next = -1;
    for (let m = clock.minute + 1; m < 60; m += 1) {
      if (expr.minutes.has(m)) {
        next = m;
        break;
      }
    }
    t += ((next === -1 ? 60 : next) - clock.minute) * MINUTE;
  }
  return null;
};

/** The next `count` run times, for previews. */
export const upcomingRuns = (
  cron: string,
  timezone: string,
  count: number,
  from: Date = new Date()
): Date[] => {
  const expr = parseCron(cron);
  const runs: Date[] = [];
  let cursor: Date | null = from;
  while (runs.length < count && cursor) {
    cursor = nextRun(expr, cursor, timezone);
    if (cursor) {
      runs.push(cursor);
    }
  }
  return runs;
};
