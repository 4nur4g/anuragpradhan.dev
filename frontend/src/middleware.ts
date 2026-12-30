// Responses are never cached unless their route sets Cache-Control, normally
// through cacheAtEdge() (src/lib/cache.ts). Files under public/ and /_astro/
// are served before middleware runs, with the adapter's own headers.
//
// Admin mode: a request with a valid session is marked in locals.admin, and
// whatever it gets back is private, even a page that opted into caching,
// since it shows drafts and edit controls. /admin, /login and the MCP
// server's sign-in (/oauth/) are private to everyone, as is anything asked
// for with ?print= (the resume's PDF printer), as are /draw-diagrams and /draw-excalidraw. Cloudflare doesn't cache requests that carry the session cookie
// either (infra/alchemy.run.ts), so this is the second of two guards.
//
// A copy that isn't production (NON_PRODUCTION, src/lib/noindex.ts) marks
// every response noindex on its way out. A copy behind Cloudflare Access
// (CF_ACCESS_TEAM_DOMAIN and CF_ACCESS_AUD, src/lib/access.ts) first refuses
// any request Access didn't sign, except /healthz, which Railway's health
// check calls directly. Files under public/ and /_astro/ never reach here.
import { defineMiddleware } from "astro:middleware";
import type { APIContext, MiddlewareNext } from "astro";
import { ADMIN_API_TOKEN, CF_ACCESS_AUD, CF_ACCESS_TEAM_DOMAIN, NON_PRODUCTION } from "astro:env/server";
import { ACCESS_HEADER, accessDenied, accessGate } from "./lib/access";
import { isAdmin } from "./lib/admin";
import { SESSION_COOKIE } from "./lib/auth";
import { markNoindex } from "./lib/noindex";
import { verifyPrintToken } from "./lib/print";

const isAdminPath = (path: string) => path === "/admin" || path.startsWith("/admin/");

const gate = accessGate(CF_ACCESS_TEAM_DOMAIN, CF_ACCESS_AUD);
if (gate.kind === "misconfigured") console.error(`access: ${gate.reason}; refusing every request but /healthz`);

export const onRequest = defineMiddleware(async (context, next) => {
  // The exact path only: /healthz/, //healthz and /%68ealthz are all gated.
  if (gate.kind !== "off" && context.url.pathname !== "/healthz") {
    if (!(await gate.allows(context.request.headers.get(ACCESS_HEADER)))) return accessDenied();
  }
  const response = await handle(context, next);
  return NON_PRODUCTION ? markNoindex(response) : response;
});

async function handle(context: APIContext, next: MiddlewareNext): Promise<Response> {
  const path = context.url.pathname;
  context.locals.admin = isAdmin(context.cookies.get(SESSION_COOKIE)?.value);
  // The resume's PDF printer asking for one version (lib/print.ts).
  const print = context.url.searchParams.get("print");
  if (print !== null) context.locals.printVersion = verifyPrintToken(print, ADMIN_API_TOKEN);

  // Not "unauthorized": to anyone else, these pages don't exist.
  if (isAdminPath(path) && !context.locals.admin) {
    return withHeaders(await context.rewrite("/404"), noStore, 404);
  }

  const response = await next();

  // A print request is never cached, valid token or not: it may show a
  // version readers no longer see.
  const private_ =
    context.locals.admin || print !== null || isAdminPath(path) || path === "/login" || path === "/logout" || path.startsWith("/oauth/") || path === "/draw-diagrams" || path === "/draw-excalidraw";
  // A page that opted in but then failed must not be kept anywhere.
  const failed = response.status >= 500;
  if (!private_ && response.headers.has("Cache-Control") && !failed) return response;

  return withHeaders(response, private_ ? privateOnly : noStore);
}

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
