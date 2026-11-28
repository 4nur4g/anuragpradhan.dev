// The editor's mermaid drawings (src/lib/diagram.ts). Admin only
// (src/middleware.ts); the API checks every drawing before storing it.
import type { APIRoute } from "astro";
import { missingDiagrams, putDiagram } from "../../../lib/api";

const read = (request: Request) => request.json().catch(() => null) as Promise<Record<string, unknown> | null>;

/** Which of the markdown's diagrams have no drawing yet. */
export const POST: APIRoute = async ({ params, request }) => {
  const req = await read(request);
  if (!req) return Response.json({ error: "Bad request." }, { status: 400 });
  const { status, body } = await missingDiagrams(params.slug ?? "", String(req.markdown ?? ""));
  return Response.json(body, { status });
};

/** Stores one diagram, drawn light and dark. */
export const PUT: APIRoute = async ({ params, request }) => {
  const req = await read(request);
  if (!req) return Response.json({ error: "Bad request." }, { status: 400 });
  const { status, body } = await putDiagram(params.slug ?? "", {
    source: String(req.source ?? ""),
    light: String(req.light ?? ""),
    dark: String(req.dark ?? ""),
  });
  return Response.json(body, { status });
};
