import type { APIRoute } from "astro";
import { cacheAtEdge, PAGE } from "../../lib/cache";

// The bookshelf moved to the homepage; Writings' grouping is its Topics view.
export const GET: APIRoute = () => {
  const headers = new Headers({ Location: "/?by=topics" });
  cacheAtEdge(headers, PAGE);
  return new Response(null, { status: 301, headers });
};
