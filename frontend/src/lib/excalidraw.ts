// Draws an Excalidraw drawing from the elements Claude sends over MCP
// (Excalidraw's "skeleton" format), for the drawing page
// (src/pages/draw-excalidraw.astro). Excalidraw's own library does the
// drawing; this file works around the places where its skeleton import
// doesn't do what the elements say.
import { convertToExcalidrawElements, exportToBlob, exportToSvg } from "@excalidraw/excalidraw";
import { type Element, fixFrames, prepare, type Skeleton } from "./excalidraw-skeleton";

type Elements = ReturnType<typeof convertToExcalidrawElements>;

function convert(skeleton: Skeleton[]): Elements {
  // regenerateIds false keeps the ids arrows and frames refer to.
  const elements = convertToExcalidrawElements(skeleton as never, { regenerateIds: false });
  fixFrames(skeleton, elements as unknown as Element[]);
  return elements;
}

const appState = { exportBackground: false, exportEmbedScene: true, viewBackgroundColor: "#ffffff" };

/**
 * Text is sized when the elements are converted, by measuring it in the
 * drawing's font. The font isn't loaded until the first export, so that
 * measurement used a fallback font, narrower than the one drawn: labels
 * spilled out of their boxes and text near the edge was cut off. So the
 * elements are converted once to learn which fonts and letters they use,
 * those are loaded, and then they're converted again.
 */
async function convertWithFonts(skeleton: Skeleton[]): Promise<Elements> {
  const first = convert(skeleton);
  // Exporting to a canvas loads the fonts the elements use (Excalidraw's
  // Fonts.loadElementsFonts, which isn't exported on its own).
  await exportToBlob({ elements: first, files: null, appState, maxWidthOrHeight: 64, mimeType: "image/png" });
  await document.fonts.ready;
  return convert(skeleton);
}

export async function drawExcalidraw(skeleton: Skeleton[]): Promise<{ svg: string; png: Blob }> {
  const elements = await convertWithFonts(prepare(skeleton));
  const svg = await exportToSvg({
    elements,
    files: null,
    // Transparent, so it sits on the page; the site inverts it in dark mode.
    appState,
    exportPadding: 16,
  });
  const png = await exportToBlob({
    elements,
    files: null,
    appState: { ...appState, exportBackground: true, exportEmbedScene: false },
    exportPadding: 16,
    mimeType: "image/png",
    maxWidthOrHeight: 1200,
  });
  return { svg: svg.outerHTML, png };
}
