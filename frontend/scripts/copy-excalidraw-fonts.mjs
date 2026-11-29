// Copies Excalidraw's fonts into public/excalidraw/ so its exports (the
// drawing page, src/pages/draw-excalidraw.astro) fetch them from this site,
// not a CDN: the browser that draws loads nothing from anywhere else
// (backend/internal/browserd). Xiaolai (CJK, 12 MB) is left out; text in it
// falls back to another font. Runs before dev and build.
import { cp, rm } from "node:fs/promises";

const from = new URL("../node_modules/@excalidraw/excalidraw/dist/prod/fonts/", import.meta.url);
const to = new URL("../public/excalidraw/fonts/", import.meta.url);
await rm(to, { recursive: true, force: true });
await cp(from, to, { recursive: true, filter: (src) => !src.includes("Xiaolai") });
console.log("copied Excalidraw's fonts to public/excalidraw/fonts");
