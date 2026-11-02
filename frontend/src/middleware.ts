// Responses are never cached unless their route sets Cache-Control, normally
// through cacheAtEdge() (src/lib/cache.ts). Files under public/ and /_astro/
// are served before middleware runs, with the adapter's own headers.
import { defineMiddleware } from "astro:middleware";

export const onRequest = defineMiddleware(async (_context, next) => {
  const response = await next();

  // A page that opted in but then failed must not be kept anywhere.
  const failed = response.status >= 500;
  if (response.headers.has("Cache-Control") && !failed) return response;

  try {
    stripCaching(response.headers);
    return response;
  } catch {
    // Some responses (e.g. Response.redirect) have immutable headers.
    const headers = new Headers(response.headers);
    stripCaching(headers);
    return new Response(response.body, { status: response.status, statusText: response.statusText, headers });
  }
});

function stripCaching(headers: Headers): void {
  headers.set("Cache-Control", "no-store");
  headers.delete("Cloudflare-CDN-Cache-Control");
  headers.delete("Cache-Tag");
}
