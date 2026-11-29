// The parts of drawing an Excalidraw drawing that don't need a browser
// (lib/excalidraw.ts), kept apart so they can be tested on their own.
// Excalidraw's skeleton import doesn't always do what the elements say;
// these put it right.

export type Skeleton = Record<string, unknown> & { type?: string };

/** What fixFrames needs of a converted element. */
export type Element = Record<string, unknown> & {
  id: string;
  type: string;
  frameId?: string | null;
  boundElements?: readonly { id: string; type: string }[] | null;
};

const num = (v: unknown): number | undefined => (typeof v === "number" && Number.isFinite(v) ? v : undefined);

/**
 * Before conversion: gives arrows and lines the points their size says.
 * Excalidraw reads a size of 0 as "no size given", so a straight down
 * arrow (width 0) became a diagonal one, 100 wide.
 */
export function prepare(skeleton: Skeleton[]): Skeleton[] {
  return skeleton.map((el) => {
    if ((el.type === "arrow" || el.type === "line") && !Array.isArray(el.points)) {
      const width = num(el.width) ?? (num(el.height) !== undefined ? 0 : 100);
      const height = num(el.height) ?? 0;
      return { ...el, width, height, points: [[0, 0], [width, height]] };
    }
    return el;
  });
}

/**
 * Frames, after conversion. Excalidraw puts every arrow attached to a
 * frame's child into the frame too, and a frame hides whatever of its own
 * elements is outside it, so an arrow from a box in a frame to a box
 * outside was cut off at the frame's edge. And a frame given no size was
 * sized around those arrows as well, so it spread over the shapes they
 * came from. Only the children listed (and their labels) stay in the
 * frame, and a frame's size comes from them alone. A frame's x, y, width
 * or height of 0 was ignored, as above, so the ones given are put back.
 */
export function fixFrames(skeleton: Skeleton[], elements: Element[]) {
  const frames = new Map(skeleton.filter((el) => el.type === "frame" && typeof el.id === "string").map((el) => [el.id as string, el]));
  if (frames.size === 0) return;
  const labelOf = new Map<string, string>(); // a box's label → the box
  for (const el of elements) {
    for (const b of el.boundElements ?? []) if (b.type === "text") labelOf.set(b.id, el.id);
  }
  const childOf = new Map<string, string>(); // a listed child → its frame
  for (const [id, f] of frames) {
    for (const child of Array.isArray(f.children) ? f.children : []) childOf.set(String(child), id);
  }
  const inFrame = new Map<string, Element[]>();
  for (const el of elements) {
    if (el.type === "frame" || !el.frameId) continue;
    const frame = childOf.get(labelOf.get(el.id) ?? el.id);
    el.frameId = frame ?? null;
    if (frame) inFrame.set(frame, [...(inFrame.get(frame) ?? []), el]);
  }
  for (const el of elements) {
    if (el.type !== "frame") continue;
    const given = frames.get(el.id);
    const fit = bounds(inFrame.get(el.id) ?? []);
    if (fit) {
      // Excalidraw's own padding around a frame's children.
      Object.assign(el, { x: fit.x - FRAME_PADDING, y: fit.y - FRAME_PADDING, width: fit.width + 2 * FRAME_PADDING, height: fit.height + 2 * FRAME_PADDING });
    }
    for (const k of ["x", "y", "width", "height"] as const) {
      const v = given && num(given[k]);
      if (v !== undefined) el[k] = v;
    }
  }
}

const FRAME_PADDING = 10;

/** The box around elements: shapes and text by x, y, width and height, lines by their points. */
function bounds(elements: Element[]): { x: number; y: number; width: number; height: number } | undefined {
  let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
  for (const el of elements) {
    const x = num(el.x) ?? 0, y = num(el.y) ?? 0;
    const points = Array.isArray(el.points) ? (el.points as [number, number][]) : [[0, 0], [num(el.width) ?? 0, num(el.height) ?? 0]];
    for (const [px, py] of points) {
      minX = Math.min(minX, x + px); maxX = Math.max(maxX, x + px);
      minY = Math.min(minY, y + py); maxY = Math.max(maxY, y + py);
    }
  }
  return minX === Infinity ? undefined : { x: minX, y: minY, width: maxX - minX, height: maxY - minY };
}
