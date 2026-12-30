// node --test src/lib/shelf-views.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { BOOK_GAP, buildShelf, COVER_W, SHELF_W, type Shelf } from "./bookshelf.ts";
import { arrange, STANDALONE, viewOf, VIEWS, type View } from "./shelf-views.ts";

const post = (slug: string, tags: string[], day: number, reading_time = 5) => ({
  slug, title: slug, tags, reading_time, published_at: `2026-01-${String(day).padStart(2, "0")}T00:00:00Z`,
});
const draft = (slug: string, tags: string[]) => ({ slug, title: slug, tags, reading_time: 3, published_at: null, status: "draft" as const });

// Ten posts: a series of three (one of them also listed in a second series),
// a series of two, and five on their own across two topics.
const posts = [
  post("s1", ["ai"], 1), post("s2", ["ai"], 3), post("s3", ["ops"], 5),
  post("t1", ["ops"], 2), post("t2", ["ops"], 4),
  post("a", ["ai"], 6), post("b", ["ai"], 7), post("c", ["ops"], 8), post("d", ["video", "ai"], 9), post("e", ["ops"], 10),
];
const tags = [{ slug: "ai", label: "AI agents" }, { slug: "ops", label: "Operations" }, { slug: "video", label: "Video" }];
const series = [
  { slug: "first", title: "The first series", posts: [{ slug: "s1" }, { slug: "s2" }, { slug: "s3" }] },
  { slug: "second", title: "Two parts", posts: [{ slug: "t1" }, { slug: "s2" }, { slug: "t2" }] },
];
const shelf = buildShelf(posts, tags);
const run = (view: View, list: typeof posts | (typeof posts[number] | ReturnType<typeof draft>)[] = posts, s = series) =>
  arrange(view, { shelf, posts: list, series: s, tags });
const slugs = (sh: Shelf) => sh.groups.map((g) => g.books.map((b) => b.post.slug));
// The shelf's width with `open` open (by default the widest case), from its
// parts; never more than the column, whichever book is open.
const width = (sh: Shelf, open?: string) => {
  const books = sh.groups.flatMap((g) => g.books);
  const at = (slug: string) => COVER_W + sh.trailing + sh.groups.reduce((n, g) => n + g.gap, 0) + books.reduce((n, b) => n + b.width + BOOK_GAP, 0) - books.find((b) => b.post.slug === slug)!.width;
  return open ? at(open) : Math.max(...books.map((b) => at(b.post.slug)));
};

test("?by= picks a view; anything else is Topics", () => {
  assert.equal(viewOf("series"), "series");
  assert.equal(viewOf("recent"), "recent");
  for (const v of [null, undefined, "", "all", "SERIES", "topics", "latest"]) assert.equal(viewOf(v), "topics");
  assert.deepEqual(VIEWS.map((v) => [v.label, v.href]), [["Topics", "/"], ["Series", "/?by=series"], ["Most Recent", "/?by=recent"]]);
});

test("the view's first book is open, and the shelf is never wider than the column", () => {
  for (const v of VIEWS) {
    const { shelf: sh, list, open } = run(v.view);
    assert.equal(open, sh.groups[0].books[0].post.slug, v.view);
    assert.equal(open, list[0].posts[0].slug, `${v.view}: the list starts where the shelf does`);
    assert.ok(width(sh, open!) <= SHELF_W + 0.5, `${v.view}: ${width(sh, open!)}`);
    assert.ok(Math.abs(width(sh) - SHELF_W) < 1, `${v.view}: ${width(sh)}`);
  }
  assert.equal(run("recent").open, "e", "Most Recent opens the newest");
  assert.equal(run("series").open, "s1");
});

test("Most Recent: every post newest first, one group with no name", () => {
  const { shelf: sh, list } = run("recent");
  assert.deepEqual(list.map((g) => g.label), [""]);
  assert.deepEqual(list[0].posts.map((p) => p.slug), ["e", "d", "c", "b", "a", "s3", "t2", "s2", "t1", "s1"]);
  assert.deepEqual(slugs(sh), [list[0].posts.map((p) => p.slug)]);
  assert.equal(sh.groups[0].labelWidth, 0);
});

test("Series: series in homepage order, parts in part order, then Standalone by topic", () => {
  const { shelf: sh, list } = run("series");
  assert.deepEqual(list.map((g) => g.label), ["The first series", "Two parts", STANDALONE]);
  assert.deepEqual(list[0].posts.map((p) => p.slug), ["s1", "s2", "s3"]);
  // s2 is in both series; it stays in the first.
  assert.deepEqual(list[1].posts.map((p) => p.slug), ["t1", "t2"]);
  const standalone = list[2];
  assert.deepEqual(standalone.topics!.map((t) => [t.label, t.posts.map((p) => p.slug)]), [["AI agents", ["d", "b", "a"]], ["Operations", ["e", "c"]]]);
  assert.deepEqual(standalone.posts.map((p) => p.slug), ["d", "b", "a", "e", "c"]);
  assert.deepEqual(slugs(sh), list.map((g) => g.posts.map((p) => p.slug)));
  // Every post in exactly one place.
  const all = list.flatMap((g) => g.posts.map((p) => p.slug));
  assert.equal(all.length, posts.length);
  assert.equal(new Set(all).size, posts.length);
});

test("Series with no series is Standalone alone", () => {
  const { list } = run("series", posts, []);
  assert.deepEqual(list.map((g) => g.label), [STANDALONE]);
  assert.equal(list[0].posts.length, posts.length);
});

test("Topics: exactly buildShelf's groups and order", () => {
  const { shelf: sh, list } = run("topics");
  assert.deepEqual(list.map((g) => g.label), shelf.groups.map((g) => g.label));
  assert.deepEqual(slugs(sh), slugs(shelf));
  assert.deepEqual(list.map((g) => g.posts.map((p) => p.slug)), slugs(shelf));
});

test("a book keeps its colour, height and drawing in every view, and every view fills the column", () => {
  const look = (sh: Shelf) => new Map(sh.groups.flatMap((g) => g.books.map((b) => [b.post.slug, [b.paper, b.height, b.drawing].join()])));
  const base = look(shelf);
  for (const v of VIEWS) {
    const { shelf: sh } = run(v.view);
    assert.deepEqual(look(sh), base, v.view);
    assert.ok(Math.abs(width(sh) - SHELF_W) < 1, `${v.view}: ${width(sh)}`);
    // Thicker for longer, in every view.
    const books = sh.groups.flatMap((g) => g.books);
    assert.ok(books.every((b) => b.width > 0));
  }
});

test("an admin's drafts are in the list, never on the shelf", () => {
  const list = [draft("new-ai", ["ai"]), draft("untagged", []), ...posts];
  for (const v of VIEWS) {
    const { shelf: sh, list: groups } = run(v.view, list);
    const listed = groups.flatMap((g) => g.posts.map((p) => p.slug));
    assert.ok(listed.includes("new-ai") && listed.includes("untagged"), v.view);
    assert.equal(new Set(listed).size, list.length, v.view);
    assert.ok(!sh.groups.flatMap((g) => g.books).some((b) => b.post.slug.startsWith("new") || b.post.slug === "untagged"), v.view);
  }
  // Undated drafts lead Most Recent, as they led the archive.
  assert.deepEqual(run("recent", list).list[0].posts.slice(0, 2).map((p) => p.slug), ["untagged", "new-ai"]);
  // In Topics a draft goes under its tag's topic; one with no tag under Notes.
  const topics = run("topics", list).list;
  assert.ok(topics.find((g) => g.slug === "ai")!.posts.some((p) => p.slug === "new-ai"));
  assert.equal(topics.at(-1)!.label, "Notes");
});

test("an empty site has nothing to arrange", () => {
  const empty = buildShelf([], []);
  for (const v of VIEWS) {
    const { shelf: sh, list } = arrange(v.view, { shelf: empty, posts: [], series: [], tags: [] });
    assert.deepEqual([sh.groups, list], [[], []]);
  }
});

test("one post stands alone in every view", () => {
  const one = [post("only", ["ai"], 1)];
  for (const v of VIEWS) {
    const { shelf: sh, list } = arrange(v.view, { shelf: buildShelf(one, tags), posts: one, series: [], tags });
    assert.deepEqual(slugs(sh), [["only"]]);
    assert.equal(list.flatMap((g) => g.posts).length, 1);
  }
});

test("80 posts scroll sideways in every view rather than squeeze", () => {
  const many = Array.from({ length: 80 }, (_, i) => post(`p${String(i).padStart(2, "0")}`, [["ai", "ops", "video"][i % 3]], (i % 28) + 1));
  const big = buildShelf(many, tags);
  for (const v of VIEWS) {
    const { shelf: sh } = arrange(v.view, { shelf: big, posts: many, series: [], tags });
    assert.ok(sh.width > SHELF_W, `${v.view}: ${sh.width}`);
  }
});
