import type { APIRoute } from "astro";

// Railway's health check. Doesn't touch the API, so a slow API never fails it.
export const GET: APIRoute = () =>
  new Response("ok\n", {
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
  });
