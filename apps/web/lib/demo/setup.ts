import "server-only";
import { hashPassword } from "better-auth/crypto";

import { generateDaemonToken } from "@/lib/daemon/tokens";
import { prisma } from "@/lib/db";
import { emitActivity } from "@/lib/events/emit";
import { destroyServer } from "@/lib/servers/service";
import { SETTINGS_ID } from "@/lib/settings";

import {
  DEMO_ALLOCATION_ID,
  DEMO_EMAIL,
  DEMO_LOCATION_ID,
  DEMO_LOCATION_SHORT,
  DEMO_NAME,
  DEMO_NODE_FQDN,
  DEMO_NODE_ID,
  DEMO_NODE_UUID,
  DEMO_PASSWORD,
  DEMO_SERVER_ID,
  DEMO_SERVER_UUID,
  DEMO_USER_ID,
} from "./constants";
import { resetDemoServers } from "./daemon";

export class DemoSetupError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "DemoSetupError";
  }
}

const DEMO_LIMITS = {
  allocationLimit: 1,
  backupLimit: 3,
  cpu: 200,
  disk: 10_240,
  memory: 4096,
};

// Prefer a Minecraft egg so the seeded files and console look right; fall back
// to any egg, or none at all on a fresh panel.
const pickEgg = async () =>
  (await prisma.egg.findFirst({
    orderBy: { name: "asc" },
    where: {
      OR: [
        { slug: { contains: "paper", mode: "insensitive" } },
        { name: { contains: "paper", mode: "insensitive" } },
        { name: { contains: "minecraft", mode: "insensitive" } },
      ],
    },
  })) ?? (await prisma.egg.findFirst({ orderBy: { name: "asc" } }));

const firstImage = (images: unknown): string | undefined =>
  Object.values((images ?? {}) as Record<string, string>)[0];

const setDemoFlag = (demoMode: boolean) =>
  prisma.panelSettings.upsert({
    create: { demoMode, id: SETTINGS_ID },
    update: { demoMode },
    where: { id: SETTINGS_ID },
  });

const removeDemoRecords = async () => {
  // Servers the demo account owns elsewhere should not exist (demo accounts
  // can't order servers), but clean up properly if an admin made one.
  const elsewhere = await prisma.server.findMany({
    select: { id: true },
    where: {
      deletedAt: null,
      nodeId: { not: DEMO_NODE_ID },
      userId: DEMO_USER_ID,
    },
  });
  await Promise.all(
    elsewhere.map((server) => destroyServer(server.id, { force: true }))
  );

  await prisma.$transaction([
    prisma.server.deleteMany({
      where: {
        OR: [
          { id: DEMO_SERVER_ID },
          { nodeId: DEMO_NODE_ID },
          { userId: DEMO_USER_ID },
        ],
      },
    }),
    prisma.node.deleteMany({ where: { id: DEMO_NODE_ID } }),
    prisma.location.deleteMany({ where: { id: DEMO_LOCATION_ID } }),
    prisma.user.deleteMany({ where: { id: DEMO_USER_ID } }),
  ]);
};

export const enableDemoMode = async () => {
  const clash = await prisma.user.findUnique({
    select: { id: true },
    where: { email: DEMO_EMAIL },
  });
  if (clash && clash.id !== DEMO_USER_ID) {
    throw new DemoSetupError(
      `A real account already uses ${DEMO_EMAIL}. Rename it before turning on demo mode.`
    );
  }
  const locationClash = await prisma.location.findUnique({
    select: { id: true },
    where: { short: DEMO_LOCATION_SHORT },
  });
  if (locationClash && locationClash.id !== DEMO_LOCATION_ID) {
    throw new DemoSetupError(
      `A location named "${DEMO_LOCATION_SHORT}" already exists. Rename it before turning on demo mode.`
    );
  }

  const [egg, password] = await Promise.all([
    pickEgg(),
    hashPassword(DEMO_PASSWORD),
  ]);
  const { daemonToken, daemonTokenId } = generateDaemonToken();
  const now = new Date();

  // Start from a clean slate so turning demo mode on also resets it.
  await removeDemoRecords();
  resetDemoServers();

  await prisma.$transaction(async (tx) => {
    await tx.user.create({
      data: {
        email: DEMO_EMAIL,
        emailVerified: true,
        id: DEMO_USER_ID,
        name: DEMO_NAME,
        role: "user",
      },
    });
    await tx.account.create({
      data: {
        accountId: DEMO_USER_ID,
        id: `${DEMO_USER_ID}-credential`,
        password,
        providerId: "credential",
        userId: DEMO_USER_ID,
      },
    });
    await tx.location.create({
      data: {
        id: DEMO_LOCATION_ID,
        long: "Demo (simulated)",
        short: DEMO_LOCATION_SHORT,
      },
    });
    await tx.node.create({
      data: {
        daemonToken,
        daemonTokenId,
        description:
          "Simulated node created by demo mode. Turn off demo mode to remove it.",
        disk: 20_480,
        fqdn: DEMO_NODE_FQDN,
        id: DEMO_NODE_ID,
        locationId: DEMO_LOCATION_ID,
        memory: 8192,
        name: "Demo Node",
        public: false,
        uuid: DEMO_NODE_UUID,
      },
    });
    await tx.allocation.create({
      data: {
        id: DEMO_ALLOCATION_ID,
        ip: "127.0.0.1",
        ipAlias: "play.demo.invalid",
        nodeId: DEMO_NODE_ID,
        port: 25_565,
      },
    });
    await tx.server.create({
      data: {
        ...DEMO_LIMITS,
        allocationId: DEMO_ALLOCATION_ID,
        description: "A sample server with simulated data. Try anything!",
        eggId: egg?.id ?? null,
        id: DEMO_SERVER_ID,
        image:
          firstImage(egg?.dockerImages) ?? "ghcr.io/pterodactyl/yolks:java_21",
        installedAt: now,
        name: "Demo Server",
        nodeId: DEMO_NODE_ID,
        startup: egg?.startup || "java -Xmx{{SERVER_MEMORY}}M -jar server.jar",
        userId: DEMO_USER_ID,
        uuid: DEMO_SERVER_UUID,
      },
    });
    await tx.allocation.update({
      data: { serverId: DEMO_SERVER_ID },
      where: { id: DEMO_ALLOCATION_ID },
    });
  });

  await emitActivity({
    message: "Demo server created",
    phase: "server:deploy",
    serverId: DEMO_SERVER_ID,
  });
  await setDemoFlag(true);
};

export const disableDemoMode = async () => {
  await removeDemoRecords();
  resetDemoServers();
  await setDemoFlag(false);
};
