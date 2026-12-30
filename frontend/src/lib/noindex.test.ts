// node --test src/lib/noindex.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { markNoindex, NOINDEX, robotsTxt } from "./noindex.ts";

test("production's robots.txt is unchanged", () => {
  assert.equal(
    robotsTxt("https://anuragpradhan.dev", false),
    "User-agent: *\nAllow: /\n\nSitemap: https://anuragpradhan.dev/sitemap.xml\n",
  );
});

test("a non-production copy disallows everything and names no sitemap", () => {
  const body = robotsTxt("https://beta.anuragpradhan.dev", true);
  assert.equal(body, "User-agent: *\nDisallow: /\n");
  assert.doesNotMatch(body, /Allow: \/\n|Sitemap/);
});

test("markNoindex sets the header and keeps the response", () => {
  const res = new Response("hi", { status: 404, headers: { "Cache-Control": "no-store" } });
  const out = markNoindex(res);
  assert.equal(out, res);
  assert.equal(out.headers.get("X-Robots-Tag"), NOINDEX);
  assert.equal(out.headers.get("Cache-Control"), "no-store");
  assert.equal(out.status, 404);
});

test("markNoindex copies a response whose headers can't change", async () => {
  const res = Response.redirect("https://beta.anuragpradhan.dev/resume", 301);
  assert.throws(() => res.headers.set("x", "y"), "redirects have immutable headers");
  const out = markNoindex(res);
  assert.equal(out.status, 301);
  assert.equal(out.headers.get("Location"), "https://beta.anuragpradhan.dev/resume");
  assert.equal(out.headers.get("X-Robots-Tag"), "noindex, nofollow");
});

test("markNoindex keeps the body", async () => {
  const out = markNoindex(new Response("body text"));
  assert.equal(await out.text(), "body text");
});
