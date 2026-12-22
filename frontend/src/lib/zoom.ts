// The arithmetic behind the full-screen figure viewer (lib/figure-viewer.ts):
// fitting a drawing to the screen, keeping its zoom in bounds, and zooming
// about a point so the spot under the cursor (or between two fingers) stays
// put. No DOM here, so it can be tested on its own.
//
// A view is where the drawing sits on the stage: its top-left corner at
// (x, y), in the stage's pixels, drawn at `scale` times its natural size.
// So 1 is 100%: the drawing as wide as its own viewBox or image.

export type Size = { w: number; h: number };
export type View = { scale: number; x: number; y: number };

/** The space kept round a fitted drawing, in pixels. */
export const FIT_MARGIN = 24;
/** The most a drawing is ever enlarged: eight times its natural size. */
export const MAX_SCALE = 8;
/** However big the drawing, it can always be shrunk to a quarter. */
export const MIN_SCALE = 0.25;

/** The scale that shows the whole drawing on the stage with a margin round
 *  it. `max` caps it for a photo, which would only blur past its own size. */
export function fitScale(content: Size, stage: Size, margin = FIT_MARGIN, max = Infinity): number {
  if (content.w <= 0 || content.h <= 0) return 1;
  const w = Math.max(1, stage.w - 2 * margin);
  const h = Math.max(1, stage.h - 2 * margin);
  return Math.min(w / content.w, h / content.h, max);
}

/** How far out and in a drawing can go: down to half its fitted size (or a
 *  quarter of its own, if that's smaller), up to eight times its own, or
 *  twice its fitted size for a drawing so small that's further. */
export function scaleBounds(fit: number): { min: number; max: number } {
  return { min: Math.min(fit * 0.5, MIN_SCALE), max: Math.max(MAX_SCALE, fit * 2) };
}

export function clampScale(scale: number, fit: number): number {
  const { min, max } = scaleBounds(fit);
  return Math.min(max, Math.max(min, scale));
}

/** The drawing at its fitted size, in the middle of the stage. */
export function fitView(content: Size, stage: Size, fit: number): View {
  return {
    scale: fit,
    x: (stage.w - content.w * fit) / 2,
    y: (stage.h - content.h * fit) / 2,
  };
}

/** Zooms to `scale` (clamped) about the stage point (px, py): whatever was
 *  under that point is still under it afterwards. */
export function zoomAt(view: View, scale: number, px: number, py: number, fit: number): View {
  const s = clampScale(scale, fit);
  const k = s / view.scale;
  return { scale: s, x: px - (px - view.x) * k, y: py - (py - view.y) * k };
}

/** A two-finger pinch: the view when it began, the midpoint between the
 *  fingers then and now, and how much further apart they are. The drawing
 *  scales about the first midpoint and follows the fingers as they move. */
export function pinchView(start: View, from: { x: number; y: number }, to: { x: number; y: number }, ratio: number, fit: number): View {
  const s = clampScale(start.scale * ratio, fit);
  const k = s / start.scale;
  return { scale: s, x: to.x - (from.x - start.x) * k, y: to.y - (from.y - start.y) * k };
}

/** Keeps the drawing findable. On an axis where it's smaller than the stage
 *  it stays centred; where it's bigger, its edges can't come further in than
 *  the margin, so it can't be dragged off the screen. */
export function clampPan(view: View, content: Size, stage: Size, margin = FIT_MARGIN): View {
  const axis = (pos: number, size: number, room: number) => {
    const drawn = size * view.scale;
    if (drawn <= room) return (room - drawn) / 2;
    return Math.min(margin, Math.max(room - drawn - margin, pos));
  };
  return { scale: view.scale, x: axis(view.x, content.w, stage.w), y: axis(view.y, content.h, stage.h) };
}

/** How much a wheel turn zooms by. Lines (Firefox's mouse wheel) count as
 *  16px. A trackpad pinch arrives as a wheel event with ctrlKey and small
 *  deltas, so it's geared higher to feel as quick as the fingers. */
export function wheelFactor(deltaY: number, deltaMode: number, pinch: boolean): number {
  const px = deltaY * (deltaMode === 1 ? 16 : deltaMode === 2 ? 400 : 1);
  // A notch of a mouse wheel (~100px) is about 20%; one event is capped so
  // a fast flick can't jump from fit to 8x.
  const step = Math.max(-0.5, Math.min(0.5, px * (pinch ? 0.01 : 0.002)));
  return Math.exp(-step);
}

/** Double-click (or double-tap) goes from fit to 200% at that point, or to
 *  twice the fitted size when 200% would hardly be a change (less than 1.6
 *  times the fit); from anywhere else, back to fit. */
export function toggleScale(current: number, fit: number): number {
  const near = Math.abs(current - fit) < fit * 0.01;
  if (!near) return fit;
  return 2 >= fit * 1.6 ? 2 : fit * 2;
}

/** The levels + and - step through, as a browser's zoom does, so a few
 *  presses land on round numbers rather than 168% → 210% → 262%. */
export const STEPS = [0.1, 0.25, 0.33, 0.5, 0.67, 0.75, 1, 1.25, 1.5, 2, 3, 4, 6, 8];

/** The next level up (dir 1) or down (dir -1) from `current`. The fitted
 *  size is a level too, so stepping passes through it; at the bounds it
 *  stays put. */
export function stepScale(current: number, dir: 1 | -1, fit: number): number {
  const { min, max } = scaleBounds(fit);
  const levels = [...STEPS, fit, min, max].filter((s) => s >= min && s <= max).sort((a, b) => a - b);
  // A level within 2% of where it is now counts as here, not next.
  const next = dir > 0 ? levels.find((s) => s > current * 1.02) : levels.findLast((s) => s < current / 1.02);
  return next ?? (dir > 0 ? max : min);
}

/** The zoom as the toolbar shows it: 100% is the drawing's own size. */
export function percent(scale: number): string {
  return `${Math.round(scale * 100)}%`;
}
