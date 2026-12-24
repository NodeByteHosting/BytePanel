import "server-only";
import { randomUUID } from "node:crypto";

import type { Backup, Server } from "@prisma/client";
import { ulid } from "ulid";

import type { Daemon } from "@/lib/daemon/client";
import { prisma } from "@/lib/db";

import { ServiceError } from "./service";

export const defaultBackupName = (prefix = "Backup") =>
  `${prefix} ${new Date().toISOString().slice(0, 16).replace("T", " ")}`;

/**
 * Deletes the oldest unlocked, finished backup. Returns it, or null when
 * every backup is locked or still running.
 */
const rotateOldestBackup = async (
  server: Pick<Server, "id" | "uuid">,
  daemon: Daemon
): Promise<Backup | null> => {
  const oldest = await prisma.backup.findFirst({
    orderBy: { createdAt: "asc" },
    where: {
      completedAt: { not: null },
      deletedAt: null,
      isLocked: false,
      serverId: server.id,
    },
  });
  if (!oldest) {
    return null;
  }
  await daemon.deleteBackup(server.uuid, oldest.uuid);
  await prisma.backup.update({
    data: { deletedAt: new Date() },
    where: { id: oldest.id },
  });
  return oldest;
};

/**
 * Creates a backup row and asks the node to start it. Enforces the server's
 * backup limit; with `rotate`, frees a slot by deleting the oldest unlocked
 * backup instead of failing.
 */
export const startBackup = async (
  server: Pick<Server, "id" | "uuid" | "backupLimit">,
  daemon: Daemon,
  options: { name?: string; ignored: string; rotate?: boolean }
): Promise<{ backup: Backup; rotated: Backup | null }> => {
  if (server.backupLimit === 0) {
    throw new ServiceError("Your plan doesn't include backups.");
  }
  let rotated: Backup | null = null;
  const count = await prisma.backup.count({
    where: { deletedAt: null, serverId: server.id },
  });
  if (count >= server.backupLimit) {
    if (options.rotate) {
      rotated = await rotateOldestBackup(server, daemon);
    }
    if (!rotated || count - 1 >= server.backupLimit) {
      throw new ServiceError(
        `Backup limit reached (${server.backupLimit}). Delete an old backup first.`
      );
    }
  }
  const backup = await prisma.backup.create({
    data: {
      id: ulid(),
      ignoredFiles: options.ignored,
      name: options.name || defaultBackupName(),
      serverId: server.id,
      uuid: randomUUID(),
    },
  });
  try {
    await daemon.createBackup(server.uuid, backup.uuid, options.ignored);
  } catch (error) {
    await prisma.backup.delete({ where: { id: backup.id } });
    throw error;
  }
  return { backup, rotated };
};
