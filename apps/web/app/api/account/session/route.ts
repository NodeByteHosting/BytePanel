import { requireUser } from "@/lib/session";

export const GET = async () => {
  await requireUser();
  return new Response(null, {
    headers: { "cache-control": "no-store" },
    status: 204,
  });
};
