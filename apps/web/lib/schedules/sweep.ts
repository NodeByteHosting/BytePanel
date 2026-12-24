import { redis } from "@/lib/redis";

import { runDueSchedules } from "./runner";

const INTERVAL_MS = 60 * 1000;
const LOCK_KEY = "schedules:sweep";

let started = false;

const run = () =>
  redis
    .set(LOCK_KEY, "1", "EX", 50, "NX")
    .then((locked) => (locked ? runDueSchedules() : undefined))
    .catch(() => null);

export const startScheduleSweep = () => {
  if (started) {
    return;
  }
  started = true;
  // Align to the top of each minute so "04:00" runs close to 04:00:00.
  const delay = INTERVAL_MS - (Date.now() % INTERVAL_MS) + 1000;
  setTimeout(() => {
    void run();
    setInterval(run, INTERVAL_MS).unref();
  }, delay).unref();
};
