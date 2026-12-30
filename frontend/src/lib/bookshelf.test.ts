// node --test src/lib/bookshelf.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { artBox, apart, BOOK_GAP, buildShelf, CLOTHS, COVER_W, DRAWINGS, GROUP_GAP, INK, LABEL_SLACK, labelWidth, layoutShelf, SHELF_W, shelve, textWidth } from "./bookshelf.ts";

const post = (slug: string, tags: string[], day = 1, reading_time = 5) => ({
  slug, title: slug, tags, reading_time, published_at: `2026-01-${String(day).padStart(2, "0")}T00:00:00Z`,
});

test("a post alone under its first tag joins another of its topics", () => {
  const shelves = shelve([post("a", ["ai"]), post("b", ["ai"]), post("c", ["logs", "ai"]), post("d", ["video"])]);
  assert.deepEqual([...shelves].map(([t, p]) => [t, p.map((x) => x.slug)]), [["ai", ["a", "b", "c"]], ["video", ["d"]]]);
});

/** The shelf's width with `open` open, from its parts, as the page lays it out. */
const measure = (shelf: ReturnType<typeof buildShelf>, open: string) => {
  const books = shelf.groups.flatMap((g) => g.books);
  return COVER_W + shelf.trailing + shelf.groups.reduce((n, g) => n + g.gap, 0)
    + books.reduce((n, b) => n + b.width + BOOK_GAP, 0) - books.find((b) => b.post.slug === open)!.width;
};
/** The shelf fills the column exactly with its thinnest book open and is
 *  never wider whichever book is open: the last group takes the slack. */
const fills = (shelf: ReturnType<typeof buildShelf>, label = "") => {
  const widths = shelf.groups.flatMap((g) => g.books).map((b) => measure(shelf, b.post.slug));
  assert.ok(Math.abs(Math.max(...widths) - SHELF_W) < 1, `${label}: ${Math.max(...widths)}`);
  assert.equal(shelf.width, Math.round(Math.max(...widths)), label);
};

test("every post is on the shelf once, and the shelf fills the column whichever book is open", () => {
  const posts = Array.from({ length: 30 }, (_, i) => post(`p${i}`, [["x", "y", "z"][i % 3]], i + 1, 3 + (i % 9)));
  const shelf = buildShelf(posts, []);
  const books = shelf.groups.flatMap((g) => g.books);
  assert.equal(new Set(books.map((b) => b.post.slug)).size, 30);
  fills(shelf);
  assert.deepEqual(shelf.groups.map((g) => g.gap), [0, GROUP_GAP, GROUP_GAP]);
});

test("the shelf fills the column for 1, 5 and 37 posts, and scrolls past what fits", () => {
  for (const count of [5, 37]) {
    const posts = Array.from({ length: count }, (_, i) => post(`p${String(i).padStart(2, "0")}`, [["x", "y", "z", "w"][i % 4]], (i % 28) + 1, 2 + (i % 12)));
    const shelf = buildShelf(posts, []);
    fills(shelf, String(count));
  }
  const one = buildShelf([post("a", ["x"])], []);
  assert.equal(one.groups[0].books.length, 1);
  const many = buildShelf(Array.from({ length: 80 }, (_, i) => post(`p${i}`, [["x", "y"][i % 2]], (i % 28) + 1)), []);
  assert.ok(many.width > SHELF_W + 100, `${many.width}`);
  assert.ok(many.groups.flatMap((g) => g.books).every((b) => b.width >= 12), "spines stay thick enough to read");
});

test("a name is never wider than its group and the gap after it", () => {
  // Two thin books under a long name, between two full groups.
  const posts = [
    ...Array.from({ length: 16 }, (_, i) => post(`a${i}`, ["full"], i + 1, 12)),
    post("b1", ["thin"], 20, 1), post("b2", ["thin"], 21, 1),
    ...Array.from({ length: 12 }, (_, i) => post(`c${i}`, ["other"], i + 1, 12)),
    post("d1", ["last"], 22, 1),
  ];
  const tags = [{ slug: "thin", label: "Fixing the agent's code tool" }, { slug: "last", label: "Not losing screen recordings" }];
  const shelf = buildShelf(posts, tags);
  shelf.groups.forEach((g, i) => {
    const shut = g.books.reduce((n, b) => n + b.width + BOOK_GAP, 0);
    const room = shut + (shelf.groups[i + 1]?.gap ?? shelf.trailing + 0);
    const need = g.labelWidth + (shelf.groups[i + 1] ? 12 : 0);
    assert.ok(room >= need - 0.5, `${g.label}: ${room} < ${need}`);
    assert.ok(g.labelWidth >= labelWidth(g.label));
  });
  const thin = shelf.groups.findIndex((g) => g.slug === "thin");
  assert.ok(shelf.groups[thin + 1].gap > GROUP_GAP, "the gap after a thin group widens");
  fills(shelf);
});

test("a name's box sets it in two lines", () => {
  assert.equal(labelWidth(""), 0);
  const w = labelWidth("Fixing the agent's code tool");
  assert.ok(w >= textWidth("Fixing the agent's code tool") / 2 && w < textWidth("Fixing the agent's code tool"), `${w}`);
  assert.ok(labelWidth("Supercalifragilistic") >= textWidth("Supercalifragilistic"), "a word never breaks");
});

test("a name's box leaves slack: two lines even if every word sets 10% wider", () => {
  // Greedy breaking, as the label sets (text-wrap: wrap), at a given scale.
  const lines = (label: string, box: number, scale: number) => {
    let n = 1, line = 0;
    for (const word of label.split(" ")) {
      const ww = textWidth(word) * scale;
      if (line > 0 && line + textWidth(" ") * scale + ww > box) { n++; line = ww; } else line += (line > 0 ? textWidth(" ") * scale : 0) + ww;
    }
    return n;
  };
  assert.ok(LABEL_SLACK >= 1.1);
  for (const label of ["The migration and the week after", "Building Director, our AI agent", "Fixing the agent's code tool", "Rebuilding the editor on patches", "Not losing screen recordings", "Databases & migrations"]) {
    assert.ok(lines(label, labelWidth(label), 1.1) <= 2, label);
  }
});

test("layoutShelf with no books is empty", () => {
  assert.deepEqual(layoutShelf([]), { width: 0, groups: [], trailing: 0 });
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
