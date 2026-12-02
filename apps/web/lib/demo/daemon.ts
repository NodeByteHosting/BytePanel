import "server-only";
import { createHash } from "node:crypto";
import nodePath from "node:path";

import type {
  DaemonServerDetails,
  FileEntry,
  FilesListResult,
  PowerAction,
  PowerState,
  ResourceUsage,
  SystemInfo,
} from "@bytepanel/protocol";

import type { Daemon } from "@/lib/daemon/client";
import { DaemonError } from "@/lib/daemon/errors";
import { prisma } from "@/lib/db";
import { emitActivity } from "@/lib/events/emit";

import { DEMO_DISABLED_MESSAGE } from "./constants";

const { posix } = nodePath;

// A stand-in for the node daemon, used for servers on the demo node. All
// state lives in this process's memory: it resets when the panel restarts
// and when demo mode is turned off. Running several panel instances gives
// each its own copy.

const MB = 1024 * 1024;
const MAX_LOGS = 500;
const BASE_DISK_BYTES = 320 * MB;
const DAEMON_PREFIX = "[BytePanel Daemon]";

interface DemoFile {
  type: "file" | "dir";
  content: string;
  size?: number;
  binary?: boolean;
  archive?: Map<string, DemoFile>;
  mtime: Date;
}

type FileTree = Map<string, DemoFile>;

interface DemoServer {
  state: PowerState;
  startedAt: number | null;
  logs: { seq: number; text: string }[];
  seq: number;
  files: FileTree;
  backups: Map<string, FileTree>;
  timers: Set<ReturnType<typeof setTimeout>>;
  rx: number;
  tx: number;
  players: string[];
}

const stamp = () => new Date().toTimeString().slice(0, 8);
const info = (text: string) => `[${stamp()} INFO]: ${text}`;
const warn = (text: string) => `[${stamp()} WARN]: ${text}`;
const daemonLine = (text: string) => `${DAEMON_PREFIX} ${text}`;

const SERVER_PROPERTIES = `#Minecraft server properties
allow-flight=false
difficulty=easy
enable-command-block=false
gamemode=survival
hardcore=false
level-name=world
level-seed=
max-players=20
motd=A BytePanel demo server
online-mode=true
pvp=true
server-port=25565
spawn-protection=16
view-distance=10
white-list=false
`;

const seedFiles = (): FileTree => {
  const now = new Date();
  const text = (content: string): DemoFile => ({
    content,
    mtime: now,
    type: "file",
  });
  const binary = (size: number): DemoFile => ({
    binary: true,
    content: "",
    mtime: now,
    size,
    type: "file",
  });
  const dir = (): DemoFile => ({ content: "", mtime: now, type: "dir" });
  return new Map<string, DemoFile>([
    ["/config", dir()],
    [
      "/config/paper-global.yml",
      text(
        "# Paper global configuration\nchunk-loading-basic:\n  autoconfig-send-distance: true\n  player-max-chunk-load-rate: 100.0\nmessages:\n  no-permission: '&cI''m sorry, but you do not have permission to perform this command.'\n"
      ),
    ],
    ["/logs", dir()],
    [
      "/logs/latest.log",
      text(
        '[12:00:00 INFO]: Starting minecraft server version 1.21.4\n[12:00:03 INFO]: Done (3.104s)! For help, type "help"\n'
      ),
    ],
    ["/plugins", dir()],
    [
      "/plugins/README.txt",
      text("Drop plugin .jar files in this folder, then restart the server.\n"),
    ],
    ["/world", dir()],
    ["/world/region", dir()],
    ["/world/region/r.0.0.mca", binary(9 * MB)],
    ["/world/region/r.0.-1.mca", binary(7 * MB)],
    ["/world/level.dat", binary(2 * 1024)],
    ["/banned-ips.json", text("[]\n")],
    ["/banned-players.json", text("[]\n")],
    [
      "/eula.txt",
      text(
        "#By changing the setting below to TRUE you are indicating your agreement to the EULA (https://aka.ms/MinecraftEULA).\neula=true\n"
      ),
    ],
    ["/ops.json", text("[]\n")],
    ["/server.jar", binary(51 * MB)],
    ["/server.properties", text(SERVER_PROPERTIES)],
    ["/whitelist.json", text("[]\n")],
  ]);
};

const store = globalThis as unknown as {
  bytepanelDemoServers?: Map<string, DemoServer>;
};
const servers = store.bytepanelDemoServers ?? new Map<string, DemoServer>();
store.bytepanelDemoServers = servers;

const log = (server: DemoServer, ...lines: string[]) => {
  for (const text of lines) {
    server.seq += 1;
    server.logs.push({ seq: server.seq, text });
  }
  if (server.logs.length > MAX_LOGS) {
    server.logs.splice(0, server.logs.length - MAX_LOGS);
  }
};

const stateOf = (uuid: string): DemoServer => {
  let server = servers.get(uuid);
  if (!server) {
    server = {
      backups: new Map(),
      files: seedFiles(),
      logs: [],
      players: [],
      rx: 0,
      seq: 0,
      startedAt: null,
      state: "offline",
      timers: new Set(),
      tx: 0,
    };
    servers.set(uuid, server);
    log(server, daemonLine("Demo server ready. Press Start to boot it."));
  }
  return server;
};

const later = (server: DemoServer, ms: number, fn: () => void) => {
  const timer = setTimeout(() => {
    server.timers.delete(timer);
    fn();
  }, ms);
  server.timers.add(timer);
};

const clearTimers = (server: DemoServer) => {
  for (const timer of server.timers) {
    clearTimeout(timer);
  }
  server.timers.clear();
};

export const resetDemoServers = () => {
  for (const server of servers.values()) {
    clearTimers(server);
  }
  servers.clear();
};

// --- Power and console ------------------------------------------------------

const BOOT_LINES = [
  "Starting minecraft server version 1.21.4",
  "Loading properties",
  "Default game type: SURVIVAL",
  "Starting Minecraft server on *:25565",
  'Preparing level "world"',
  "Preparing start region for dimension minecraft:overworld",
  "Preparing spawn area: 52%",
  "Preparing spawn area: 100%",
];

const start = (server: DemoServer) => {
  if (server.state !== "offline") {
    return;
  }
  server.state = "starting";
  log(server, daemonLine("Server marked as starting..."));
  for (const [index, line] of BOOT_LINES.entries()) {
    later(server, 350 * (index + 1), () => log(server, info(line)));
  }
  later(server, 350 * (BOOT_LINES.length + 1), () => {
    server.state = "running";
    server.startedAt = Date.now();
    log(server, info('Done (3.104s)! For help, type "help"'));
    log(server, daemonLine("Server marked as running."));
  });
};

const stop = (server: DemoServer, then?: () => void) => {
  if (server.state === "offline" || server.state === "stopping") {
    return;
  }
  clearTimers(server);
  server.state = "stopping";
  log(server, daemonLine("Server marked as stopping..."));
  log(server, info("Stopping the server"), info("Saving players"));
  later(server, 600, () => log(server, info("Saving worlds")));
  later(server, 1400, () => {
    server.state = "offline";
    server.startedAt = null;
    server.players = [];
    log(server, daemonLine("Server marked as offline."));
    then?.();
  });
};

const kill = (server: DemoServer) => {
  clearTimers(server);
  server.state = "offline";
  server.startedAt = null;
  server.players = [];
  log(server, daemonLine("Server process was killed."));
};

export const demoPower = (uuid: string, action: PowerAction) => {
  const server = stateOf(uuid);
  switch (action) {
    case "start": {
      start(server);
      break;
    }
    case "stop": {
      stop(server);
      break;
    }
    case "restart": {
      if (server.state === "offline") {
        start(server);
      } else {
        stop(server, () => start(server));
      }
      break;
    }
    case "kill": {
      kill(server);
      break;
    }
    default: {
      break;
    }
  }
};

const COMMANDS: Record<string, (server: DemoServer, args: string[]) => void> = {
  help: (server) =>
    log(
      server,
      info("--------- Help: Index (demo) ---------"),
      info("/list - Lists players on the server"),
      info("/say <message> - Broadcasts a message"),
      info("/time - Shows the time of day"),
      info("/version - Shows the server version"),
      info("/op <player> - Gives a player operator status"),
      info("/stop - Stops the server")
    ),
  list: (server) =>
    log(
      server,
      info(
        `There are ${server.players.length} of a max of 20 players online: ${server.players.join(", ")}`
      )
    ),
  op: (server, [player]) =>
    log(
      server,
      player
        ? info(`Made ${player} a server operator`)
        : warn("Usage: /op <player>")
    ),
  say: (server, args) => log(server, info(`[Server] ${args.join(" ")}`)),
  stop: (server) => stop(server),
  time: (server) =>
    log(server, info(`The time is ${Math.floor(Math.random() * 24_000)}`)),
  version: (server) =>
    log(
      server,
      info("This server is running Paper version 1.21.4 (BytePanel demo)")
    ),
};

export const demoCommand = (uuid: string, command: string) => {
  const server = stateOf(uuid);
  if (server.state !== "running") {
    log(server, daemonLine("The server is not running."));
    return;
  }
  const [name = "", ...args] = command.trim().replace(/^\//u, "").split(/\s+/u);
  log(server, `> ${command}`);
  const handler = COMMANDS[name.toLowerCase()];
  if (handler) {
    handler(server, args);
  } else {
    log(server, info('Unknown command. Type "/help" for help.'));
  }
};

// --- Stats --------------------------------------------------------------------

const treeBytes = (tree: FileTree) => {
  let total = 0;
  for (const file of tree.values()) {
    if (file.type === "file") {
      total += file.size ?? Buffer.byteLength(file.content);
    }
  }
  return total;
};

const usage = (server: DemoServer, memoryMb: number): ResourceUsage => {
  const limit = Math.max(memoryMb, 512) * MB;
  const running = server.state === "running";
  const active = server.state !== "offline";
  if (running) {
    server.rx += Math.floor(20_000 + Math.random() * 60_000);
    server.tx += Math.floor(40_000 + Math.random() * 120_000);
  }
  let memoryBytes = 0;
  if (running) {
    memoryBytes = Math.floor(limit * (0.45 + Math.random() * 0.15));
  } else if (active) {
    memoryBytes = Math.floor(limit * 0.2);
  }
  let cpuAbsolute = 0;
  if (running) {
    cpuAbsolute = 12 + Math.random() * 30;
  } else if (active) {
    cpuAbsolute = 60 + Math.random() * 40;
  }
  return {
    cpuAbsolute: Math.round(cpuAbsolute * 100) / 100,
    diskBytes: BASE_DISK_BYTES + treeBytes(server.files),
    memoryBytes,
    memoryLimitBytes: limit,
    network: { rxBytes: server.rx, txBytes: server.tx },
    state: server.state,
    uptimeMs: server.startedAt ? Date.now() - server.startedAt : 0,
  };
};

const memoryOf = async (uuid: string) => {
  const row = await prisma.server.findUnique({
    select: { memory: true },
    where: { uuid },
  });
  return row?.memory ?? 1024;
};

export const demoSnapshot = async (uuid: string, after: number | null) => {
  const server = stateOf(uuid);
  return {
    lines:
      after === null
        ? []
        : server.logs.filter((line) => line.seq > after).slice(-200),
    seq: server.seq,
    state: server.state,
    stats: usage(server, await memoryOf(uuid)),
  };
};

// --- Files ----------------------------------------------------------------

const clean = (...parts: string[]): string => {
  const joined = posix.normalize(`/${parts.join("/")}`);
  if (joined.includes("\0")) {
    throw new DaemonError("Invalid path", 400);
  }
  return joined.length > 1 ? joined.replace(/\/+$/u, "") : "/";
};

const parentOf = (path: string) => posix.dirname(path);

const isWithin = (path: string, dir: string) =>
  path === dir || path.startsWith(dir === "/" ? "/" : `${dir}/`);

const ensureDir = (tree: FileTree, dir: string) => {
  if (dir === "/") {
    return;
  }
  const existing = tree.get(dir);
  if (existing?.type === "file") {
    throw new DaemonError(`${dir} is a file`, 400);
  }
  if (!existing) {
    ensureDir(tree, parentOf(dir));
    tree.set(dir, { content: "", mtime: new Date(), type: "dir" });
  }
};

const requireDir = (tree: FileTree, dir: string) => {
  if (dir !== "/" && tree.get(dir)?.type !== "dir") {
    throw new DaemonError("Directory not found", 404);
  }
};

const MIME: Record<string, string> = {
  ".gz": "application/gzip",
  ".jar": "application/java-archive",
  ".json": "application/json",
  ".log": "text/plain",
  ".properties": "text/plain",
  ".txt": "text/plain",
  ".yml": "text/yaml",
};

const entryOf = (path: string, file: DemoFile): FileEntry => ({
  mime:
    file.type === "dir"
      ? "inode/directory"
      : (MIME[posix.extname(path)] ?? "application/octet-stream"),
  mode: file.type === "dir" ? "drwxr-xr-x" : "-rw-r--r--",
  mtime: file.mtime.toISOString(),
  name: posix.basename(path),
  size:
    file.type === "dir" ? 0 : (file.size ?? Buffer.byteLength(file.content)),
  type: file.type,
});

const copyTree = (tree: FileTree): FileTree =>
  new Map([...tree].map(([path, file]) => [path, { ...file }]));

const moveTree = (tree: FileTree, from: string, to: string) => {
  if (!tree.has(from)) {
    throw new DaemonError(`${posix.basename(from)} not found`, 404);
  }
  if (tree.has(to)) {
    throw new DaemonError(`${posix.basename(to)} already exists`, 409);
  }
  if (isWithin(to, from)) {
    throw new DaemonError("Cannot move a folder into itself", 400);
  }
  ensureDir(tree, parentOf(to));
  const moving = [...tree].filter(([path]) => isWithin(path, from));
  for (const [path, file] of moving) {
    tree.delete(path);
    tree.set(to + path.slice(from.length), file);
  }
};

// --- Backups and installs ----------------------------------------------------

const completeBackup = async (
  uuid: string,
  backupUuid: string,
  tree: FileTree
) => {
  const backup = await prisma.backup.findUnique({
    where: { uuid: backupUuid },
  });
  if (!backup) {
    return;
  }
  const bytes = BASE_DISK_BYTES + treeBytes(tree);
  await prisma.backup.update({
    data: {
      bytes: BigInt(bytes),
      checksum: `sha1:${createHash("sha1").update(backupUuid).digest("hex")}`,
      completedAt: new Date(),
      isSuccessful: true,
    },
    where: { id: backup.id },
  });
  await emitActivity({
    message: `Backup "${backup.name}" completed`,
    phase: "server:backup.complete",
    serverId: backup.serverId,
    source: "daemon",
  });
  log(stateOf(uuid), daemonLine(`Backup "${backup.name}" completed.`));
};

const clearStatus = async (uuid: string) => {
  await prisma.server.updateMany({ data: { status: null }, where: { uuid } });
};

const swallow = async (promise: Promise<unknown>) => {
  try {
    await promise;
  } catch (error) {
    console.warn("[demo] background task failed", error);
  }
};

// --- Client -------------------------------------------------------------------

// Runs a synchronous operation and reports its outcome as a promise, the way
// the real daemon client does.
const run = <T>(fn: () => T): Promise<T> => {
  try {
    return Promise.resolve(fn());
  } catch (error) {
    return Promise.reject(error);
  }
};

const compareEntries = (a: FileEntry, b: FileEntry) => {
  if (a.type === b.type) {
    return a.name.localeCompare(b.name);
  }
  return a.type === "dir" ? -1 : 1;
};

const SYSTEM_INFO: SystemInfo = {
  architecture: "x64",
  commit: null,
  cpuCount: 4,
  dockerVersion: "demo",
  kernelVersion: "demo",
  os: "BytePanel demo node",
  version: "demo",
};

const listDirectory = (uuid: string, directory: string): FilesListResult => {
  const { files } = stateOf(uuid);
  const dir = clean(directory);
  requireDir(files, dir);
  const entries = [...files]
    .filter(([path]) => path !== dir && parentOf(path) === dir)
    .map(([path, file]) => entryOf(path, file))
    .toSorted(compareEntries);
  return { entries, path: dir };
};

const getFileContents = (uuid: string, file: string): string => {
  const entry = stateOf(uuid).files.get(clean(file));
  if (entry?.type !== "file") {
    throw new DaemonError("File not found", 404);
  }
  if (entry.binary) {
    throw new DaemonError("This file can't be opened in the editor", 400);
  }
  return entry.content;
};

const writeFile = (uuid: string, file: string, content: string) => {
  const { files } = stateOf(uuid);
  const target = clean(file);
  if (files.get(target)?.type === "dir") {
    throw new DaemonError("That path is a folder", 400);
  }
  ensureDir(files, parentOf(target));
  files.set(target, { content, mtime: new Date(), type: "file" });
};

const deleteFiles = (uuid: string, root: string, names: string[]) => {
  const { files } = stateOf(uuid);
  for (const name of names) {
    const target = clean(root, name);
    if (target === "/") {
      throw new DaemonError("Cannot delete the root folder", 400);
    }
    for (const path of files.keys()) {
      if (isWithin(path, target)) {
        files.delete(path);
      }
    }
  }
};

const renameFiles = (
  uuid: string,
  root: string,
  names: { from: string; to: string }[]
) => {
  const { files } = stateOf(uuid);
  for (const { from, to } of names) {
    moveTree(files, clean(root, from), clean(root, to));
  }
};

const createDirectory = (uuid: string, dir: string, name: string) => {
  const { files } = stateOf(uuid);
  const target = clean(dir, name);
  if (files.has(target)) {
    throw new DaemonError(`${name} already exists`, 409);
  }
  ensureDir(files, target);
};

const compressFiles = (uuid: string, root: string, names: string[]) => {
  const { files } = stateOf(uuid);
  const base = clean(root);
  requireDir(files, base);
  const archive: FileTree = new Map();
  for (const name of names) {
    const target = clean(base, name);
    if (!files.has(target)) {
      throw new DaemonError(`${name} not found`, 404);
    }
    for (const [path, file] of files) {
      if (isWithin(path, target)) {
        archive.set(posix.relative(base, path), { ...file });
      }
    }
  }
  const archiveName = `archive-${new Date().toISOString().replaceAll(/[:.]/gu, "-")}.tar.gz`;
  files.set(clean(base, archiveName), {
    archive,
    binary: true,
    content: "",
    mtime: new Date(),
    size: Math.max(1024, Math.floor(treeBytes(archive) * 0.6)),
    type: "file",
  });
  return archiveName;
};

const decompressFile = (uuid: string, root: string, file: string) => {
  const { files } = stateOf(uuid);
  const base = clean(root);
  const entry = files.get(clean(base, file));
  if (entry?.type !== "file") {
    throw new DaemonError("Archive not found", 404);
  }
  if (!entry.archive) {
    throw new DaemonError(
      "Only archives made in the demo can be extracted",
      400
    );
  }
  for (const [relative, archived] of entry.archive) {
    const target = clean(base, relative);
    if (archived.type === "dir") {
      ensureDir(files, target);
    } else {
      ensureDir(files, parentOf(target));
      files.set(target, { ...archived, mtime: new Date() });
    }
  }
};

const reinstall = (uuid: string) => {
  const server = stateOf(uuid);
  kill(server);
  server.files = seedFiles();
  log(server, daemonLine("Reinstalling server files..."));
  later(server, 1500, () => {
    log(server, daemonLine("Installation completed."));
    void swallow(clearStatus(uuid));
  });
};

const createBackup = (uuid: string, backupUuid: string) => {
  const server = stateOf(uuid);
  const snapshot = copyTree(server.files);
  server.backups.set(backupUuid, snapshot);
  log(server, daemonLine("Starting backup..."));
  later(server, 2000, () => {
    void swallow(completeBackup(uuid, backupUuid, snapshot));
  });
};

const restoreBackup = (
  uuid: string,
  backupUuid: string,
  truncateDirectory: boolean
) => {
  const server = stateOf(uuid);
  const snapshot = server.backups.get(backupUuid);
  kill(server);
  log(server, daemonLine("Restoring backup..."));
  later(server, 1500, () => {
    if (snapshot) {
      const restored = copyTree(snapshot);
      server.files = truncateDirectory
        ? restored
        : new Map([...server.files, ...restored]);
    }
    log(server, daemonLine("Backup restored."));
    void swallow(clearStatus(uuid));
  });
};

const sendCommands = (uuid: string, commands: string[]) => {
  for (const command of commands) {
    demoCommand(uuid, command);
  }
};

const deleteServer = (uuid: string) => {
  const server = servers.get(uuid);
  if (server) {
    clearTimers(server);
    servers.delete(uuid);
  }
};

const getServer = async (uuid: string): Promise<DaemonServerDetails> => {
  const { stats } = await demoSnapshot(uuid, null);
  return { isInstalling: false, isSuspended: false, utilization: stats, uuid };
};

export const demoDaemon: Daemon = {
  compressFiles: (uuid, root, names) =>
    run(() => compressFiles(uuid, root, names)),
  createBackup: (uuid, backupUuid) => run(() => createBackup(uuid, backupUuid)),
  createDirectory: (uuid, dir, name) =>
    run(() => createDirectory(uuid, dir, name)),
  createServer: (uuid) =>
    run(() => {
      stateOf(uuid);
    }),
  decompressFile: (uuid, root, file) =>
    run(() => decompressFile(uuid, root, file)),
  deleteBackup: (uuid, backupUuid) =>
    run(() => {
      stateOf(uuid).backups.delete(backupUuid);
    }),
  deleteFiles: (uuid, root, names) => run(() => deleteFiles(uuid, root, names)),
  deleteServer: (uuid) => run(() => deleteServer(uuid)),
  getFileContents: (uuid, file) => run(() => getFileContents(uuid, file)),
  getServer,
  listDirectory: (uuid, directory) => run(() => listDirectory(uuid, directory)),
  logs: (uuid, size = 100) =>
    run(() =>
      stateOf(uuid)
        .logs.slice(-size)
        .map((line) => line.text)
    ),
  power: (uuid, action) => run(() => demoPower(uuid, action)),
  pullFile: () => Promise.reject(new DaemonError(DEMO_DISABLED_MESSAGE, 403)),
  reinstall: (uuid) => run(() => reinstall(uuid)),
  renameFiles: (uuid, root, names) => run(() => renameFiles(uuid, root, names)),
  restoreBackup: (uuid, backupUuid, truncateDirectory) =>
    run(() => restoreBackup(uuid, backupUuid, truncateDirectory)),
  sendCommands: (uuid, commands) => run(() => sendCommands(uuid, commands)),
  sync: () => Promise.resolve(),
  system: () => Promise.resolve(SYSTEM_INFO),
  writeFile: (uuid, file, content) => run(() => writeFile(uuid, file, content)),
};
