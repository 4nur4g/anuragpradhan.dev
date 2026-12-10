import rss from "@astrojs/rss";
import type { APIRoute } from "astro";
import { SITE_URL } from "astro:env/server";
import { listPosts } from "../lib/api";
import { cacheAtEdge, PAGE } from "../lib/cache";

export const GET: APIRoute = async () => {
  const posts = await listPosts();
  const response = await rss({
    title: "Anurag Pradhan",
    description: "Real-time editors, AI agents, and the problems that were harder than they looked.",
    // Match the canonical URLs (no trailing slash), or readers see duplicates.
    trailingSlash: false,
    site: SITE_URL,
    items: posts.map((post) => ({
      title: post.title,
      description: post.description,
      link: `/blog/${post.slug}`,
      pubDate: new Date(post.published_at),
      categories: post.tags,
    })),
  });
  cacheAtEdge(response.headers, { ...PAGE, browser: 600 });
  return response;
};
