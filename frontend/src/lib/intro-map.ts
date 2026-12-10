// A small topographic map fading out of the intro card's top-right corner:
// a hill just off the corner, with simplex-noise terrain around it, traced
// into contour lines by marching squares. Every fifth line is an index
// contour, a shade darker, as on a survey map. It changes slowly.
//
// Cheap: a 300×190 canvas (200×126 on phones), 30fps, and it stops when the card is off screen
// or the tab is hidden. Reduced motion gets one still frame.

const CELL = 6; // grid spacing in CSS px
const STEP = 0.09; // height between contours
const INDEX_EVERY = 5;
const SCALE = 0.006; // noise frequency
const SPEED = 0.00005; // terrain change per ms
const FRAME_MS = 1000 / 30;

// 3D simplex noise (Gustavson), seeded per visit.
function simplex3(seed: number) {
  const grad = [
    [1, 1, 0], [-1, 1, 0], [1, -1, 0], [-1, -1, 0],
    [1, 0, 1], [-1, 0, 1], [1, 0, -1], [-1, 0, -1],
    [0, 1, 1], [0, -1, 1], [0, 1, -1], [0, -1, -1],
  ];
  const p = new Uint8Array(256);
  for (let i = 0; i < 256; i++) p[i] = i;
  let s = seed;
  for (let i = 255; i > 0; i--) {
    s = (s * 16807) % 2147483647;
    const j = s % (i + 1);
    [p[i], p[j]] = [p[j], p[i]];
  }
  const perm = new Uint8Array(512);
  for (let i = 0; i < 512; i++) perm[i] = p[i & 255];

  const F3 = 1 / 3, G3 = 1 / 6;
  return (x: number, y: number, z: number) => {
    const t = (x + y + z) * F3;
    const i = Math.floor(x + t), j = Math.floor(y + t), k = Math.floor(z + t);
    const u = (i + j + k) * G3;
    const x0 = x - i + u, y0 = y - j + u, z0 = z - k + u;
    let i1, j1, k1, i2, j2, k2;
    if (x0 >= y0) {
      if (y0 >= z0) { i1 = 1; j1 = 0; k1 = 0; i2 = 1; j2 = 1; k2 = 0; }
      else if (x0 >= z0) { i1 = 1; j1 = 0; k1 = 0; i2 = 1; j2 = 0; k2 = 1; }
      else { i1 = 0; j1 = 0; k1 = 1; i2 = 1; j2 = 0; k2 = 1; }
    } else {
      if (y0 < z0) { i1 = 0; j1 = 0; k1 = 1; i2 = 0; j2 = 1; k2 = 1; }
      else if (x0 < z0) { i1 = 0; j1 = 1; k1 = 0; i2 = 0; j2 = 1; k2 = 1; }
      else { i1 = 0; j1 = 1; k1 = 0; i2 = 1; j2 = 1; k2 = 0; }
    }
    const corners = [
      [x0, y0, z0, 0, 0, 0],
      [x0 - i1 + G3, y0 - j1 + G3, z0 - k1 + G3, i1, j1, k1],
      [x0 - i2 + 2 * G3, y0 - j2 + 2 * G3, z0 - k2 + 2 * G3, i2, j2, k2],
      [x0 - 1 + 3 * G3, y0 - 1 + 3 * G3, z0 - 1 + 3 * G3, 1, 1, 1],
    ];
    const ii = i & 255, jj = j & 255, kk = k & 255;
    let n = 0;
    for (const [cx, cy, cz, di, dj, dk] of corners) {
      let t0 = 0.6 - cx * cx - cy * cy - cz * cz;
      if (t0 < 0) continue;
      const g = grad[perm[ii + di + perm[jj + dj + perm[kk + dk]]] % 12];
      t0 *= t0;
      n += t0 * t0 * (g[0] * cx + g[1] * cy + g[2] * cz);
    }
    return 32 * n; // roughly −1..1
  };
}

/** Starts the map on a canvas; returns a function that stops it. */
export function startIntroMap(canvas: HTMLCanvasElement): () => void {
  const ctx = canvas.getContext("2d");
  if (!ctx) return () => {};
  const noise = simplex3(1 + Math.floor(Math.random() * 2147483646));
  const still = matchMedia("(prefers-reduced-motion: reduce)");

  let w = 0, h = 0, cols = 0, rows = 0, hx = 0, hy = 0, hr2 = 1;
  let field = new Float32Array(0);
  // Sized from CSS, and again whenever that changes (the map is smaller on
  // phones), so the bitmap is never stretched.
  const resize = () => {
    const dpr = Math.min(devicePixelRatio || 1, 2);
    w = canvas.clientWidth;
    h = canvas.clientHeight;
    canvas.width = Math.round(w * dpr);
    canvas.height = Math.round(h * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    cols = Math.ceil(w / CELL) + 1;
    rows = Math.ceil(h / CELL) + 1;
    field = new Float32Array(cols * rows);
    // The summit sits just inside the corner, so the rings read as a hill.
    hx = w - 40;
    hy = 30;
    hr2 = (w * 0.62) ** 2;
  };

  let colors = { line: "", index: "" };
  const readColors = () => {
    const cs = getComputedStyle(canvas);
    colors = {
      line: cs.getPropertyValue("--contour").trim(),
      index: cs.getPropertyValue("--contour-index").trim(),
    };
  };

  const lerp = (a: number, b: number, level: number) => (level - a) / (b - a);

  const draw = (time: number) => {
    const z = time * SPEED;
    for (let r = 0; r < rows; r++) {
      for (let c = 0; c < cols; c++) {
        const x = c * CELL, y = r * CELL;
        const dx = x - hx, dy = y - hy;
        field[r * cols + c] = 1.1 * Math.exp(-(dx * dx + dy * dy) / hr2)
          + 0.45 * noise(x * SCALE, y * SCALE, z);
      }
    }

    ctx.clearRect(0, 0, w, h);
    const line = new Path2D(), index = new Path2D();
    for (let r = 0; r < rows - 1; r++) {
      for (let c = 0; c < cols - 1; c++) {
        const tl = field[r * cols + c], tr = field[r * cols + c + 1];
        const bl = field[(r + 1) * cols + c], br = field[(r + 1) * cols + c + 1];
        const lo = Math.min(tl, tr, bl, br), hi = Math.max(tl, tr, bl, br);
        const x = c * CELL, y = r * CELL;
        for (let k = Math.ceil(lo / STEP); k * STEP <= hi; k++) {
          const level = k * STEP;
          const code = (tl > level ? 8 : 0) | (tr > level ? 4 : 0) | (br > level ? 2 : 0) | (bl > level ? 1 : 0);
          if (code === 0 || code === 15) continue;
          // Where the level crosses each of the cell's four edges.
          const top = (): [number, number] => [x + CELL * lerp(tl, tr, level), y];
          const right = (): [number, number] => [x + CELL, y + CELL * lerp(tr, br, level)];
          const bottom = (): [number, number] => [x + CELL * lerp(bl, br, level), y + CELL];
          const left = (): [number, number] => [x, y + CELL * lerp(tl, bl, level)];
          const path = k % INDEX_EVERY === 0 ? index : line;
          const seg = (a: [number, number], b: [number, number]) => { path.moveTo(a[0], a[1]); path.lineTo(b[0], b[1]); };
          switch (code) {
            case 1: case 14: seg(left(), bottom()); break;
            case 2: case 13: seg(bottom(), right()); break;
            case 3: case 12: seg(left(), right()); break;
            case 4: case 11: seg(top(), right()); break;
            case 6: case 9: seg(top(), bottom()); break;
            case 7: case 8: seg(left(), top()); break;
            case 5: seg(left(), top()); seg(bottom(), right()); break;
            case 10: seg(top(), right()); seg(left(), bottom()); break;
          }
        }
      }
    }
    ctx.lineWidth = 1;
    ctx.strokeStyle = colors.line;
    ctx.stroke(line);
    ctx.strokeStyle = colors.index;
    ctx.stroke(index);
  };

  // Start some way in, so the first frame and the still frame match.
  const t0 = performance.now() - 30_000;
  let raf = 0, last = 0, visible = true;
  const frame = (now: number) => {
    raf = requestAnimationFrame(frame);
    if (now - last < FRAME_MS) return;
    last = now;
    draw(now - t0);
  };
  const run = () => {
    cancelAnimationFrame(raf);
    if (still.matches || !visible) draw(performance.now() - t0);
    else raf = requestAnimationFrame(frame);
  };

  readColors();
  resize();
  run();

  still.addEventListener("change", run);
  const ro = new ResizeObserver(() => {
    if (canvas.clientWidth === w && canvas.clientHeight === h) return;
    resize();
    run();
  });
  ro.observe(canvas);
  const io = new IntersectionObserver(([e]) => { visible = e.isIntersecting; run(); });
  io.observe(canvas);
  // The theme toggle flips a class on <html>; the colours follow it.
  const mo = new MutationObserver(() => { readColors(); if (still.matches) run(); });
  mo.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });

  return () => {
    cancelAnimationFrame(raf);
    still.removeEventListener("change", run);
    ro.disconnect();
    io.disconnect();
    mo.disconnect();
  };
}

declare global {
  interface Window { __introMapBound?: boolean }
}

/**
 * Runs the map on whichever page has one, across client-side navigation.
 * Each page with an intro card calls this; the guard keeps it to one set of
 * listeners, since every page's script runs the first time it's visited.
 */
export function bindIntroMap() {
  if (window.__introMapBound) return;
  window.__introMapBound = true;
  let current: HTMLCanvasElement | null = null;
  let stop: (() => void) | undefined;
  const start = () => {
    const canvas = document.querySelector<HTMLCanvasElement>("canvas.intro-map");
    if (canvas === current) return; // already running on this page
    stop?.();
    current = canvas;
    stop = canvas ? startIntroMap(canvas) : undefined;
  };
  document.addEventListener("astro:page-load", start);
  document.addEventListener("astro:before-swap", () => {
    stop?.();
    stop = undefined;
    current = null;
  });
  start();
}
