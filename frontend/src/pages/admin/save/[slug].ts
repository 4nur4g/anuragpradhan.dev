// The editor script's save: JSON in, the API's JSON answer out. Admin only
// (src/middleware.ts).
import type { APIRoute } from "astro";
import { savePost } from "../../../lib/api";
import { toSaveInput, type EditorValues } from "../../../lib/editor";

export const POST: APIRoute = async ({ params, request }) => {
  const fields = (await request.json().catch(() => null)) as EditorValues | null;
  if (!fields || typeof fields.markdown !== "string") return Response.json({ error: "Bad request." }, { status: 400 });
  const { status, body } = await savePost(params.slug ?? "", toSaveInput(fields));
  return Response.json(body, { status });
};
