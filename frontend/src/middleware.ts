// Responses are never cached unless their route sets Cache-Control, normally
// through cacheAtEdge() (src/lib/cache.ts). Files under public/ and /_astro/
// are served before middleware runs, with the adapter's own headers.
//
// Admin mode: a request with a valid session is marked in locals.admin, and
// whatever it gets back is private, even a page that opted into caching,
// since it shows drafts and edit controls. /admin, /login and the MCP
// server's sign-in (/oauth/) are private to everyone. Cloudflare doesn't cache requests that carry the session cookie
// either (infra/alchemy.run.ts), so this is the second of two guards.
import { defineMiddleware } from "astro:middleware";
import { isAdmin } from "./lib/admin";
import { SESSION_COOKIE } from "./lib/auth";

const isAdminPath = (path: string) => path === "/admin" || path.startsWith("/admin/");

export const onRequest = defineMiddleware(async (context, next) => {
  const path = context.url.pathname;
  context.locals.admin = isAdmin(context.cookies.get(SESSION_COOKIE)?.value);

  // Not "unauthorized": to anyone else, these pages don't exist.
  if (isAdminPath(path) && !context.locals.admin) {
    return withHeaders(await context.rewrite("/404"), noStore, 404);
  }

  const response = await next();

  const private_ =
    context.locals.admin || isAdminPath(path) || path === "/login" || path === "/logout" || path.startsWith("/oauth/");
  // A page that opted in but then failed must not be kept anywhere.
  const failed = response.status >= 500;
  if (!private_ && response.headers.has("Cache-Control") && !failed) return response;

  return withHeaders(response, private_ ? privateOnly : noStore);
});

function noStore(headers: Headers): void {
  headers.set("Cache-Control", "no-store");
  headers.delete("Cloudflare-CDN-Cache-Control");
  headers.delete("Cache-Tag");
}

function privateOnly(headers: Headers): void {
  noStore(headers);
  headers.set("Cache-Control", "private, no-store");
}

function withHeaders(response: Response, edit: (h: Headers) => void, status = response.status): Response {
  if (status === response.status) {
    try {
      edit(response.headers);
      return response;
    } catch {
      // Some responses (e.g. Response.redirect) have immutable headers.
    }
  }
  const headers = new Headers(response.headers);
  edit(headers);
  return new Response(response.body, { status, statusText: status === response.status ? response.statusText : "", headers });
}
