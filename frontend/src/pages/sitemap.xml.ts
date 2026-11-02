import type { APIRoute } from "astro";
import { SITE_URL } from "astro:env/server";
import { isoDate, listPosts } from "../lib/api";
import { cacheAtEdge, PAGE } from "../lib/cache";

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
    url("/about"),
    url("/resume"),
    ...posts.map((p) => url(`/blog/${p.slug}`, isoDate(p.updated_at))),
    `</urlset>`,
  ].join("\n");

  const headers = new Headers({ "Content-Type": "application/xml; charset=utf-8" });
  cacheAtEdge(headers, { ...PAGE, browser: 600 });
  return new Response(body, { headers });
};
