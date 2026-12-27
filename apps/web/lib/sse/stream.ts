import "server-only";
import { setTimeout as delay } from "node:timers/promises";

const KEEPALIVE_MS = 15_000;
const MAX_DURATION_MS = 270_000;
const DEFAULT_POLL_MS = 1000;
const AUTHORIZE_MS = 5000;

interface StreamEvent {
  seq: number;
  event: unknown;
}

export interface SseOpts {
  authorize?: () => Promise<boolean>;
  eventName?: string;
  pollMs?: number;
  initialCursor: number;
  fetchSince: (cursor: number) => Promise<StreamEvent[]>;
}

export const createSseResponse = (opts: SseOpts): Response => {
  const encoder = new TextEncoder();
  const pollMs = opts.pollMs ?? DEFAULT_POLL_MS;
  const event = opts.eventName ?? "message";

  let cursor = opts.initialCursor;
  const abort = new AbortController();

  const stream = new ReadableStream({
    cancel() {
      abort.abort();
    },
    async start(controller) {
      const write = (data: string) => {
        if (abort.signal.aborted) {
          return;
        }
        try {
          controller.enqueue(encoder.encode(data));
        } catch {
          abort.abort();
        }
      };

      const writeEvent = (name: string, data: unknown) => {
        write(`event: ${name}\ndata: ${JSON.stringify(data)}\n\n`);
      };

      const writeComment = (text: string) => {
        write(`: ${text}\n\n`);
      };

      const keepalive = setInterval(
        () => writeComment("keepalive"),
        KEEPALIVE_MS
      );

      const deadline = Date.now() + MAX_DURATION_MS;
      let nextAuthorize = 0;
      let reason = "max_duration";

      try {
        while (!abort.signal.aborted && Date.now() < deadline) {
          if (opts.authorize && Date.now() >= nextAuthorize) {
            // oxlint-disable-next-line no-await-in-loop
            if (!(await opts.authorize())) {
              reason = "unauthorized";
              break;
            }
            nextAuthorize = Date.now() + AUTHORIZE_MS;
          }
          // oxlint-disable-next-line no-await-in-loop
          const items = await opts.fetchSince(cursor);
          for (const item of items) {
            writeEvent(event, item.event);
            cursor = item.seq;
          }

          if (abort.signal.aborted) {
            break;
          }

          const remaining = deadline - Date.now();
          if (remaining <= 0) {
            break;
          }

          try {
            // oxlint-disable-next-line no-await-in-loop
            await delay(Math.min(pollMs, remaining), undefined, {
              signal: abort.signal,
            });
          } catch {}
        }

        if (!abort.signal.aborted) {
          writeEvent("close", { cursor, reason });
        }
      } catch (error) {
        writeEvent("error", {
          message: error instanceof Error ? error.message : "stream error",
        });
      } finally {
        clearInterval(keepalive);
        try {
          controller.close();
        } catch {}
      }
    },
  });

  return new Response(stream, {
    headers: {
      "Cache-Control": "no-cache, no-transform",
      Connection: "keep-alive",
      "Content-Type": "text/event-stream",
      "X-Accel-Buffering": "no",
    },
  });
};
