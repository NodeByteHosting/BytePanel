import { APIError } from "better-auth/api";
import { NextResponse } from "next/server";
import { z } from "zod";

import { getRequestIp, logEvent } from "@/lib/audit";
import { auth } from "@/lib/auth";
import { prisma } from "@/lib/db";
import { requireAdmin } from "@/lib/session";

const createSchema = z.object({
  email: z.email("Enter a valid email address"),
  name: z.string().trim().min(1, "Enter a name").max(100),
  password: z
    .string()
    .min(8, "The password must be at least 8 characters")
    .max(128, "The password must be at most 128 characters"),
  role: z.enum(["user", "admin"]).default("user"),
});

export const POST = async (req: Request) => {
  const actor = await requireAdmin();

  const parsed = createSchema.safeParse(await req.json().catch(() => null));
  if (!parsed.success) {
    return NextResponse.json(
      { error: parsed.error.issues[0]?.message ?? "Invalid input" },
      { status: 400 }
    );
  }
  const { name, password, role } = parsed.data;
  const email = parsed.data.email.toLowerCase();

  if (
    await prisma.user.findUnique({ select: { id: true }, where: { email } })
  ) {
    return NextResponse.json(
      { error: "A user with that email already exists" },
      { status: 409 }
    );
  }

  try {
    const { user } = await auth.api.createUser({
      body: { email, name, password, role },
    });
    await logEvent({
      action: "admin.user.create",
      actorEmail: actor.email,
      actorId: actor.id,
      ipAddress: getRequestIp(req),
      metadata: { email, role },
      targetId: user.id,
      targetType: "user",
      userAgent: req.headers.get("user-agent"),
    });
    return NextResponse.json(
      { user: { email: user.email, id: user.id, name: user.name } },
      { status: 201 }
    );
  } catch (error) {
    if (error instanceof APIError) {
      return NextResponse.json({ error: error.message }, { status: 400 });
    }
    throw error;
  }
};

export const GET = async (req: Request) => {
  await requireAdmin();

  const { searchParams } = new URL(req.url);
  const page = Math.max(1, Number(searchParams.get("page") ?? "1"));
  const q = searchParams.get("q")?.trim() ?? "";
  const pageSize = 25;

  const where = q
    ? {
        OR: [
          { email: { contains: q, mode: "insensitive" as const } },
          { name: { contains: q, mode: "insensitive" as const } },
        ],
      }
    : {};

  const [users, total] = await Promise.all([
    prisma.user.findMany({
      orderBy: { createdAt: "desc" },
      select: {
        _count: { select: { servers: true } },
        banExpires: true,
        banReason: true,
        banned: true,
        createdAt: true,
        email: true,
        id: true,
        image: true,
        name: true,
        role: true,
        superAdmin: true,
      },
      skip: (page - 1) * pageSize,
      take: pageSize,
      where,
    }),
    prisma.user.count({ where }),
  ]);

  return NextResponse.json({
    page,
    pageSize,
    total,
    totalPages: Math.ceil(total / pageSize),
    users,
  });
};
