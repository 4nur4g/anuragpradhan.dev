import type { APIRoute } from "astro";
import { SITE_URL } from "astro:env/server";
import { isoDate, listPosts } from "../lib/api";

// Hand-written rather than @astrojs/sitemap, which only sees static routes
// and would miss every post on a server-rendered site.
export const GET: APIRoute = async () => {
  const posts = await listPosts();
  const url = (path: string, lastmod?: string) =>
    `  <url><loc>${new URL(path, SITE_URL).href}</loc>${lastmod ? `<lastmod>${lastmod}</lastmod>` : ""}</url>`;

  const body = [
    `<?xml version="1.0" encoding="UTF-8"?>`,
    `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`,
    url("/"),
    url("/journey"),
    url("/resume"),
    ...posts.map((p) => url(`/blog/${p.slug}`, isoDate(p.updated_at))),
    `</urlset>`,
  ].join("\n");

  return new Response(body, {
    headers: { "Content-Type": "application/xml; charset=utf-8", "Cache-Control": "public, max-age=600" },
  });
};
