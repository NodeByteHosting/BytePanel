import { WS_EVENTS } from "@bytepanel/protocol";
import type { PowerState, ResourceUsage } from "@bytepanel/protocol";

import { apiFetch } from "@/lib/api-fetch";

// Behaves like the daemon websocket for servers on the demo node, backed by
// polling /api/servers/:id/demo. Only the parts of the WebSocket API that
// DaemonSocketProvider uses are implemented.

const POLL_MS = 1500;

interface Snapshot {
  lines: { seq: number; text: string }[];
  seq: number;
  state: PowerState;
  stats: ResourceUsage;
}

export class DemoSocket extends EventTarget {
  readyState: number = WebSocket.CONNECTING;
  private readonly endpoint: string;
  private cursor: number | null = null;
  private state: PowerState | null = null;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private polling = false;

  constructor(serverId: string) {
    super();
    this.endpoint = `/api/servers/${serverId}/demo`;
    setTimeout(() => {
      if (this.readyState === WebSocket.CONNECTING) {
        this.readyState = WebSocket.OPEN;
        this.dispatchEvent(new Event("open"));
      }
    }, 0);
  }

  send(raw: string) {
    let frame: { event: string; args?: string[] };
    try {
      frame = JSON.parse(raw) as typeof frame;
    } catch {
      return;
    }
    switch (frame.event) {
      case WS_EVENTS.AUTH: {
        this.emit(WS_EVENTS.AUTH_SUCCESS);
        // SEND_LOGS, if it comes, arrives synchronously from the handler
        // above and sets the cursor before the first poll runs.
        setTimeout(() => this.poll(), 0);
        break;
      }
      case WS_EVENTS.SEND_LOGS: {
        this.cursor = 0;
        break;
      }
      case WS_EVENTS.SEND_COMMAND:
      case WS_EVENTS.SET_STATE: {
        void this.post(frame.event, frame.args ?? []);
        break;
      }
      default: {
        break;
      }
    }
  }

  close() {
    if (this.readyState === WebSocket.CLOSED) {
      return;
    }
    this.readyState = WebSocket.CLOSED;
    clearTimeout(this.timer);
    this.dispatchEvent(new Event("close"));
  }

  private emit(event: string, arg?: string) {
    if (this.readyState !== WebSocket.OPEN) {
      return;
    }
    this.dispatchEvent(
      new MessageEvent("message", {
        data: JSON.stringify({ args: arg === undefined ? [] : [arg], event }),
      })
    );
  }

  private async post(event: string, args: string[]) {
    try {
      const res = await apiFetch(this.endpoint, {
        body: JSON.stringify({ args, event }),
        headers: { "content-type": "application/json" },
        method: "POST",
      });
      if (!res.ok) {
        const body = (await res.json().catch(() => ({}))) as { error?: string };
        this.emit(WS_EVENTS.DAEMON_ERROR, body.error ?? `HTTP ${res.status}`);
        return;
      }
      clearTimeout(this.timer);
      await this.poll();
    } catch {
      this.emit(WS_EVENTS.DAEMON_ERROR, "Could not reach the demo server");
    }
  }

  private async poll() {
    if (this.readyState !== WebSocket.OPEN || this.polling) {
      return;
    }
    this.polling = true;
    try {
      const query = this.cursor === null ? "" : `?after=${this.cursor}`;
      const res = await apiFetch(`${this.endpoint}${query}`, {
        cache: "no-store",
      });
      if (!res.ok) {
        this.close();
        return;
      }
      const snapshot = (await res.json()) as Snapshot;
      this.cursor = snapshot.seq;
      for (const line of snapshot.lines) {
        this.emit(WS_EVENTS.CONSOLE_OUTPUT, line.text);
      }
      if (snapshot.state !== this.state) {
        this.state = snapshot.state;
        this.emit(WS_EVENTS.STATUS, snapshot.state);
      }
      this.emit(WS_EVENTS.STATS, JSON.stringify(snapshot.stats));
    } catch {
      this.close();
      return;
    } finally {
      this.polling = false;
    }
    if (this.readyState === WebSocket.OPEN) {
      clearTimeout(this.timer);
      this.timer = setTimeout(() => this.poll(), POLL_MS);
    }
  }
}
