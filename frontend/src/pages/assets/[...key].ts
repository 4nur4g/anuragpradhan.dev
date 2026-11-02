// Serves post images from the site's own origin by fetching them from the
// API server-side. Browsers never talk to the API directly: on Railway it's
// private, and locally it may not be reachable from wherever the page is
// viewed. Production pages link the CDN instead; this is the fallback.
import type { APIRoute } from "astro";
import { API_URL } from "astro:env/server";

export const GET: APIRoute = async ({ params }) => {
  const key = params.key ?? "";
  if (!key.startsWith("images/") || key.includes("..")) {
    return new Response(null, { status: 404 });
  }

  const upstream = await fetch(new URL(`/assets/${key}`, API_URL), {
    signal: AbortSignal.timeout(10_000),
  });
  if (!upstream.ok) {
    return new Response(null, { status: upstream.status === 404 ? 404 : 502 });
  }

  return new Response(upstream.body, {
    headers: {
      "Content-Type": upstream.headers.get("content-type") ?? "application/octet-stream",
      // Image names carry a content hash, so a URL's bytes never change.
      "Cache-Control": "public, max-age=31536000, immutable",
      // Served from the site's own origin: an SVG opened on its own must not
      // run scripts here, where the admin session lives.
      "Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'; sandbox",
      "X-Content-Type-Options": "nosniff",
    },
  });
};
