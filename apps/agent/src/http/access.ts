import type { ServerWebSocket } from "bun";

import { TokenError } from "./auth";
import type { SocketData } from "./websocket";

type Socket = ServerWebSocket<SocketData>;

/** Close code sent to a browser whose user lost access to the panel. */
export const ACCESS_REVOKED = 4403;

// Panel tokens live for minutes, so a cutoff only has to outlast the longest
// one. After that every token it could match has expired.
const CUTOFF_TTL_MS = 60 * 60 * 1000;

/** Tracks who holds each console socket and whose tokens the panel revoked. */
export class UserAccess {
  private readonly sockets = new Map<string, Set<Socket>>();
  private readonly cutoffs = new Map<string, { addedAt: number; issuedBefore: number }>();

  /** Throws when the token was issued before its user's access was revoked. */
  assertActive(claims: { iat: number; userUuid: string }): void {
    const cutoff = this.cutoffs.get(claims.userUuid);
    if (cutoff && claims.iat <= cutoff.issuedBefore) {
      throw new TokenError("access has been revoked");
    }
  }

  track(ws: Socket, userUuid: string): void {
    this.untrack(ws);
    const set = this.sockets.get(userUuid) ?? new Set();
    set.add(ws);
    this.sockets.set(userUuid, set);
  }

  untrack(ws: Socket): void {
    for (const [userUuid, set] of this.sockets) {
      if (set.delete(ws) && set.size === 0) {
        this.sockets.delete(userUuid);
      }
    }
  }

  /** `issuedBefore` is panel time in seconds, so clock drift cannot matter. */
  revoke(userUuid: string, issuedBefore: number, now = Date.now()): void {
    for (const [uuid, cutoff] of this.cutoffs) {
      if (now - cutoff.addedAt > CUTOFF_TTL_MS) {
        this.cutoffs.delete(uuid);
      }
    }
    this.cutoffs.set(userUuid, { addedAt: now, issuedBefore });

    const open = this.sockets.get(userUuid);
    this.sockets.delete(userUuid);
    for (const ws of open ?? []) {
      ws.data.claims = null;
      ws.close(ACCESS_REVOKED, "access revoked");
    }
  }
}
