import { test } from "node:test";
import assert from "node:assert/strict";
import { MARK_CLEARANCE, RANK, yielding } from "./marks.ts";

const { header, footer, bar, zone } = RANK;

test("rules far apart all keep their marks", () => {
  assert.deepEqual(yielding([{ y: 56, rank: header }, { y: 315, rank: zone }, { y: 1007, rank: zone }, { y: 3515, rank: footer }]), [false, false, false, false]);
});

test("the end of a post: its zone rule gives way to the header's plus above it", () => {
  // Scrolled to the bottom, the end zone's rule 11px under the header's.
  assert.deepEqual(yielding([{ y: 56, rank: header }, { y: 67, rank: zone }, { y: 820, rank: footer }]), [false, true, false]);
});

test("a plus wins over a T, whichever comes first", () => {
  assert.deepEqual(yielding([{ y: 700, rank: zone }, { y: 711, rank: footer }]), [true, false]);
  assert.deepEqual(yielding([{ y: 700, rank: footer }, { y: 711, rank: zone }]), [false, true]);
});

test("the admin bar's plus gives way to the header's as it scrolls under it", () => {
  assert.deepEqual(yielding([{ y: 56, rank: header }, { y: 70, rank: bar }]), [false, true]);
});

test("between equals the earlier rule keeps its marks", () => {
  assert.deepEqual(yielding([{ y: 400, rank: zone }, { y: 410, rank: zone }, { y: 430, rank: zone }]), [false, true, false]);
});

test("the clearance is a strict bound", () => {
  assert.deepEqual(yielding([{ y: 0, rank: header }, { y: MARK_CLEARANCE, rank: zone }]), [false, false]);
  assert.deepEqual(yielding([{ y: 0, rank: header }, { y: MARK_CLEARANCE - 0.5, rank: zone }]), [false, true]);
  // Under the header counts too: a rule just above its line is as close.
  assert.deepEqual(yielding([{ y: 56, rank: header }, { y: 40, rank: zone }]), [false, true]);
});
