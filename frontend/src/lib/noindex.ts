// A copy of the site that isn't production, such as the private beta at
// beta.anuragpradhan.dev (infra/README.md, "Beta"), runs with
// NON_PRODUCTION=true. Search engines are then asked to leave it alone:
// robots.txt shuts every crawler out, and every response the middleware
// handles says noindex. Unset, nothing here changes a byte.

export const NOINDEX = "noindex, nofollow";

/** robots.txt: production's, or one that disallows everything. */
export function robotsTxt(siteUrl: string, nonProduction: boolean): string {
  if (nonProduction) return "User-agent: *\nDisallow: /\n";
  return `User-agent: *\nAllow: /\n\nSitemap: ${new URL("/sitemap.xml", siteUrl).href}\n`;
}

/** The response, marked noindex. Copies it when its headers are immutable. */
export function markNoindex(response: Response): Response {
  try {
    response.headers.set("X-Robots-Tag", NOINDEX);
    return response;
  } catch {
    // Some responses (e.g. Response.redirect) have immutable headers.
    const headers = new Headers(response.headers);
    headers.set("X-Robots-Tag", NOINDEX);
    return new Response(response.body, { status: response.status, statusText: response.statusText, headers });
  }
}
