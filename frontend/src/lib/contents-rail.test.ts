// node --test src/lib/contents-rail.test.ts (pnpm test)
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { activeIndex, FAR_PX, indicatorBox, indicatorTransform, settleFor } from "./contents-rail.ts";

test("the active item is the last heading above the line", () => {
  assert.equal(activeIndex([]), -1);
  assert.equal(activeIndex([false, false]), -1);
  assert.equal(activeIndex([true, false, false]), 0);
  assert.equal(activeIndex([true, true, false]), 1);
  // A jump past several headings: they're all above.
  assert.equal(activeIndex([true, true, true]), 2);
});

test("the indicator sits on its item, in the track's coordinates", () => {
  // The track at 120px down the window, unscrolled; the item 40px into it.
  assert.deepEqual(indicatorBox({ top: 160, height: 27 }, { top: 120, scrollTop: 0 }), { y: 40, h: 27 });
  // A scrolled rail: the item's place in the list, not on screen.
  assert.deepEqual(indicatorBox({ top: 160, height: 27 }, { top: 120, scrollTop: 50 }), { y: 90, h: 27 });
  // A two-line item takes its full height.
  assert.deepEqual(indicatorBox({ top: 200, height: 46 }, { top: 120, scrollTop: 0 }), { y: 80, h: 46 });
});

test("the indicator lands on whole pixels and never collapses", () => {
  assert.deepEqual(indicatorBox({ top: 160.4, height: 26.6 }, { top: 120, scrollTop: 0 }), { y: 40, h: 27 });
  assert.deepEqual(indicatorBox({ top: 160, height: 0 }, { top: 120, scrollTop: 0 }), { y: 40, h: 1 });
});

test("it's moved and stretched with a transform only", () => {
  assert.equal(indicatorTransform({ y: 40, h: 27 }), "translateY(40px) scaleY(27)");
});

test("a long move settles on the gentler curve, so it doesn't bounce", () => {
  assert.equal(settleFor(null, { y: 300 }), "near"); // appearing: placed, not moved
  assert.equal(settleFor({ y: 57 }, { y: 83 }), "near");
  assert.equal(settleFor({ y: 100 }, { y: 100 + FAR_PX }), "near");
  assert.equal(settleFor({ y: 100 }, { y: 101 + FAR_PX }), "far");
  assert.equal(settleFor({ y: 255 }, { y: 30 }), "far"); // either direction
});

test("the rail's list doesn't hold on to the wheel", () => {
  // Since Chrome 144 overscroll-behavior applies to a scroller that doesn't
  // overflow: `contain` on a list that fits stops the page scrolling under
  // the pointer (global.css says more). Comments are stripped first.
  const css = readFileSync(new URL("../styles/global.css", import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
  const rules = [...css.matchAll(/([^{}]*)\{([^{}]*)\}/g)].filter(([, sel]) => sel.split(",").some((s) => /\.contents\b.*\bol\b/.test(s)));
  assert.ok(rules.length > 0, "no .contents ol rule found");
  for (const [, sel, body] of rules) assert.doesNotMatch(body, /overscroll-behavior/, `${sel.trim()} sets overscroll-behavior`);
});
