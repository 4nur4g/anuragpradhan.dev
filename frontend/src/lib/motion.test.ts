// node --test src/lib/motion.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { parseMs } from "./motion.ts";

test("a CSS time reads as milliseconds", () => {
  assert.equal(parseMs("150ms", 0), 150);
  assert.equal(parseMs(" 220ms", 0), 220); // custom properties keep their leading space
  assert.equal(parseMs("0.15s", 0), 150);
  assert.equal(parseMs("0.01ms", 0), 0.01);
});

test("anything else falls back", () => {
  assert.equal(parseMs("", 150), 150); // the token isn't defined
  assert.equal(parseMs("fast", 150), 150);
  assert.equal(parseMs("150", 150), 150); // a bare number isn't a time
  assert.equal(parseMs("-20ms", 150), 150);
});
