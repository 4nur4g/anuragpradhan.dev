// The resume as a PDF: the newest version printed when it was published
// (backend/internal/resume/print.go), relayed from the API, which keeps it
// in the bucket. Cached at the edge like a page; publishing and each print
// purge it.
//
// Until the API has printed one (the first deploy, or an environment with
// no printer), this sends readers to public/resume-fallback.pdf: the last
// PDF printed by hand, of the resume migration 0006 seeded.
import type { APIRoute } from "astro";
import { getResumePDF } from "../lib/api";
import { cacheAtEdge, PAGE } from "../lib/cache";

export const GET: APIRoute = async ({ redirect }) => {
  // An API that can't answer is treated like one with no PDF yet: an older
  // PDF beats an error page.
  const pdf = await getResumePDF().catch((err) => (console.error("resume.pdf:", err), undefined));
  // Temporary, and uncached (src/middleware.ts): the real one takes over
  // as soon as it exists.
  if (!pdf) return redirect("/resume-fallback.pdf", 302);
  const headers = new Headers({ "Content-Type": "application/pdf" });
  const length = pdf.headers.get("Content-Length");
  if (length) headers.set("Content-Length", length);
  cacheAtEdge(headers, PAGE);
  return new Response(pdf.body, { headers });
};
