// Caching is opt-in. A response is cached only if its route sets
// Cache-Control, normally through cacheAtEdge(); src/middleware.ts marks
// everything else `no-store`, and the Cloudflare cache rule
// (infra/alchemy.run.ts) bypasses the cache for any response without one.

/** Cache tags the publisher and deploys purge by (backend/cmd/publish). */
export type CacheTag = "html" | "preview";

export interface EdgeCache {
  /** Seconds Cloudflare keeps a copy. Purged early by tag on publish and deploy. */
  edge: number;
  /** Seconds a browser keeps a copy. Can't be purged, so keep it short. */
  browser: number;
  tag: CacheTag;
}

export const HOUR = 60 * 60;
export const DAY = 24 * HOUR;

/** Pages, RSS and the sitemap: anything a publish or deploy can change. */
export const PAGE: EdgeCache = { edge: HOUR, browser: 60, tag: "html" };

export function cacheAtEdge(headers: Headers, { edge, browser, tag }: EdgeCache): void {
  headers.set("Cache-Control", `public, max-age=${browser}`);
  // Read only by Cloudflare, which strips it (and Cache-Tag) before the
  // response reaches the browser. Not s-maxage: that would turn off
  // stale-while-revalidate at the edge.
  headers.set("Cloudflare-CDN-Cache-Control", `max-age=${edge}, stale-while-revalidate=600`);
  headers.set("Cache-Tag", tag);
}
