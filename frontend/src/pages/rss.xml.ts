import rss from "@astrojs/rss";
import type { APIRoute } from "astro";
import { SITE_URL } from "astro:env/server";
import { getPost, listPosts, listTags } from "../lib/api";
import { cacheAtEdge, PAGE } from "../lib/cache";
import { feedHTML, tagLabel } from "../lib/reader";

// Full text, so a post reads in the feed reader. The API keeps every post's
// rendered HTML in memory and the edge keeps this response for an hour, so
// fetching each post here is cheap.
export const GET: APIRoute = async () => {
  const [posts, tags] = await Promise.all([listPosts(), listTags()]);
  const bodies = await Promise.all(posts.map((p) => getPost(p.slug)));
  const response = await rss({
    title: "Anurag Pradhan",
    description: "Real-time editors, AI agents, and the problems that were harder than they looked.",
    // Match the canonical URLs (no trailing slash), or readers see duplicates.
    trailingSlash: false,
    site: SITE_URL,
    items: posts.map((post, i) => {
      const link = `/blog/${post.slug}`;
      const html = bodies[i]?.content_html;
      return {
        title: post.title,
        description: post.description,
        link,
        pubDate: new Date(post.published_at),
        categories: post.tags.map((t) => tagLabel(tags, t)),
        // content:encoded. A post that has gone since the list was read
        // just has its description.
        content: html ? feedHTML(html, new URL(link, SITE_URL).href) : undefined,
      };
    }),
  });
  cacheAtEdge(response.headers, { ...PAGE, browser: 600 });
  return response;
};
