// POST only. A link would do, except that every link is prefetched on hover:
// pointing at "Log out" would log you out.
import type { APIRoute } from "astro";
import { logoutCookie } from "../lib/admin";

export const POST: APIRoute = () =>
  new Response(null, {
    status: 303,
    headers: { Location: "/", "Set-Cookie": logoutCookie(), "Clear-Site-Data": '"cache"' },
  });
