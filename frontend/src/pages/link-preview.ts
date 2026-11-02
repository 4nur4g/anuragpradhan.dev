// GET /link-preview?url=https://… → { url, site, title, description }, or 204
// when there's nothing to show. Used by the hover preview for external links;
// links within the site are previewed from the page itself, in the browser.
import type { APIRoute } from "astro";
import { cacheAtEdge, DAY, HOUR } from "../lib/cache";
import { fetchPreview, type Preview } from "../lib/link-preview";

// Recent answers, so hovering the same link twice costs one fetch. Failures
// are cached too, so a slow site isn't retried on every hover.
const cache = new Map<string, { at: number; preview?: Preview }>();
const CACHE_MAX = 500;
const CACHE_MS = 6 * 60 * 60 * 1000;

// A ceiling on outbound fetches at once; past it, the preview just falls back.
let inFlight = 0;
const MAX_IN_FLIGHT = 8;

function respond(preview: Preview | undefined): Response {
  const headers = new Headers({ "x-robots-tag": "noindex" });
  // A miss may be a site that was briefly down, so it's shared for less time.
  cacheAtEdge(headers, { edge: preview ? DAY : HOUR, browser: DAY, tag: "preview" });
  if (!preview) return new Response(null, { status: 204, headers });
  headers.set("content-type", "application/json");
  return new Response(JSON.stringify(preview), { headers });
}

export const GET: APIRoute = async ({ url }) => {
  const target = url.searchParams.get("url") ?? "";
  if (!target || target.length > 2048) return new Response(null, { status: 400 });

  const hit = cache.get(target);
  if (hit && Date.now() - hit.at < CACHE_MS) return respond(hit.preview);

  if (inFlight >= MAX_IN_FLIGHT) return new Response(null, { status: 503, headers: { "retry-after": "5" } });
  inFlight++;
  let preview: Preview | undefined;
  try {
    preview = await fetchPreview(target);
  } catch {
    preview = undefined;
  } finally {
    inFlight--;
  }

  if (cache.size >= CACHE_MAX) cache.delete(cache.keys().next().value!);
  cache.set(target, { at: Date.now(), preview });
  return respond(preview);
};
