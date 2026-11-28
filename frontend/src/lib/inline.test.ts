// node --test src/lib/inline.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { parseInline, plainText } from "./inline.ts";

test("bold, italic and links", () => {
  assert.deepEqual(parseInline("**Led it**, from *one* to [two](https://x.dev/a)."), [
    { type: "strong", text: "Led it" },
    { type: "text", text: ", from " },
    { type: "em", text: "one" },
    { type: "text", text: " to " },
    { type: "link", text: "two", href: "https://x.dev/a" },
    { type: "text", text: "." },
  ]);
});

test("what isn't markdown stays as typed", () => {
  for (const s of ["5 * 3 * 2", "a ** b", "**unclosed", "rated 4*", "[text](javascript:alert(1))", "[text](http://plain.example)", "<b>html</b>"]) {
    assert.deepEqual(parseInline(s), [{ type: "text", text: s }], s);
  }
  assert.deepEqual(parseInline(""), []);
});

test("plain text drops the markers", () => {
  assert.equal(plainText("**Cut API times by 46%** (900 ms → 500 ms) and [more](https://x.dev)"), "Cut API times by 46% (900 ms → 500 ms) and more");
});
