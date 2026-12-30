// node --test src/lib/skies.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { SKIES, skyFor } from "./skies.ts";

test("no cover has its neighbour's gradient, across or down, at one to three columns", () => {
  for (const columns of [1, 2, 3]) {
    for (let count = 1; count <= 40; count++) {
      for (let i = 0; i < count; i++) {
        const right = i + 1, below = i + columns;
        if (right < count && right % columns !== 0) assert.notEqual(skyFor(i), skyFor(right), `${columns} columns: ${i} and ${right}`);
        if (below < count) assert.notEqual(skyFor(i), skyFor(below), `${columns} columns: ${i} over ${below}`);
      }
    }
  }
});

test("every gradient is used, and the order wraps", () => {
  assert.equal(new Set(SKIES.map((_, i) => skyFor(i))).size, SKIES.length);
  assert.equal(skyFor(SKIES.length), skyFor(0));
});
