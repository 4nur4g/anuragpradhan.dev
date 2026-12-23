// A full-screen viewer for a post's drawings and pictures
// (pages/blog/[slug].astro loads this only when the post has one). The
// stored HTML is left as the server rendered it: everything here is added in
// the browser, so feeds and RSS never see it.
//
// Mermaid diagrams, Excalidraw drawings and pictures get an "Expand" label
// button on a row under them (beside a diagram's caption), so the keyboard
// can reach them, and a click on the drawing opens it too. Left out: a
// picture in a link (it goes where the link goes), a decorative one
// (alt="") and an icon-sized one. The viewer is a modal
// <dialog> on the paper, the drawing fitted to the screen, with zoom (wheel,
// pinch, double-click, the toolbar, + - 0) and pan (drag, arrow keys). The
// arithmetic is in lib/zoom.ts.
//
// A Mermaid diagram is moved into the viewer, not copied: its two drawings
// (one per theme) carry ids that their own styles and arrowheads point at,
// and a copy would duplicate them. The page's CSS already shows the drawing
// for the current theme, and inverts an Excalidraw drawing on a dark page,
// so the viewer follows the theme with no script of its own.
//
// Focus follows how the viewer was used, so a mouse never leaves a ring
// behind. Opened from the keyboard, focus goes to the close button and
// comes back to the expand button after, both ringed as any keyboard focus
// is. Opened with a pointer, it goes to the stage (focusable, unringed:
// the zoom and pan keys still work); closed with a pointer, it comes back
// to the expand button without a ring. Esc is a key, so it rings.

import { token } from "./motion";
import {
  clampPan,
  fitScale,
  fitView,
  percent,
  pinchView,
  stepScale,
  toggleScale,
  wheelFactor,
  zoomAt,
  type Size,
  type View,
} from "./zoom";

type Source =
  | { kind: "diagram"; scroll: HTMLElement; caption: string; trigger: HTMLElement | null }
  | { kind: "image"; img: HTMLImageElement; caption: string; trigger: HTMLElement | null };

const BOUND = "viewerBound";
/** A picture smaller than this both ways (an icon) gets no viewer. */
const MIN_PHOTO = 200;
const reduced = () => matchMedia("(prefers-reduced-motion: reduce)").matches;
const svgNS = "http://www.w3.org/2000/svg";

/** A 16px stroked icon, in the theme toggle's line weight (drawn smaller
 *  where `px` says). */
function icon(d: string, px = 16): SVGSVGElement {
  const svg = document.createElementNS(svgNS, "svg");
  svg.setAttribute("width", String(px));
  svg.setAttribute("height", String(px));
  svg.setAttribute("viewBox", "0 0 16 16");
  svg.setAttribute("aria-hidden", "true");
  const path = document.createElementNS(svgNS, "path");
  path.setAttribute("d", d);
  path.setAttribute("fill", "none");
  path.setAttribute("stroke", "currentColor");
  path.setAttribute("stroke-width", "1.25");
  path.setAttribute("stroke-linecap", "square");
  svg.append(path);
  return svg;
}

const ICONS = {
  expand: "M2.5 6V2.5H6M10 2.5h3.5V6M13.5 10v3.5H10M6 13.5H2.5V10",
  shrink: "M6 2.5V6H2.5M13.5 6H10V2.5M10 13.5V10h3.5M2.5 10H6v3.5",
  plus: "M3 8h10M8 3v10",
  minus: "M3 8h10",
  close: "M3.5 3.5l9 9M12.5 3.5l-9 9",
};

function button(cls: string, label: string, content: string | SVGSVGElement): HTMLButtonElement {
  const b = document.createElement("button");
  b.type = "button";
  b.className = cls;
  b.setAttribute("aria-label", label);
  b.title = label;
  b.append(content);
  return b;
}

/** The expand control under a figure: a 12px icon and the word "Expand",
 *  in the site's mono label. The name starts with the word on screen, so
 *  voice control finds it by what it shows (WCAG 2.5.3). */
function expandButton(what: string): HTMLButtonElement {
  const b = document.createElement("button");
  b.type = "button";
  b.className = "viewer-open";
  b.setAttribute("aria-label", `Expand: ${what}`);
  const word = document.createElement("span");
  word.textContent = "Expand";
  b.append(icon(ICONS.expand, 12), word);
  return b;
}

/** Focus without the ring: a pointer moved it. `focusVisible: false` is
 *  the standard way; where a browser ignores it, a class keeps the ring
 *  off until the next key or until focus moves on. */
function quietFocus(el: HTMLElement) {
  el.classList.add("no-ring");
  const done = () => {
    el.classList.remove("no-ring");
    el.removeEventListener("blur", done);
    el.removeEventListener("keydown", done);
  };
  el.addEventListener("blur", done);
  el.addEventListener("keydown", done);
  el.focus({ preventScroll: true, focusVisible: false } as FocusOptions);
}

/** A drawing's own size: a Mermaid SVG's viewBox, or an image's pixels
 *  (its width and height attributes until it has loaded). */
function svgSize(svg: SVGSVGElement): Size {
  const vb = svg.viewBox?.baseVal;
  if (vb && vb.width > 0 && vb.height > 0) return { w: vb.width, h: vb.height };
  const r = svg.getBoundingClientRect();
  return { w: r.width || 300, h: r.height || 150 };
}
function imageSize(img: HTMLImageElement): Size {
  if (img.naturalWidth > 0 && img.naturalHeight > 0) return { w: img.naturalWidth, h: img.naturalHeight };
  return { w: img.width || 300, h: img.height || 150 };
}

/** Adds the controls to every figure in `prose` and returns a function that
 *  takes them off again (the page is about to be swapped). */
export function bindFigureViewer(prose: HTMLElement): () => void {
  // ---- the controls on the page

  const sources = new Map<Element, () => Source>();
  // What was added, to take off again: binding twice (the page-load event
  // and the first run can both fire) must leave one working set.
  const undo: (() => void)[] = [];

  for (const scroll of prose.querySelectorAll<HTMLElement>("figure.diagram .diagram-scroll")) {
    const figure = scroll.closest("figure")!;
    if (figure.dataset[BOUND] || !scroll.querySelector("svg")) continue;
    figure.dataset[BOUND] = "1";
    figure.classList.add("has-viewer");
    const open = expandButton("view diagram full screen");
    figure.append(open);
    undo.push(() => {
      open.remove();
      figure.classList.remove("has-viewer");
      delete figure.dataset[BOUND];
    });
    const caption = figure.querySelector("figcaption")?.textContent?.trim() ?? "";
    sources.set(scroll, () => ({ kind: "diagram", scroll, caption, trigger: open }));
    sources.set(open, () => ({ kind: "diagram", scroll, caption, trigger: open }));
  }

  // An inline-block wrapper as wide as the image, for the button to sit on
  // a row under it, at its right edge, without changing the line the image
  // is on or the space round it beyond that row.
  const withButton = (img: HTMLImageElement, label: string): HTMLButtonElement => {
    const wrap = document.createElement("span");
    wrap.className = "has-viewer viewer-wrap";
    img.replaceWith(wrap);
    wrap.append(img);
    const open = expandButton(label);
    wrap.append(open);
    undo.push(() => wrap.replaceWith(img));
    return open;
  };

  let live = true;
  const addImage = (img: HTMLImageElement) => {
    if (!live || img.dataset[BOUND]) return;
    const drawing = img.classList.contains("excalidraw");
    if (!drawing) {
      // A decorative picture (alt="") has nothing to read at size, and a
      // tiny one (under 200px both ways, an icon) nothing to see: neither
      // gets the viewer. The size comes from the width and height the
      // publisher writes, or from the file once it has loaded.
      if (img.getAttribute("alt")?.trim() === "") return;
      const w = Number(img.getAttribute("width")) || img.naturalWidth;
      const h = Number(img.getAttribute("height")) || img.naturalHeight;
      if (!w || !h) {
        if (!img.complete) img.addEventListener("load", () => addImage(img), { once: true });
        return;
      }
      if (w < MIN_PHOTO && h < MIN_PHOTO) return;
    }
    img.dataset[BOUND] = "1";
    const alt = img.alt.trim();
    const caption = img.closest("figure")?.querySelector("figcaption")?.textContent?.trim() || alt;
    // The image's alt text goes in the button's name when it's short enough
    // to hear in passing; a long one is read with the image itself.
    const label = drawing
      ? "view drawing full screen"
      : alt && alt.length <= 80 ? `view image full screen: ${alt}` : "view image full screen";
    const trigger = withButton(img, label);
    img.classList.add("can-view");
    undo.push(() => {
      img.classList.remove("can-view");
      delete img.dataset[BOUND];
    });
    const source = () => ({ kind: "image" as const, img, caption, trigger });
    sources.set(trigger, source);
    sources.set(img, source);
  };
  // Pictures in a link go where the link goes, so they're left alone.
  for (const img of prose.querySelectorAll<HTMLImageElement>("img")) if (!img.closest("a")) addImage(img);


  const onClick = (e: MouseEvent) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const t = e.target instanceof Element ? e.target : null;
    const hit = t && [...sources.keys()].find((el) => el.contains(t));
    if (!hit) return;
    e.preventDefault();
    const source = sources.get(hit)!();
    // Opened by a click on the drawing, focus still comes back to its button.
    // A button pressed with Enter or Space clicks with detail 0.
    viewer.open(source, e.detail > 0);
  };
  prose.addEventListener("click", onClick);

  const viewer = createViewer();

  return () => {
    live = false;
    prose.removeEventListener("click", onClick);
    viewer.destroy();
    for (const f of undo.reverse()) f();
  };
}

/** The dialog, made on first use. */
function createViewer() {
  let dialog: HTMLDialogElement | null = null;
  let parts: ReturnType<typeof build> | null = null;

  // State for the drawing that's open.
  let source: Source | null = null;
  let restore: (() => void) | null = null;
  let size: Size = { w: 1, h: 1 };
  let maxFit = Infinity;
  let fit = 1;
  let view: View = { scale: 1, x: 0, y: 0 };
  let fitted = true; // still at fit, so a resize refits rather than clamps
  let closing = false;
  /** Whether the open or close at hand was done with a pointer. */
  let byPointer = false;
  let resize: ResizeObserver | null = null;
  let easeTimer: ReturnType<typeof setTimeout> | undefined;

  function build() {
    const d = document.createElement("dialog");
    d.className = "viewer";

    const bar = document.createElement("div");
    bar.className = "viewer-bar";
    const caption = document.createElement("p");
    caption.className = "viewer-caption";

    const tools = document.createElement("div");
    tools.className = "viewer-tools";
    const zoom = document.createElement("div");
    zoom.className = "viewer-zoom";
    zoom.setAttribute("role", "group");
    zoom.setAttribute("aria-label", "Zoom");
    const out = button("viewer-btn", "Zoom out", icon(ICONS.minus));
    const reset = button("viewer-btn viewer-fit", "Fit to screen", "100%");
    const inn = button("viewer-btn", "Zoom in", icon(ICONS.plus));
    zoom.append(out, reset, inn);
    const full = button("viewer-btn", "Fill the screen", icon(ICONS.expand));
    full.hidden = !document.fullscreenEnabled; // iOS Safari has none
    const close = button("viewer-btn viewer-close", "Close", icon(ICONS.close));
    tools.append(zoom, full, close);
    bar.append(caption, tools);

    const stage = document.createElement("div");
    stage.className = "viewer-stage";
    // Focus lands here when a pointer opened the viewer, so the keys still
    // zoom and pan; not a tab stop.
    stage.tabIndex = -1;
    const content = document.createElement("div");
    content.className = "viewer-content";
    stage.append(content);

    d.append(bar, stage);
    return { d, caption, out, reset, inn, full, close, stage, content };
  }

  function stageSize(): Size {
    return { w: parts!.stage.clientWidth, h: parts!.stage.clientHeight };
  }

  function apply(next: View, ease = false) {
    const p = parts!;
    view = clampPan(next, size, stageSize());
    clearTimeout(easeTimer);
    const easing = ease && !reduced();
    p.content.classList.toggle("is-easing", easing);
    if (easing) easeTimer = setTimeout(() => p.content.classList.remove("is-easing"), token("--dur-2", 220) + 20);
    p.content.style.width = `${size.w * view.scale}px`;
    p.content.style.height = `${size.h * view.scale}px`;
    p.content.style.transform = `translate(${view.x}px, ${view.y}px)`;
    const pc = percent(view.scale);
    p.reset.textContent = pc;
    p.reset.setAttribute("aria-label", `Fit to screen (now ${pc})`);
  }

  function refit(ease = false) {
    const stage = stageSize();
    fit = fitScale(size, stage, undefined, maxFit);
    fitted = true;
    apply(fitView(size, stage, fit), ease);
  }

  /** A wheel turn or a trackpad pinch: by a factor, about the pointer. */
  function zoomBy(factor: number, px: number, py: number) {
    fitted = false;
    apply(zoomAt(view, view.scale * factor, px, py, fit));
  }

  /** A + or - press, or its button: to the next level, about the middle. */
  function step(dir: 1 | -1) {
    const s = stageSize();
    zoomTo(stepScale(view.scale, dir, fit), s.w / 2, s.h / 2, true);
  }

  function zoomTo(scale: number, px: number, py: number, ease = false) {
    fitted = Math.abs(scale - fit) < 1e-6;
    if (fitted) return refit(ease);
    apply(zoomAt(view, scale, px, py, fit), ease);
  }

  function pan(dx: number, dy: number) {
    fitted = false;
    apply({ ...view, x: view.x + dx, y: view.y + dy });
  }

  /** A point in the stage's coordinates. */
  function local(e: { clientX: number; clientY: number }) {
    const r = parts!.stage.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  }

  // ---- pointers: drag to pan, two fingers to pinch, tap twice to zoom,
  // tap outside the drawing to close

  const pointers = new Map<number, { x: number; y: number }>();
  let dragFrom: { x: number; y: number; view: View } | null = null;
  let pinch: { from: { x: number; y: number }; dist: number; view: View } | null = null;
  let moved = false;
  let lastTap: { t: number; x: number; y: number } | null = null;

  const mid = () => {
    const [a, b] = [...pointers.values()];
    return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2, dist: Math.hypot(a.x - b.x, a.y - b.y) || 1 };
  };
  const startGesture = () => {
    if (pointers.size >= 2) {
      const m = mid();
      pinch = { from: { x: m.x, y: m.y }, dist: m.dist, view };
      dragFrom = null;
    } else if (pointers.size === 1) {
      const [p] = pointers.values();
      dragFrom = { x: p.x, y: p.y, view };
      pinch = null;
    } else {
      dragFrom = pinch = null;
    }
  };

  function onPointerDown(e: PointerEvent) {
    if (e.pointerType === "mouse" && e.button !== 0) return;
    parts!.stage.setPointerCapture(e.pointerId);
    if (!pointers.size) moved = false;
    pointers.set(e.pointerId, local(e));
    startGesture();
  }

  function onPointerMove(e: PointerEvent) {
    if (!pointers.has(e.pointerId)) return;
    const p = local(e);
    pointers.set(e.pointerId, p);
    if (pinch && pointers.size >= 2) {
      const m = mid();
      moved = true;
      fitted = false;
      apply(pinchView(pinch.view, pinch.from, m, m.dist / pinch.dist, fit));
    } else if (dragFrom) {
      const dx = p.x - dragFrom.x, dy = p.y - dragFrom.y;
      if (!moved && Math.hypot(dx, dy) < 4) return; // a tap that wobbled
      moved = true;
      parts!.stage.classList.add("is-dragging");
      fitted = false;
      apply({ ...dragFrom.view, x: dragFrom.view.x + dx, y: dragFrom.view.y + dy });
    }
  }

  function onPointerUp(e: PointerEvent) {
    if (!pointers.has(e.pointerId)) return;
    const p = local(e);
    pointers.delete(e.pointerId);
    startGesture(); // lifting one of two fingers carries on as a drag
    if (pointers.size) return;
    parts!.stage.classList.remove("is-dragging");
    if (moved || e.type === "pointercancel") return;

    // By where it landed, not e.target: the stage has captured the pointer,
    // so every event is addressed to the stage itself.
    const onDrawing = p.x >= view.x && p.x <= view.x + size.w * view.scale && p.y >= view.y && p.y <= view.y + size.h * view.scale;
    if (!onDrawing) {
      lastTap = null;
      close(true);
      return;
    }
    const now = e.timeStamp;
    if (lastTap && now - lastTap.t < 320 && Math.hypot(p.x - lastTap.x, p.y - lastTap.y) < 24) {
      lastTap = null;
      zoomTo(toggleScale(view.scale, fit), p.x, p.y, true);
    } else {
      lastTap = { t: now, x: p.x, y: p.y };
    }
  }

  function onWheel(e: WheelEvent) {
    e.preventDefault();
    const p = local(e);
    // A sideways scroll pans; anything else (and every pinch) zooms.
    if (!e.ctrlKey && Math.abs(e.deltaX) > Math.abs(e.deltaY)) {
      pan(-e.deltaX, 0);
      return;
    }
    zoomBy(wheelFactor(e.deltaY, e.deltaMode, e.ctrlKey), p.x, p.y);
  }

  function onKey(e: KeyboardEvent) {
    if (e.ctrlKey || e.metaKey || e.altKey) return; // the browser's own zoom
    const stride = e.shiftKey ? 192 : 48;
    const keys: Record<string, () => void> = {
      "+": () => step(1),
      "=": () => step(1),
      "-": () => step(-1),
      "_": () => step(-1),
      "0": () => refit(true),
      ArrowLeft: () => pan(stride, 0),
      ArrowRight: () => pan(-stride, 0),
      ArrowUp: () => pan(0, stride),
      ArrowDown: () => pan(0, -stride),
    };
    const run = keys[e.key];
    if (!run) return;
    e.preventDefault();
    run();
  }

  function ensure() {
    if (dialog?.isConnected) return;
    parts = build();
    dialog = parts.d;
    document.body.append(dialog);
    const p = parts;
    p.out.addEventListener("click", () => step(-1));
    p.inn.addEventListener("click", () => step(1));
    p.reset.addEventListener("click", () => refit(true));
    p.close.addEventListener("click", (e) => close(e.detail > 0));
    p.full.addEventListener("click", () => {
      if (document.fullscreenElement) void document.exitFullscreen();
      else void dialog!.requestFullscreen().catch(() => {});
    });
    p.stage.addEventListener("pointerdown", onPointerDown);
    p.stage.addEventListener("pointermove", onPointerMove);
    p.stage.addEventListener("pointerup", onPointerUp);
    p.stage.addEventListener("pointercancel", onPointerUp);
    p.stage.addEventListener("wheel", onWheel, { passive: false });
    // Safari's own pinch gesture would zoom the page underneath.
    p.stage.addEventListener("gesturestart", (e) => e.preventDefault());
    dialog.addEventListener("keydown", onKey);
    // Esc: close with the same fade as the button. A key, so the expand
    // button gets its ring back.
    dialog.addEventListener("cancel", (e) => {
      e.preventDefault();
      close(false);
    });
    dialog.addEventListener("close", cleanup);
    document.addEventListener("fullscreenchange", onFullscreen);
  }

  function onFullscreen() {
    if (!parts) return;
    const on = document.fullscreenElement === dialog;
    const label = on ? "Leave full screen" : "Fill the screen";
    parts.full.replaceChildren(icon(on ? ICONS.shrink : ICONS.expand));
    parts.full.setAttribute("aria-label", label);
    parts.full.title = label;
    parts.full.setAttribute("aria-pressed", String(on));
  }

  function open(next: Source, pointer = false) {
    ensure();
    if (dialog!.open) return;
    const p = parts!;
    source = next;
    byPointer = pointer;
    closing = false;
    lastTap = null;

    if (next.kind === "diagram") {
      // Hold the figure's height while its drawings are away, so nothing
      // on the page moves underneath.
      const { scroll } = next;
      const drawings = [...scroll.children] as HTMLElement[];
      const svgs = drawings.flatMap((d) => [...d.querySelectorAll<SVGSVGElement>(":scope > svg")]);
      const visible = drawings.find((d) => d.offsetParent !== null)?.querySelector("svg") ?? svgs[0];
      size = svgSize(visible);
      maxFit = Infinity;
      scroll.style.minHeight = `${scroll.offsetHeight}px`;
      const styles = svgs.map((s) => s.getAttribute("style"));
      for (const s of svgs) {
        s.style.width = "100%";
        s.style.height = "100%";
        s.style.maxWidth = "none";
        s.style.minWidth = "0";
      }
      p.content.replaceChildren(...drawings);
      restore = () => {
        svgs.forEach((s, i) => (styles[i] === null ? s.removeAttribute("style") : s.setAttribute("style", styles[i]!)));
        scroll.append(...drawings);
        scroll.style.minHeight = "";
      };
    } else {
      const { img } = next;
      const big = new Image();
      big.src = img.currentSrc || img.src; // the full-size file, not a thumbnail
      big.alt = img.alt;
      big.draggable = false;
      big.decoding = "async";
      const drawing = img.classList.contains("excalidraw");
      if (drawing) big.className = "excalidraw";
      size = imageSize(img);
      // A photo isn't enlarged past its own pixels; a drawing (SVG) is.
      maxFit = drawing ? Infinity : 1;
      if (!big.complete) {
        big.addEventListener("load", () => {
          if (source?.kind !== "image" || !big.isConnected) return;
          size = imageSize(big);
          fitted ? refit() : apply(view);
        }, { once: true });
      }
      p.content.replaceChildren(big);
      restore = null;
    }

    p.caption.textContent = next.caption;
    p.caption.title = next.caption;
    p.caption.hidden = !next.caption;
    const what = next.kind === "diagram" || (next.kind === "image" && next.img.classList.contains("excalidraw")) ? "Diagram" : "Image";
    dialog!.setAttribute("aria-label", next.caption ? `${what}: ${next.caption}` : what);

    // The page underneath doesn't scroll while the viewer is up.
    document.documentElement.classList.add("viewer-lock");
    dialog!.showModal();
    if (pointer) quietFocus(p.stage);
    else p.close.focus();
    refit();
    resize = new ResizeObserver(() => (fitted ? refit() : apply(view)));
    resize.observe(p.stage);
    onFullscreen();
    if (!reduced()) {
      const easing = getComputedStyle(document.documentElement).getPropertyValue("--ease-out").trim() || "ease-out";
      dialog!.animate([{ opacity: 0 }, { opacity: 1 }], { duration: token("--dur-2", 220), easing });
    }
  }

  function close(pointer: boolean) {
    if (!dialog?.open || closing) return;
    closing = true;
    byPointer = pointer;
    if (document.fullscreenElement === dialog) void document.exitFullscreen().catch(() => {});
    if (reduced()) return dialog.close();
    const easing = getComputedStyle(document.documentElement).getPropertyValue("--ease-in").trim() || "ease-in";
    const a = dialog.animate([{ opacity: 1 }, { opacity: 0 }], { duration: token("--dur-exit", 150), easing, fill: "forwards" });
    a.finished.then(() => dialog?.close(), () => dialog?.close()).finally(() => a.cancel());
  }

  function cleanup() {
    resize?.disconnect();
    resize = null;
    clearTimeout(easeTimer);
    pointers.clear();
    dragFrom = pinch = null;
    restore?.();
    restore = null;
    parts?.content.replaceChildren();
    document.documentElement.classList.remove("viewer-lock");
    const trigger = source?.trigger;
    source = null;
    closing = false;
    if (!trigger?.isConnected) return;
    if (byPointer) quietFocus(trigger);
    else trigger.focus({ preventScroll: true });
  }

  function destroy() {
    if (dialog?.open) dialog.close(); // runs cleanup, putting drawings back
    document.removeEventListener("fullscreenchange", onFullscreen);
    dialog?.remove();
    dialog = parts = null;
  }

  return { open, destroy };
}
