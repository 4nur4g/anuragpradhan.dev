import type { APIRoute } from "astro";
import { cacheAtEdge, PAGE } from "../../lib/cache";

// The bookshelf moved to the homepage; Writings' grouping is its Topics
// view, which is the homepage itself.
export const GET: APIRoute = () => {
  const headers = new Headers({ Location: "/" });
  cacheAtEdge(headers, PAGE);
  return new Response(null, { status: 301, headers });
};
