// node --test src/lib/zoom.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import {
  clampPan,
  clampScale,
  fitScale,
  fitView,
  percent,
  pinchView,
  scaleBounds,
  stepScale,
  toggleScale,
  wheelFactor,
  zoomAt,
} from "./zoom.ts";

const close = (a: number, b: number) => assert.ok(Math.abs(a - b) < 1e-9, `${a} ≉ ${b}`);

test("a drawing fits the tighter side, inside the margin", () => {
  // 1000 × 500 on a 1280 × 800 stage: the width decides, (1280 - 48) / 1000.
  close(fitScale({ w: 1000, h: 500 }, { w: 1280, h: 800 }), 1.232);
  // A tall one on a phone: the height decides.
  close(fitScale({ w: 300, h: 1200 }, { w: 390, h: 844 }, 24), (844 - 48) / 1200);
  // A small drawing is enlarged, a photo isn't past its own size.
  assert.ok(fitScale({ w: 100, h: 100 }, { w: 1280, h: 800 }) > 7);
  assert.equal(fitScale({ w: 100, h: 100 }, { w: 1280, h: 800 }, 24, 1), 1);
});

test("an unmeasured drawing doesn't divide by zero", () => {
  assert.equal(fitScale({ w: 0, h: 0 }, { w: 1280, h: 800 }), 1);
  assert.ok(Number.isFinite(fitScale({ w: 100, h: 100 }, { w: 10, h: 10 })));
});

test("zoom stays between half the fit (or a quarter) and 8x", () => {
  assert.deepEqual(scaleBounds(1.2), { min: 0.25, max: 8 });
  assert.deepEqual(scaleBounds(0.2), { min: 0.1, max: 8 }); // a huge drawing on a phone
  assert.deepEqual(scaleBounds(6), { min: 0.25, max: 12 }); // a tiny one: 2x fit is past 8x
  assert.equal(clampScale(100, 1), 8);
  assert.equal(clampScale(0.01, 1), 0.25);
  assert.equal(clampScale(0.01, 0.2), 0.1);
  assert.equal(clampScale(3, 1), 3);
});

test("the fitted view is centred", () => {
  const v = fitView({ w: 1000, h: 500 }, { w: 1280, h: 800 }, 1);
  assert.deepEqual(v, { scale: 1, x: 140, y: 150 });
});

test("zooming about a point keeps that point still", () => {
  const v = { scale: 1, x: 140, y: 150 };
  const px = 400, py = 300;
  // The drawing's own coordinate under the cursor, before and after.
  const before = { u: (px - v.x) / v.scale, v: (py - v.y) / v.scale };
  const z = zoomAt(v, 2, px, py, 1);
  assert.equal(z.scale, 2);
  close((px - z.x) / z.scale, before.u);
  close((py - z.y) / z.scale, before.v);
  // Clamped zoom still anchors: 8x is the cap.
  const far = zoomAt(v, 50, px, py, 1);
  assert.equal(far.scale, 8);
  close((px - far.x) / far.scale, before.u);
});

test("a pinch scales about where it began and follows the fingers", () => {
  const start = { scale: 1, x: 0, y: 0 };
  // Fingers spread to twice the distance, without moving their midpoint.
  const still = pinchView(start, { x: 100, y: 100 }, { x: 100, y: 100 }, 2, 1);
  assert.deepEqual(still, { scale: 2, x: -100, y: -100 });
  // The same, while the midpoint moves 30px right: the drawing goes with it.
  const moved = pinchView(start, { x: 100, y: 100 }, { x: 130, y: 100 }, 2, 1);
  assert.deepEqual(moved, { scale: 2, x: -70, y: -100 });
});

test("panning keeps a small drawing centred and a big one on screen", () => {
  const stage = { w: 1000, h: 800 };
  // At half size a 1000 × 500 drawing is smaller than the stage both ways.
  assert.deepEqual(clampPan({ scale: 0.5, x: -900, y: 900 }, { w: 1000, h: 500 }, stage), { scale: 0.5, x: 250, y: 275 });
  // At 2x (2000 × 1000) it can't be dragged further than the margin.
  const big = { w: 1000, h: 500 };
  assert.deepEqual(clampPan({ scale: 2, x: 500, y: 500 }, big, stage, 24), { scale: 2, x: 24, y: 24 });
  assert.deepEqual(clampPan({ scale: 2, x: -5000, y: -5000 }, big, stage, 24), { scale: 2, x: -1024, y: -224 });
  assert.deepEqual(clampPan({ scale: 2, x: -300, y: -100 }, big, stage, 24), { scale: 2, x: -300, y: -100 });
});

test("the wheel zooms in on a scroll up, out on a scroll down, by a capped step", () => {
  assert.ok(wheelFactor(-100, 0, false) > 1);
  assert.ok(wheelFactor(100, 0, false) < 1);
  close(wheelFactor(-100, 0, false), Math.exp(0.2));
  close(wheelFactor(-3, 1, false), wheelFactor(-48, 0, false)); // lines are 16px
  close(wheelFactor(-10, 0, true), Math.exp(0.1)); // a pinch is geared higher
  close(wheelFactor(-100000, 0, false), Math.exp(0.5)); // a flick is capped
  close(wheelFactor(0, 0, false), 1);
});

test("double-click toggles fit and 200%", () => {
  assert.equal(toggleScale(1.2, 1.2), 2);
  assert.equal(toggleScale(2, 1.2), 1.2);
  assert.equal(toggleScale(3.7, 1.2), 1.2);
  assert.equal(toggleScale(1.5, 1.5), 3); // 200% would hardly change it
  assert.equal(toggleScale(0.3, 0.3), 2);
});

test("the toolbar's percentage", () => {
  assert.equal(percent(1), "100%");
  assert.equal(percent(1.234), "123%");
  assert.equal(percent(0.25), "25%");
});

test("+ and - step through round levels, and the fit", () => {
  assert.equal(stepScale(1.68, 1, 1.68), 2); // 168% → 200%
  assert.equal(stepScale(2, 1, 1.68), 3);
  assert.equal(stepScale(2, -1, 1.68), 1.68); // back through the fit
  assert.equal(stepScale(1.68, -1, 1.68), 1.5);
  assert.equal(stepScale(1.01, 1, 0.47), 1.25); // within 2% of 100% counts as 100%
  assert.equal(stepScale(0.47, 1, 0.47), 0.5);
  assert.equal(stepScale(8, 1, 1), 8); // the cap holds
  assert.equal(stepScale(0.25, -1, 1), 0.25); // so does the floor
  assert.equal(stepScale(0.1, -1, 0.1), 0.05); // a huge drawing can go to half its fit
});
