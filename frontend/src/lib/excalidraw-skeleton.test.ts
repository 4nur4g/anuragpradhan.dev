import assert from "node:assert/strict";
import { test } from "node:test";
import { type Element, fixFrames, prepare } from "./excalidraw-skeleton.ts";

test("an arrow with width 0 goes straight down", () => {
  const [a] = prepare([{ type: "arrow", x: 80, y: 60, width: 0, height: 140 }]);
  assert.deepEqual(a.points, [[0, 0], [0, 140]]);
});

test("an arrow with only a height goes straight down; with neither, 100 to the right", () => {
  assert.deepEqual(prepare([{ type: "line", x: 0, y: 0, height: -50 }])[0].points, [[0, 0], [0, -50]]);
  assert.deepEqual(prepare([{ type: "arrow", x: 0, y: 0 }])[0].points, [[0, 0], [100, 0]]);
});

test("points given are kept, and other elements are left alone", () => {
  const bent = { type: "arrow", x: 0, y: 0, width: 0, points: [[0, 0], [60, 0], [60, 80]] };
  const box = { type: "rectangle", x: 0, y: 0, width: 0 };
  assert.deepEqual(prepare([bent, box]), [bent, box]);
});

test("only a frame's listed children stay in it, with their labels", () => {
  const skeleton = [{ type: "frame", id: "fr", children: ["a"], x: 0, y: 0, width: 300, height: 100 }];
  const elements: Element[] = [
    { id: "a", type: "rectangle", frameId: "fr", boundElements: [{ id: "a-label", type: "text" }, { id: "arr", type: "arrow" }] },
    { id: "a-label", type: "text", frameId: "fr" },
    { id: "arr", type: "arrow", frameId: "fr" },
    { id: "fr", type: "frame", x: 10, y: 30, width: 280, height: 60 },
  ];
  fixFrames(skeleton, elements);
  assert.deepEqual(
    elements.map((e) => [e.id, e.frameId ?? null]),
    [["a", "fr"], ["a-label", "fr"], ["arr", null], ["fr", null]],
  );
  const frame = elements[3];
  assert.deepEqual([frame.x, frame.y, frame.width, frame.height], [0, 0, 300, 100]);
});

test("a frame given no size fits its listed children, not the arrows attached to them", () => {
  const skeleton = [{ type: "frame", id: "fr", children: ["a", "b"] }];
  const elements: Element[] = [
    { id: "a", type: "rectangle", x: 300, y: 40, width: 140, height: 60, frameId: "fr" },
    { id: "b", type: "rectangle", x: 300, y: 160, width: 140, height: 60, frameId: "fr" },
    // from a box far to the left into a
    { id: "in", type: "arrow", x: 140, y: 70, points: [[0, 0], [160, 0]], frameId: "fr" },
    { id: "fr", type: "frame", x: 130, y: 30, width: 480, height: 200 },
  ];
  fixFrames(skeleton, elements);
  const frame = elements[3];
  assert.deepEqual([frame.x, frame.y, frame.width, frame.height], [290, 30, 160, 200]);
  assert.equal(elements[2].frameId, null);
});
