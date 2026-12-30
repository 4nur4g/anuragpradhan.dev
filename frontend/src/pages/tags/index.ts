import type { APIRoute } from "astro";
import { cacheAtEdge, PAGE } from "../../lib/cache";

// Topics were at /tags; the query comes along.
export const GET: APIRoute = ({ url }) => {
  const headers = new Headers({ Location: `/topics${url.search}` });
  cacheAtEdge(headers, PAGE);
  return new Response(null, { status: 301, headers });
};
