// The resume editor's writes: JSON in, the API's JSON answer out. Admin only
// (src/middleware.ts).
//   POST /admin/resume/save      {resume, revision}
//   POST /admin/resume/publish   {revision}
//   POST /admin/resume/restore   {version, revision}
//   POST /admin/resume/pdf       {version}   print it to PDF again
import type { APIRoute } from "astro";
import { printResume, publishResume, restoreResume, saveResumeDraft, type ResumeResult } from "../../../lib/api";

export const POST: APIRoute = async ({ params, request }) => {
  const body = (await request.json().catch(() => null)) as Record<string, unknown> | null;
  if (params.action === "pdf") {
    if (typeof body?.version !== "number") return Response.json({ error: "Bad request." }, { status: 400 });
    const out = await printResume(body.version);
    return Response.json(out.body, { status: out.status });
  }
  const revision = body?.revision;
  if (!body || typeof revision !== "number") return Response.json({ error: "Bad request." }, { status: 400 });

  let out: ResumeResult;
  switch (params.action) {
    case "save":
      out = await saveResumeDraft(body.resume, revision);
      break;
    case "publish":
      out = await publishResume(revision);
      break;
    case "restore":
      if (typeof body.version !== "number") return Response.json({ error: "Bad request." }, { status: 400 });
      out = await restoreResume(body.version, revision);
      break;
    default:
      return new Response(null, { status: 404 });
  }
  return Response.json(out.body, { status: out.status });
};
