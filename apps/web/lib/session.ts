import "server-only";
import { getSessionCookie } from "better-auth/cookies";
import { headers } from "next/headers";
import { redirect } from "next/navigation";
import { after } from "next/server";

import { auth } from "./auth";
import { bannedSessionUser } from "./banned-sessions";
import { BANNED_SIGN_IN_PATH, isBanned } from "./bans";
import { prisma } from "./db";
import { redis } from "./redis";
import { disconnectFromNodes, revokeSessions } from "./revoke-access";

const isUserBanned = async (id: string): Promise<boolean> =>
  isBanned(
    await prisma.user.findUnique({
      select: { banExpires: true, banned: true },
      where: { id },
    })
  );

const bannedHolder = async (session: {
  session: { impersonatedBy?: string | null };
  user: {
    banExpires?: Date | string | null;
    banned?: boolean | null;
    id: string;
  };
}): Promise<string | null> => {
  if (isBanned(session.user)) {
    return session.user.id;
  }
  const { impersonatedBy } = session.session;
  return impersonatedBy && (await isUserBanned(impersonatedBy))
    ? impersonatedBy
    : null;
};

export const getSession = async () => {
  const session = await auth.api.getSession({ headers: await headers() });
  if (!session) {
    return null;
  }
  const banned = await bannedHolder(session);
  if (!banned) {
    return session;
  }
  const issuedBefore = Math.floor(Date.now() / 1000);
  await revokeSessions(banned);
  after(() => disconnectFromNodes(banned, issuedBefore));
  return null;
};

const signInPath = async (): Promise<string> => {
  const cookie = getSessionCookie(await headers());
  if (!cookie) {
    return "/sign-in";
  }
  try {
    const userId = await bannedSessionUser(redis, cookie);
    return userId && (await isUserBanned(userId))
      ? BANNED_SIGN_IN_PATH
      : "/sign-in";
  } catch {
    return "/sign-in";
  }
};

export const requireSession = async () => {
  const session = await getSession();
  if (!session?.user) {
    redirect(await signInPath());
  }
  return session;
};

export const isStaff = (user: unknown): boolean => {
  const { role, superAdmin } = user as {
    role?: string | null;
    superAdmin?: boolean | null;
  };
  return role === "admin" || superAdmin === true;
};

export const requireUser = async () => {
  const { user } = await requireSession();
  return user;
};

export const requireAdmin = async () => {
  const user = await requireUser();
  const role = (user as { role?: string }).role ?? "user";
  const superAdmin = (user as { superAdmin?: boolean }).superAdmin ?? false;
  if (role !== "admin" && !superAdmin) {
    redirect("/dashboard");
  }
  return user;
};

export const requireSuperAdmin = async () => {
  const user = await requireUser();
  const superAdmin = (user as { superAdmin?: boolean }).superAdmin ?? false;
  if (!superAdmin) {
    redirect("/dashboard");
  }
  return user;
};
