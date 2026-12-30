// node --test src/lib/reader.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { byMonth, dayOfMonth, splitMonths, feedHTML, related, showContents, showContentsRail, tagLabel, tagsByCount } from "./reader.ts";

const post = (slug: string, published_at: string, tags: string[] = []) => ({ slug, published_at, tags });

test("posts group under their UTC month, the year shown only when it isn't this one", () => {
  const posts = [
    post("e", "2026-12-08T00:00:00Z"),
    post("d", "2026-12-02T00:00:00Z"),
    post("c", "2026-11-30T23:00:00Z"),
    post("b", "2025-12-31T00:00:00Z"),
    post("a", "2025-12-01T00:00:00Z"),
    post("z", "2024-07-01T00:00:00Z"),
  ];
  const now = new Date("2026-12-10T00:00:00Z");
  assert.deepEqual(
    byMonth(posts, now).map((m) => [m.key, m.label, m.posts.map((p) => p.slug)]),
    [
      ["2026-12", "Dec", ["e", "d"]],
      ["2026-11", "Nov", ["c"]],
      ["2025-12", "Dec 2025", ["b", "a"]],
      ["2024-07", "Jul 2024", ["z"]],
    ],
  );
  // The same December, a year on, gains its year.
  assert.equal(byMonth(posts, new Date("2027-01-02T00:00:00Z"))[0].label, "Dec 2026");
  assert.deepEqual(byMonth([]), []);
});

test("an admin's undated drafts get a month of their own", () => {
  const got = byMonth([{ published_at: null }, { published_at: null }, { published_at: "2026-05-01T00:00:00Z" }], new Date("2026-06-01T00:00:00Z"));
  assert.deepEqual(got.map((m) => [m.key, m.label, m.posts.length]), [["undated", "Undated", 2], ["2026-05", "May", 1]]);
});

test("the wide homepage splits the months into two even columns, never a month in two", () => {
  const m = (...n: number[]) => n.map((posts, i) => ({ key: String(i), posts: Array(posts).fill(0) }));
  const keys = ([a, b]: [{ key: string }[], { key: string }[]]) => [a.map((x) => x.key).join(""), b.map((x) => x.key).join("")];
  // The site in December 2026: ten months, 36 posts. Weights 5 8 8 2 | 12 2 2 3 2 2.
  assert.deepEqual(keys(splitMonths(m(4, 7, 7, 1, 11, 1, 1, 2, 1, 1))), ["0123", "456789"]);
  // A tie goes to the first column.
  assert.deepEqual(keys(splitMonths(m(1, 1))), ["0", "1"]);
  assert.deepEqual(keys(splitMonths(m(2, 1, 1))), ["0", "12"]);
  // One big month first: it stands alone rather than pull the next one up.
  assert.deepEqual(keys(splitMonths(m(9, 1, 1, 1))), ["0", "123"]);
  assert.deepEqual(keys(splitMonths(m(3))), ["0", ""]);
  assert.deepEqual(splitMonths([]), [[], []]);
});

test("the day of the month is two digits, in UTC", () => {
  assert.equal(dayOfMonth("2026-11-27T00:00:00Z"), "27");
  assert.equal(dayOfMonth("2026-10-01T00:00:00Z"), "01");
  assert.equal(dayOfMonth("2026-10-01T23:30:00Z"), "01");
});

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
