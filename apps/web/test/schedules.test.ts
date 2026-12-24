import { describe, expect, test } from "bun:test";

import {
  nextRun,
  parseCron,
  upcomingRuns,
  validateCron,
} from "@/lib/schedules/cron";
import { parseStoredTasks, scheduleInputSchema } from "@/lib/schedules/tasks";

const iso = (d: Date | null) => d?.toISOString() ?? null;

describe("parseCron", () => {
  test("expands lists, ranges and steps", () => {
    const cron = parseCron("0,30 */6 1-3 * 1-5/2");
    expect([...cron.minutes]).toEqual([0, 30]);
    expect([...cron.hours]).toEqual([0, 6, 12, 18]);
    expect([...cron.days]).toEqual([1, 2, 3]);
    expect(cron.months.size).toBe(12);
    expect([...cron.weekdays]).toEqual([1, 3, 5]);
  });

  test("treats weekday 7 as Sunday", () => {
    expect([...parseCron("0 0 * * 7").weekdays]).toEqual([0]);
  });

  test("a/n means a through max stepping n", () => {
    expect([...parseCron("5/20 * * * *").minutes]).toEqual([5, 25, 45]);
  });

  test.each([
    ["* * * *", "Expected 5 fields"],
    ["60 * * * *", "between 0 and 59"],
    ["* 24 * * *", "between 0 and 23"],
    ["* * 0 * *", "between 1 and 31"],
    ["*/0 * * * *", "Invalid step"],
    ["5-1 * * * *", "Range start after end"],
    ["a * * * *", "Invalid minute"],
    ["1,,2 * * * *", "Empty item"],
  ])("rejects %p", (expr, message) => {
    expect(validateCron(expr)).toContain(message);
  });
});

describe("nextRun", () => {
  // A Tuesday.
  const from = new Date("2026-03-10T10:17:30Z");

  test("every hour", () => {
    expect(iso(nextRun("0 * * * *", from))).toBe("2026-03-10T11:00:00.000Z");
  });

  test("is strictly after the given time", () => {
    const exact = new Date("2026-03-10T11:00:00Z");
    expect(iso(nextRun("0 * * * *", exact))).toBe("2026-03-10T12:00:00.000Z");
  });

  test("daily at 04:00 rolls to the next day", () => {
    expect(iso(nextRun("0 4 * * *", from))).toBe("2026-03-11T04:00:00.000Z");
  });

  test("minute within the current hour", () => {
    expect(iso(nextRun("*/15 * * * *", from))).toBe("2026-03-10T10:30:00.000Z");
  });

  test("weekly on Sunday", () => {
    expect(iso(nextRun("30 3 * * 0", from))).toBe("2026-03-15T03:30:00.000Z");
  });

  test("day-of-month OR day-of-week when both restricted", () => {
    // The 1st, or any Friday: Friday 13 March comes first.
    expect(iso(nextRun("0 0 1 * 5", from))).toBe("2026-03-13T00:00:00.000Z");
  });

  test("Feb 29 finds the next leap year", () => {
    expect(iso(nextRun("0 0 29 2 *", from))).toBe("2028-02-29T00:00:00.000Z");
  });

  test("impossible dates return null", () => {
    expect(nextRun("0 0 31 2 *", from)).toBeNull();
  });

  test("respects the timezone", () => {
    // 04:00 in New York (EDT, UTC-4 after 8 March 2026) is 08:00 UTC.
    expect(iso(nextRun("0 4 * * *", from, "America/New_York"))).toBe(
      "2026-03-11T08:00:00.000Z"
    );
    // India is UTC+5:30: 04:00 IST is 22:30 UTC the previous day.
    expect(iso(nextRun("0 4 * * *", from, "Asia/Kolkata"))).toBe(
      "2026-03-10T22:30:00.000Z"
    );
  });

  test("handles the spring-forward gap", () => {
    // London skips 01:00-02:00 on 29 March 2026; 02:30 local still exists.
    const before = new Date("2026-03-28T12:00:00Z");
    expect(iso(nextRun("30 2 * * *", before, "Europe/London"))).toBe(
      "2026-03-29T01:30:00.000Z"
    );
  });

  test("upcomingRuns lists consecutive occurrences", () => {
    expect(upcomingRuns("0 */6 * * *", "UTC", 3, from).map(iso)).toEqual([
      "2026-03-10T12:00:00.000Z",
      "2026-03-10T18:00:00.000Z",
      "2026-03-11T00:00:00.000Z",
    ]);
  });
});

describe("scheduleInputSchema", () => {
  const valid = {
    cron: "0 4 * * *",
    name: "Nightly",
    tasks: [
      { command: "say bye", type: "command" },
      { action: "restart", delaySeconds: 60, type: "power" },
      { type: "backup" },
    ],
    timezone: "Europe/London",
  };

  test("accepts a valid schedule and fills defaults", () => {
    const parsed = scheduleInputSchema.parse(valid);
    expect(parsed.isActive).toBe(true);
    expect(parsed.onlyWhenOnline).toBe(false);
    expect(parsed.tasks[2]).toEqual({
      delaySeconds: 0,
      ignored: "",
      rotate: true,
      type: "backup",
    });
  });

  test("rejects a bad cron, timezone, delay or empty task list", () => {
    expect(
      scheduleInputSchema.safeParse({ ...valid, cron: "nope" }).success
    ).toBe(false);
    expect(
      scheduleInputSchema.safeParse({ ...valid, timezone: "Mars/Base" }).success
    ).toBe(false);
    expect(
      scheduleInputSchema.safeParse({
        ...valid,
        tasks: [{ action: "restart", delaySeconds: 99_999, type: "power" }],
      }).success
    ).toBe(false);
    expect(scheduleInputSchema.safeParse({ ...valid, tasks: [] }).success).toBe(
      false
    );
  });

  test("parseStoredTasks drops invalid entries", () => {
    expect(
      parseStoredTasks([{ action: "restart", type: "power" }, { type: "x" }])
    ).toEqual([{ action: "restart", delaySeconds: 0, type: "power" }]);
    expect(parseStoredTasks(null)).toEqual([]);
  });
});
