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
 * Frames, after conversion. Excalidraw also puts every arrow attached to a
 * frame's child into the frame, and a frame hides whatever of its own
 * elements is outside it, so an arrow from a box in a frame to a box
 * outside was cut off at the frame's edge. Only the children listed stay
 * in the frame. And a frame's x, y, width or height of 0 was ignored, as
 * above, so the ones given are put back.
 */
export function fixFrames(skeleton: Skeleton[], elements: Element[]) {
  const frames = new Map(skeleton.filter((el) => el.type === "frame" && typeof el.id === "string").map((el) => [el.id as string, el]));
  if (frames.size === 0) return;
  const members = new Set<string>();
  for (const f of frames.values()) {
    for (const id of Array.isArray(f.children) ? f.children : []) members.add(String(id));
  }
  const labelOf = new Map<string, string>(); // a box's label → the box
  for (const el of elements) {
    for (const b of el.boundElements ?? []) if (b.type === "text") labelOf.set(b.id, el.id);
  }
  for (const el of elements) {
    const id = el.id;
    if (el.type === "frame") {
      const given = frames.get(id);
      for (const k of ["x", "y", "width", "height"] as const) {
        const v = given && num(given[k]);
        if (v !== undefined) el[k] = v;
      }
      continue;
    }
    if (!el.frameId) continue;
    const owner = labelOf.get(id) ?? id;
    if (!members.has(owner)) el.frameId = null;
  }
}

