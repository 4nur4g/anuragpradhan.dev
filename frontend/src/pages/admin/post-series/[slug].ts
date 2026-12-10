// The editor drawer's series: puts the post into a series, moves it, or
// takes it out (PUT /admin/api/posts/:slug/series). Admin only
// (src/middleware.ts).
//
// The editor's script posts JSON {series, part?, revision} and gets the
// API's answer back, with every series' new revision in `options`. Without
// JavaScript the drawer's form posts here instead (series_to, series_part
// and the revisions the page showed), and is sent back to the editor.
import type { APIRoute } from "astro";
import { adminListSeries, setPostSeries } from "../../../lib/api";
import { seriesOptions } from "../../../lib/editor";

export const POST: APIRoute = async ({ params, request, redirect }) => {
  const slug = params.slug ?? "";
  if (request.headers.get("content-type")?.includes("application/json")) {
    const body = (await request.json().catch(() => null)) as { series?: unknown; part?: unknown; revision?: unknown } | null;
    const series = body?.series;
    if (!body || typeof body.revision !== "number" || !(series === null || typeof series === "string")) {
      return Response.json({ error: "Bad request." }, { status: 400 });
    }
    const part = typeof body.part === "number" && body.part > 0 ? body.part : undefined;
    const out = await setPostSeries(slug, series || null, body.revision, part);
    const options = seriesOptions(await adminListSeries());
    return Response.json({ ...out.body, options }, { status: out.status });
  }

  const form = await request.formData();
  const to = String(form.get("series_to") ?? "");
  const part = Number(form.get("series_part")) || undefined;
  const revision = Number(form.get(to ? `series_rev.${to}` : "series_from_rev")) || 0;
  const out = await setPostSeries(slug, to || null, revision, part);
  const place = out.body.series;
  const q = new URLSearchParams(
    out.status !== 200
      ? { warning: `Series not changed: ${out.body.error ?? `the API answered ${out.status}`}` }
      : { series: place ? `In ${place.title} as part ${place.part} of ${place.of}.` : "Taken out of its series." },
  );
  return redirect(`/admin/edit/${encodeURIComponent(slug)}?${q}`, 303);
};
