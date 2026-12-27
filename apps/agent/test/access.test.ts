import { afterEach, describe, expect, test } from "bun:test";

import { WS_EVENTS } from "@bytepanel/protocol";
import { SignJWT } from "jose";

import { configSchema } from "../src/config";
import { ACCESS_REVOKED, UserAccess } from "../src/http/access";
import { createFetchHandler } from "../src/http/router";
import type { SocketData } from "../src/http/websocket";
import { websocketHandlers } from "../src/http/websocket";

const SERVER = "7c1f8f0a-3f55-4a53-9a44-0c1f6f4e2b10";

const config = configSchema.parse({
  remote: "https://panel.example.com",
  token: "t".repeat(64),
  tokenId: "abcdefghijklmnop",
  uuid: "0b6f4c8e-4f1a-4c11-9a5e-3f0d6a2b9c11",
});

const nowSeconds = () => Math.floor(Date.now() / 1000);

const tokenFor = (userUuid: string, issuedAt = nowSeconds()) =>
  new SignJWT({ permissions: ["websocket.connect"], serverUuid: SERVER, userUuid })
    .setProtectedHeader({ alg: "HS256" })
    .setAudience(config.uuid)
    .setIssuedAt(issuedAt)
    .setExpirationTime("5m")
    .sign(new TextEncoder().encode(config.token));

let stop: (() => void) | null = null;
afterEach(() => stop?.());

const startAgent = () => {
  const access = new UserAccess();
  const sftpDisconnected: string[] = [];
  const server = {
    installing: false,
    resourceUsage: () => Promise.resolve({}),
    state: "offline",
    subscribe: () => () => undefined,
    uuid: SERVER,
  };
  const bun = Bun.serve<SocketData>({
    fetch: createFetchHandler({
      access,
      backups: null as never,
      config,
      docker: null as never,
      manager: { get: () => server } as never,
      sftp: { disconnectUser: (uuid: string) => sftpDisconnected.push(uuid) } as never,
    }),
    hostname: "127.0.0.1",
    port: 0,
    websocket: websocketHandlers(config, null as never, access),
  });
  stop = () => void bun.stop(true);
  const base = `127.0.0.1:${bun.port}`;

  const connect = (token: string) => {
    const ws = new WebSocket(`ws://${base}/api/servers/${SERVER}/ws`);
    const closed = new Promise<number>((resolve) => {
      ws.addEventListener("close", (event) => resolve(event.code));
    });
    const reply = new Promise<string>((resolve) => {
      ws.addEventListener("message", (event) => resolve(JSON.parse(String(event.data)).event));
    });
    ws.addEventListener("open", () => ws.send(JSON.stringify({ args: [token], event: WS_EVENTS.AUTH })));
    return { closed, reply, ws };
  };

  const deauthorize = (userUuid: string, bearer = config.token) =>
    fetch(`http://${base}/api/deauthorize-user`, {
      body: JSON.stringify({ issuedBefore: nowSeconds(), userUuid }),
      headers: { authorization: `Bearer ${bearer}` },
      method: "POST",
    });

  return { base, connect, deauthorize, sftpDisconnected };
};

describe("deauthorizing a user", () => {
  test("closes their sockets and SFTP but nobody else's", async () => {
    const agent = startAgent();
    const banned = agent.connect(await tokenFor("banned"));
    const other = agent.connect(await tokenFor("other"));
    expect(await banned.reply).toBe(WS_EVENTS.AUTH_SUCCESS);
    expect(await other.reply).toBe(WS_EVENTS.AUTH_SUCCESS);

    expect((await agent.deauthorize("banned")).status).toBe(204);
    expect(await banned.closed).toBe(ACCESS_REVOKED);
    expect(other.ws.readyState).toBe(WebSocket.OPEN);
    expect(agent.sftpDisconnected).toEqual(["banned"]);
  });

  test("refuses tokens issued before it and accepts later ones", async () => {
    const agent = startAgent();
    const old = await tokenFor("banned");
    await agent.deauthorize("banned");
    expect(await agent.connect(old).reply).toBe(WS_EVENTS.JWT_ERROR);
    const later = await tokenFor("banned", nowSeconds() + 2);
    expect(await agent.connect(later).reply).toBe(WS_EVENTS.AUTH_SUCCESS);
  });

  test("needs the node's token", async () => {
    const agent = startAgent();
    expect((await agent.deauthorize("banned", "wrong")).status).toBe(401);
    expect(agent.sftpDisconnected).toEqual([]);
  });
});
