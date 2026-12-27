import assert from "node:assert/strict";
import { test } from "node:test";
import { MOTIONS } from "./art-motion.ts";
import { DRAWINGS } from "./bookshelf.ts";

const numbers = (paths: string[]) => (paths.join(" ").match(/-?\d+(\.\d+)?/g) ?? []).map(Number);

test("every drawing has its own motion", () => assert.equal(MOTIONS.length, DRAWINGS.length));

test("a motion draws real lines all the way through, and stays near its cover", () => {
  MOTIONS.forEach((at, i) => {
    for (let p = 0; p <= 1; p += 0.02) {
      const d = at(p);
      assert.ok(!/NaN|Infinity|undefined|e-/.test(d.join("")), `drawing ${i} at ${p}`);
      assert.ok(numbers(d).every((v) => v > -40 && v < 210), `drawing ${i} at ${p} goes too far`);
    }
    assert.notDeepEqual(at(0.4), at(0), `drawing ${i} doesn't move`);
  });
});
