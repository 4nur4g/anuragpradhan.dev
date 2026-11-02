// The editor's preview tab. Admin only (src/middleware.ts).
import type { APIRoute } from "astro";
import { previewPost } from "../../lib/api";

export const POST: APIRoute = async ({ request }) => {
  const req = (await request.json().catch(() => null)) as { slug?: string; markdown?: string } | null;
  if (!req) return Response.json({ error: "Bad request." }, { status: 400 });
  const { status, body } = await previewPost(String(req.slug ?? ""), String(req.markdown ?? ""));
  return Response.json(body, { status });
};
