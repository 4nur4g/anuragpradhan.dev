// node --test src/lib/curation.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { gridChanges, ordinal, reorder, slugify, tagWarnings } from "./curation.ts";

const form = (entries: [string, string][]) => {
  const f = new FormData();
  for (const [k, v] of entries) f.append(k, v);
  return f;
};

test("the grid sends only the rows that changed", () => {
  const f = form([
    ["post", "a"], ["rev.a", "4"], ["was.a", "go, infra"], ["tags.a", "infra"], ["tags.a", "go"],
    ["post", "b"], ["rev.b", "2"], ["was.b", "go"], ["tags.b", "infra"],
    ["post", "c"], ["rev.c", "7"], ["was.c", "go, infra"], ["tags.c", "infra"], ["tags.c", "ai"], ["tags.c", "go"],
    ["post", "d"], ["rev.d", "1"], ["was.d", "go"],
  ]);
  assert.deepEqual(gridChanges(f), [
    { slug: "b", revision: 2, tags: ["infra"] },
    // Kept tags keep their order; new ones follow.
    { slug: "c", revision: 7, tags: ["go", "infra", "ai"] },
    { slug: "d", revision: 1, tags: [] },
  ]);
});

test("warnings: thin tags, untagged and crowded posts", () => {
  const posts = [
    { slug: "a", title: "A", tags: ["go", "infra", "ai", "db"] },
    { slug: "b", title: "B", tags: [] },
    { slug: "c", title: "C", tags: ["go"] },
    { slug: "d", title: "D", tags: ["go", "unlisted"] },
  ];
  assert.deepEqual(tagWarnings(posts, ["go", "infra", "empty"]), {
    thin: [{ slug: "infra", count: 1 }, { slug: "empty", count: 0 }],
    untagged: ["b"],
    crowded: ["a"],
  });
});

test("reorder moves, removes, and ignores what it can't do", () => {
  const xs = ["a", "b", "c"];
  assert.deepEqual(reorder(xs, "up:b"), ["b", "a", "c"]);
  assert.deepEqual(reorder(xs, "down:b"), ["a", "c", "b"]);
  assert.deepEqual(reorder(xs, "up:a"), xs);
  assert.deepEqual(reorder(xs, "down:c"), xs);
  assert.deepEqual(reorder(xs, "remove:a"), ["b", "c"]);
  assert.deepEqual(reorder(xs, "remove:zz"), xs);
  assert.deepEqual(reorder(xs, "nonsense"), xs);
  assert.deepEqual(xs, ["a", "b", "c"], "the input is untouched");
});

test("slugify and ordinal", () => {
  assert.equal(slugify("  Real-time Systems! "), "real-time-systems");
  assert.equal(slugify("Café au lait"), "cafe-au-lait");
  assert.deepEqual([1, 2, 3, 4, 11, 12, 13, 21, 22, 101, 111].map(ordinal), [
    "1st", "2nd", "3rd", "4th", "11th", "12th", "13th", "21st", "22nd", "101st", "111th",
  ]);
});
