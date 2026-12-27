import "server-only";
import { rememberBannedSessions } from "@/lib/banned-sessions";
import { DaemonClient } from "@/lib/daemon/client";
import { prisma } from "@/lib/db";
import { isDemoNode } from "@/lib/demo/constants";
import { redis } from "@/lib/redis";

export const revokeSessions = async (userId: string): Promise<void> => {
  const where = { OR: [{ userId }, { impersonatedBy: userId }] };
  const sessions = await prisma.session.findMany({
    select: { token: true },
    where,
  });
  await prisma.session.deleteMany({ where });
  try {
    await rememberBannedSessions(
      redis,
      userId,
      sessions.map((session) => session.token)
    );
  } catch (error) {
    console.warn("[bans] could not remember banned sessions", error);
  }
};

export const disconnectFromNodes = async (
  userId: string,
  issuedBefore: number
): Promise<void> => {
  const nodes = await prisma.node.findMany();
  await Promise.all(
    nodes
      .filter((node) => !isDemoNode(node))
      .map(async (node) => {
        try {
          await new DaemonClient(node).deauthorizeUser(userId, issuedBefore);
        } catch (error) {
          console.warn(
            `[bans] could not disconnect user ${userId} from node ${node.name}`,
            error
          );
        }
      })
  );
};
