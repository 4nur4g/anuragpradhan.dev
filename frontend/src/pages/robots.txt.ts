import type { APIRoute } from "astro";
import { NON_PRODUCTION, SITE_URL } from "astro:env/server";
import { robotsTxt } from "../lib/noindex";

export const GET: APIRoute = () =>
  new Response(robotsTxt(SITE_URL, NON_PRODUCTION), {
    headers: { "Content-Type": "text/plain; charset=utf-8" },
  });
