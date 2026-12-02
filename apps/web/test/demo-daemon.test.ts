import { beforeEach, describe, expect, mock, test } from "bun:test";

import {
  daemonServerDetailsSchema,
  filesListResultSchema,
} from "@bytepanel/protocol";

mock.module("@/lib/db", () => ({
  prisma: {
    backup: { findUnique: () => null, update: () => null },
    server: {
      findUnique: () => ({ memory: 2048 }),
      updateMany: () => null,
    },
  },
}));
mock.module("@/lib/events/emit", () => ({ emitActivity: () => null }));

const { demoDaemon, demoSnapshot, resetDemoServers } =
  await import("@/lib/demo/daemon");

const UUID = "de000000-0000-4000-8000-000000000001";

const names = async (dir: string) => {
  const { entries } = await demoDaemon.listDirectory(UUID, dir);
  return entries.map((e) => e.name);
};

describe("demo daemon", () => {
  beforeEach(() => {
    resetDemoServers();
  });

  test("seeds a browsable file tree that matches the protocol", async () => {
    const result = await demoDaemon.listDirectory(UUID, "/");
    expect(filesListResultSchema.parse(result).path).toBe("/");
    expect(result.entries[0]?.type).toBe("dir");
    expect(await names("/")).toContain("server.properties");
    expect(await demoDaemon.getFileContents(UUID, "/eula.txt")).toContain(
      "eula=true"
    );
  });

  test("writes, renames and deletes files", async () => {
    await demoDaemon.writeFile(UUID, "/notes/todo.txt", "hello");
    expect(await names("/notes")).toEqual(["todo.txt"]);
    await demoDaemon.renameFiles(UUID, "/", [{ from: "notes", to: "docs" }]);
    expect(await demoDaemon.getFileContents(UUID, "/docs/todo.txt")).toBe(
      "hello"
    );
    await demoDaemon.deleteFiles(UUID, "/", ["docs"]);
    expect(await names("/")).not.toContain("docs");
    expect(demoDaemon.listDirectory(UUID, "/docs")).rejects.toThrow(
      "Directory not found"
    );
  });

  test("keeps paths inside the server root", async () => {
    await demoDaemon.writeFile(UUID, "../../etc/passwd", "x");
    expect(await names("/etc")).toEqual(["passwd"]);
  });

  test("compresses and extracts archives it made", async () => {
    await demoDaemon.createDirectory(UUID, "/", "box");
    await demoDaemon.writeFile(UUID, "/box/a.txt", "a");
    const archive = await demoDaemon.compressFiles(UUID, "/", ["box"]);
    expect(archive).toMatch(/^archive-.*\.tar\.gz$/u);
    await demoDaemon.deleteFiles(UUID, "/", ["box"]);
    await demoDaemon.decompressFile(UUID, "/", archive);
    expect(await demoDaemon.getFileContents(UUID, "/box/a.txt")).toBe("a");
  });

  test("refuses binary files and remote pulls", () => {
    expect(demoDaemon.getFileContents(UUID, "/server.jar")).rejects.toThrow();
    expect(
      demoDaemon.pullFile(UUID, { directory: "/", url: "https://x.test/a" })
    ).rejects.toThrow("demo mode");
  });

  test("reports power state, stats and console lines", async () => {
    const details = await demoDaemon.getServer(UUID);
    expect(daemonServerDetailsSchema.parse(details).utilization.state).toBe(
      "offline"
    );
    expect(details.utilization.memoryLimitBytes).toBe(2048 * 1024 * 1024);

    await demoDaemon.sendCommands(UUID, ["list"]);
    let snapshot = await demoSnapshot(UUID, 0);
    expect(snapshot.lines.at(-1)?.text).toContain("not running");

    await demoDaemon.power(UUID, "start");
    snapshot = await demoSnapshot(UUID, null);
    expect(snapshot.state).toBe("starting");
    expect(snapshot.lines).toEqual([]);

    await demoDaemon.power(UUID, "kill");
    snapshot = await demoSnapshot(UUID, null);
    expect(snapshot.state).toBe("offline");
  });
});
