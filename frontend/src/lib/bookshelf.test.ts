// node --test src/lib/bookshelf.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { artBox, apart, BOOK_GAP, buildShelf, CLOTHS, COVER_W, DRAWINGS, GROUP_GAP, INK, SHELF_W, shelve } from "./bookshelf.ts";

const post = (slug: string, tags: string[], day = 1, reading_time = 5) => ({
  slug, title: slug, tags, reading_time, published_at: `2026-01-${String(day).padStart(2, "0")}T00:00:00Z`,
});

test("a post alone under its first tag joins another of its topics", () => {
  const shelves = shelve([post("a", ["ai"]), post("b", ["ai"]), post("c", ["logs", "ai"]), post("d", ["video"])]);
  assert.deepEqual([...shelves].map(([t, p]) => [t, p.map((x) => x.slug)]), [["ai", ["a", "b", "c"]], ["video", ["d"]]]);
});

test("every post is on the shelf once, and the shelf fills the column", () => {
  const posts = Array.from({ length: 30 }, (_, i) => post(`p${i}`, [["x", "y", "z"][i % 3]], i + 1, 3 + (i % 9)));
  const shelf = buildShelf(posts, []);
  const books = shelf.groups.flatMap((g) => g.books);
  assert.equal(new Set(books.map((b) => b.post.slug)).size, 30);
  const used = books.reduce((n, b) => n + b.width + BOOK_GAP, 0) + COVER_W + 2 * GROUP_GAP
    - books.reduce((n, b) => n + b.width, 0) / books.length; // the open one hides its spine
  assert.ok(Math.abs(used - SHELF_W) < 1, `${used}`);
});

test("a longer post is a thicker book", () => {
  const [g] = buildShelf([post("a", ["x"], 1, 3), post("b", ["x"], 2, 12)], []).groups;
  assert.ok(g.books[0].width > g.books[1].width);
});

test("publishing in a topic leaves its other books' colours and drawings alone", () => {
  const old = [post("a", ["x"], 1), post("b", ["x"], 2)];
  const find = (s: ReturnType<typeof buildShelf>) => s.groups[0].books.find((b) => b.post.slug === "a")!;
  const before = find(buildShelf(old, [])), after = find(buildShelf([...old, post("c", ["x"], 3)], []));
  assert.deepEqual([after.paper, after.art, after.height], [before.paper, before.art, before.height]);
});

test("no two books share a colour, and every title reads on its book", () => {
  const posts = Array.from({ length: CLOTHS.length }, (_, i) => post(`p${i}`, [["x", "y", "z"][i % 3]], (i % 28) + 1));
  const books = buildShelf(posts, []).groups.flatMap((g) => g.books);
  assert.equal(new Set(books.map((b) => b.paper)).size, CLOTHS.length);
  const light = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)).reduce((n, v, i) => n + v * [0.2126, 0.7152, 0.0722][i], 0);
  for (const paper of CLOTHS) {
    const [a, b] = [light(paper), light(INK)].sort((x, y) => y - x);
    assert.ok((a + 0.05) / (b + 0.05) >= 9, `ink on ${paper}: ${((a + 0.05) / (b + 0.05)).toFixed(2)}`);
  }
  for (const [i, a] of CLOTHS.entries()) for (const b of CLOTHS.slice(i + 1)) assert.ok(apart(a, b) > 15, `${a} and ${b} are ${apart(a, b).toFixed(0)} apart`);
});

test("no two books share a drawing", () => {
  const posts = Array.from({ length: DRAWINGS.length }, (_, i) => post(`p${i}`, [["x", "y", "z"][i % 3]], (i % 28) + 1));
  const art = buildShelf(posts, []).groups.flatMap((g) => g.books).map((b) => b.art.join());
  assert.equal(new Set(art).size, DRAWINGS.length);
  assert.ok(art.every((d) => d && !d.includes("NaN")));
});

test("a drawing's box fits it", () => {
  assert.equal(artBox(["M10 20L30 60Z", "M5 30V70"]), "5 20 25 50");
  assert.equal(artBox(["M0 10A20 10 0 1 1 40 10A20 10 0 1 1 0 10"]), "0 0 40 20");
  for (const d of DRAWINGS) {
    const [x, y, w, h] = artBox(d()).split(" ").map(Number);
    assert.ok(x >= -2 && y >= -2 && x + w <= 175 && y + h <= 145 && w > 20 && h > 20, `${x} ${y} ${w} ${h}`);
  }
});
