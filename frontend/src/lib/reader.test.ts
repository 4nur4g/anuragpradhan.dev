// node --test src/lib/reader.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { skyFor } from "./skies.ts";
import { feedHTML, related, seriesCovers, seriesSky, showContents, showContentsRail, tagLabel, tagsByCount } from "./reader.ts";

const post = (slug: string, published_at: string, tags: string[] = []) => ({ slug, published_at, tags });

test("related posts share the most tags, newest first among equals", () => {
  const posts = [
    post("new-one-tag", "2026-11-05", ["go"]),
    post("series-part", "2026-11-04", ["go", "infra", "db"]),
    post("current", "2026-11-03", ["go", "infra", "db"]),
    post("two-tags", "2026-11-02", ["infra", "db"]),
    post("old-one-tag", "2026-11-01", ["db"]),
    post("no-tags", "2026-10-31"),
  ];
  const got = related(posts[2], posts, ["series-part"]).map((p) => p.slug);
  assert.deepEqual(got, ["two-tags", "new-one-tag", "old-one-tag"]);
});

test("related falls back to the newest posts when few share a tag", () => {
  const posts = [
    post("newest", "2026-11-05", ["css"]),
    post("current", "2026-11-04", ["go"]),
    post("middle", "2026-11-03"),
    post("shares", "2026-11-02", ["go"]),
    post("oldest", "2026-11-01"),
  ];
  assert.deepEqual(related(posts[1], posts).map((p) => p.slug), ["shares", "newest", "middle"]);
  // Never the post itself, even with only a couple of others.
  assert.deepEqual(related(posts[1], posts.slice(0, 2)).map((p) => p.slug), ["newest"]);
});

test("tags by count, then label; labels fall back to the slug", () => {
  const tags = [
    { slug: "go", label: "Go", description: "", count: 3 },
    { slug: "ai", label: "AI agents", description: "", count: 7 },
    { slug: "css", label: "CSS", description: "", count: 3 },
  ];
  assert.deepEqual(tagsByCount(tags).map((t) => t.slug), ["ai", "css", "go"]);
  assert.equal(tagLabel(tags, "ai"), "AI agents");
  assert.equal(tagLabel(tags, "unlisted"), "unlisted");
});

const headings = (n: number) => Array.from({ length: n }, (_, i) => ({ level: 2 as const, id: `h${i}`, text: `H${i}` }));

test("the contents box only for long posts with enough sections", () => {
  const h = headings;
  assert.equal(showContents({ words: 1200, headings: h(4) }), true);
  assert.equal(showContents({ words: 1199, headings: h(8) }), false);
  assert.equal(showContents({ words: 5000, headings: h(3) }), false);
  assert.equal(showContents({}), false);
});

test("the contents rail for any post with three sections or more", () => {
  const h = headings;
  // Short posts the box leaves out: the-backend-was-two-percent (511
  // words, 4 headings), why-ai-code-tools-fail (1192 words, 8).
  assert.equal(showContentsRail({ words: 511, headings: h(4) }), true);
  assert.equal(showContentsRail({ words: 1192, headings: h(8) }), true);
  assert.equal(showContentsRail({ words: 300, headings: h(3) }), true);
  assert.equal(showContentsRail({ words: 5000, headings: h(2) }), false);
  assert.equal(showContentsRail({ headings: h(3) }), true);
  assert.equal(showContentsRail({}), false);
  // Every post with a box has a rail.
  for (const [words, n] of [[1200, 4], [3000, 12], [1199, 8], [100, 1]] as const) {
    if (showContents({ words, headings: h(n) })) assert.equal(showContentsRail({ words, headings: h(n) }), true);
  }
});

test("feed HTML has absolute links and images, and no anchors", () => {
  const page = "https://anuragpradhan.dev/blog/my-post";
  const html = [
    `<h2 id="part">Part<a class="anchor" href="#part" aria-label="Link to this section">#</a></h2>`,
    `<p><a href="/blog/other">other</a> <a href="#part">up</a> <a href="https://x.dev/a?b=1&amp;c=2">x</a> <a href="mailto:a@b.c">m</a></p>`,
    `<p><img src="/assets/images/my-post/d.1234abcd.png?w=10&amp;h=20" alt=""> <img src="https://cdn.example/images/a.png" alt=""></p>`,
  ].join("\n");
  const out = feedHTML(html, page);
  assert.ok(!out.includes(`class="anchor"`), out);
  assert.ok(out.includes(`<h2 id="part">Part</h2>`), out);
  assert.ok(out.includes(`href="https://anuragpradhan.dev/blog/other"`), out);
  assert.ok(out.includes(`href="https://anuragpradhan.dev/blog/my-post#part"`), out);
  assert.ok(out.includes(`href="https://x.dev/a?b=1&amp;c=2"`), out);
  assert.ok(out.includes(`href="mailto:a@b.c"`), out);
  assert.ok(out.includes(`src="https://anuragpradhan.dev/assets/images/my-post/d.1234abcd.png?w=10&amp;h=20"`), out);
  assert.ok(out.includes(`src="https://cdn.example/images/a.png"`), out);
});

test("feed HTML keeps only the light drawing of a diagram", () => {
  const svg = (t: string) => `<svg><foreignObject><div><span>${t}</span></div></foreignObject></svg>`;
  const fig = (cap: string) =>
    `<figure class="diagram"><div class="diagram-scroll"><div class="diagram-light">${svg("L")}</div><div class="diagram-dark">${svg("D")}</div></div>${cap}</figure>`;
  for (const cap of ["", "<figcaption>Flow</figcaption>"]) {
    const out = feedHTML(fig(cap) + "\n<p>after</p>", "https://a.dev/blog/p");
    assert.equal(out, `<figure class="diagram"><div class="diagram-scroll"><div class="diagram-light">${svg("L")}</div></div>${cap}</figure>\n<p>after</p>`);
  }
});

test("series keep the owner's order, whatever their parts, and their gradients follow it", () => {
  const series = [
    { slug: "patch-engine", count: 2 }, { slug: "the-cutover", count: 5 }, { slug: "director", count: 1 },
    { slug: "agent-code-tool", count: 4 }, { slug: "screen-recordings", count: 3 }, { slug: "sixth", count: 6 },
  ].map((s) => ({ ...s, title: s.slug, description: "" }));
  assert.deepEqual(seriesCovers(series).map((c) => c.href), series.map((s) => `/series/${s.slug}`));
  series.forEach((s, i) => assert.equal(seriesSky(series, s.slug), skyFor(i), s.slug));
  assert.equal(seriesSky(series, "gone"), skyFor(0));
  assert.equal(seriesCovers(series)[2].count, "1 part");
});
