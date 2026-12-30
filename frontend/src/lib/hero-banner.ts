// The homepage banner: a contour map, its lines fading into the page. Only
// the ink is drawn, on a clear canvas, so it sits on either theme's
// background. It moves (lib/banner-motion.ts); under reduced motion, or
// without WebGL, it's drawn once per size, as it is at rest.

import { moveBanner, type Terrain } from "./banner-motion";

const TERRAIN: Terrain = {
  waves: [
    { size: 0.55, across: 9, down: 0, from: 1.2, drift: 0.16 },
    { size: 0.5, across: 6, down: 16, from: 0, drift: -0.12 },
    { size: 0.32, across: 17, down: -11, from: 0.7, drift: 0.2 },
    { size: 0.28, across: 5, down: 23, from: 2, drift: -0.17 },
  ],
  step: 0.115, heavy: 4, least: 900,
  violet: [61, 58, 134],
  blue: [52, 84, 176],
};

/** The map at rest. Each small square the ground crosses a line's height in
 *  gets that piece of the line. */
function draw(canvas: HTMLCanvasElement) {
  const w = canvas.clientWidth, h = canvas.clientHeight, scale = Math.min(3, devicePixelRatio || 1);
  if (!w || !h) return;
  canvas.width = Math.round(w * scale);
  canvas.height = Math.round(h * scale);
  const ctx = canvas.getContext("2d")!;
  ctx.scale(scale, scale);
  const { waves, step, heavy, least, violet, blue } = TERRAIN, box = 3, map = Math.max(w, least);
  const height = (x: number, y: number) => waves.reduce((sum, v) => sum + v.size * Math.sin((x * v.across + y * v.down) / map + v.from), 0);
  for (let y = 0; y < h; y += box) {
    const fade = 1 - Math.min(1, Math.max(0, (y / h - 0.3) / 0.68));
    for (let x = 0; x < w; x += box) {
      const corners = [[x, y], [x + box, y], [x + box, y + box], [x, y + box]];
      const tall = corners.map(([a, b]) => height(a, b));
      for (let k = Math.ceil(Math.min(...tall) / step); k * step < Math.max(...tall); k++) {
        const ends = corners.flatMap(([a, b], i) => {
          const j = (i + 1) % 4, at = (k * step - tall[i]) / (tall[j] - tall[i]);
          return at >= 0 && at < 1 ? [[a + (corners[j][0] - a) * at, b + (corners[j][1] - b) * at]] : [];
        });
        if (ends.length < 2) continue;
        const bold = k % heavy === 0, tint = Math.min(1, Math.max(0, 0.5 + k * 0.07));
        ctx.lineWidth = bold ? 1.6 : 0.9;
        ctx.strokeStyle = `rgb(${violet.map((c, i) => Math.round(c + (blue[i] - c) * tint)).join(" ")} / ${(bold ? 1 : 0.62) * fade})`;
        ctx.beginPath();
        ctx.moveTo(ends[0][0], ends[0][1]);
        ctx.lineTo(ends[1][0], ends[1][1]);
        ctx.stroke();
      }
    }
  }
}

/** Tells the photo's styles where the mouse is over it. Not on touch, nor
    under reduced motion. */
function tiltPhoto(box: HTMLElement) {
  const still = matchMedia("(prefers-reduced-motion: reduce)");
  box.addEventListener("pointermove", (e) => {
    if (e.pointerType !== "mouse" || still.matches) return;
    const r = box.getBoundingClientRect();
    box.style.setProperty("--x", (((e.clientX - r.left) / r.width) * 2 - 1).toFixed(3));
    box.style.setProperty("--y", (((e.clientY - r.top) / r.height) * 2 - 1).toFixed(3));
    box.classList.add("on");
  });
  box.addEventListener("pointerleave", () => box.classList.remove("on"));
}

/** Draws the banner and tilts the photo on every homepage visit. The view
    switch (lib/view-switch.ts) swaps only the shelf, with no page load, so
    the banner runs on through it. */
export function bindHero() {
  let stop = () => {};
  document.addEventListener("astro:page-load", () => {
    stop();
    stop = () => {};
    const canvas = document.querySelector<HTMLCanvasElement>(".hero-canvas");
    if (!canvas) return;
    const photo = document.querySelector<HTMLElement>(".profile-tilt");
    if (photo) tiltPhoto(photo);
    const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
    const halt = still ? undefined : moveBanner(canvas, TERRAIN);
    if (halt) { stop = halt; return; }
    let width = 0;
    const sized = new ResizeObserver(() => {
      if (canvas.clientWidth !== width) { width = canvas.clientWidth; draw(canvas); }
    });
    sized.observe(canvas);
    stop = () => sized.disconnect();
  });
  document.addEventListener("astro:before-swap", () => stop());
}
