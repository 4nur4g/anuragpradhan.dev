// The editor's image uploads. Admin only (src/middleware.ts); the API checks
// the size, type and contents.
import type { APIRoute } from "astro";
import { uploadImage } from "../../../lib/api";

export const POST: APIRoute = async ({ params, request }) => {
  const file = (await request.formData().catch(() => null))?.get("file");
  if (!(file instanceof File)) return Response.json({ error: "No image in the upload." }, { status: 400 });
  const { status, body } = await uploadImage(params.slug ?? "", file);
  return Response.json(body, { status });
};
