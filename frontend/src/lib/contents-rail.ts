// The contents of a long post (pages/blog/[slug].astro): one list, which
// global.css shows as a collapsible box at the top of the post, or from
// 1180px as a rail in the margin beside the text. For the rail it's opened,
// and the section being read gets aria-current: its heading is the last one
// above a line 30% down the window. An observer, not a scroll handler, so
// scrolling does no layout reads. Its band runs from far above the page down
// to that line, so "intersecting" means "above the line", and a jump past a
// heading still changes its state.
//
// The highlight is one indicator on the rail's track that slides to the
// active item and takes its height. Clicking an item sends the indicator
// straight there and holds it while the page scrolls, rather than stepping
// through every section passed on the way; the observer takes over again
// when the scroll ends.

/** The last heading above the reading line, or -1 before the first. */
export function activeIndex(above: readonly boolean[]): number {
  return above.lastIndexOf(true);
}

/** Where the indicator goes: the item's top and height, in the track's
 *  coordinates (both whole pixels, so the bar never blurs). */
export function indicatorBox(
  item: { top: number; height: number },
  track: { top: number; scrollTop: number },
): { y: number; h: number } {
  return { y: Math.round(item.top - track.top + track.scrollTop), h: Math.max(1, Math.round(item.height)) };
}

/** How the indicator is drawn: a 1px bar moved and stretched, so only
 *  transform changes (no layout). */
export function indicatorTransform(box: { y: number; h: number }): string {
  return `translateY(${box.y}px) scaleY(${box.h})`;
}

/** The settle overshoots by a share of the distance (4.3% for the near
 *  curve), so a long move would visibly bounce. Past this many pixels the
 *  indicator takes the gentler curve (1.25%): about 3px at most either way. */
export const FAR_PX = 72;

/** Which curve a move takes, by how far the indicator travels. */
export function settleFor(from: { y: number } | null, to: { y: number }): "near" | "far" {
  return from && Math.abs(to.y - from.y) > FAR_PX ? "far" : "near";
}

/** How long, after a click, to wait for a scroll that never starts (already
 *  there, or the page can't scroll that far), and how quiet the page must be
 *  before a scroll counts as over where `scrollend` isn't supported. */
export const SCROLL_START_MS = 300;
export const SCROLL_QUIET_MS = 150;

/** Binds the contents box on the page, if there is one; returns the
 *  unbinding, for the next ClientRouter navigation. */
export function bindContents(doc: Document = document): () => void {
  const box = doc.querySelector<HTMLDetailsElement>("details.contents");
  const list = box?.querySelector("ol");
  if (!box || !list) return () => {};
  const win = doc.defaultView!;
  const cleanups: (() => void)[] = [];
  const on = (el: EventTarget, type: string, fn: (e: any) => void, opts?: AddEventListenerOptions) => {
    el.addEventListener(type, fn, opts);
    cleanups.push(() => el.removeEventListener(type, fn, opts));
  };

  const wide = win.matchMedia("(min-width: 1180px)");
  const reduce = win.matchMedia("(prefers-reduced-motion: reduce)");
  box.open = wide.matches;
  on(wide, "change", () => { box.open = wide.matches; place(false); });

  const links = [...box.querySelectorAll<HTMLAnchorElement>('a[href^="#"]')];
  const heads = links.map((a) => doc.getElementById(decodeURIComponent(a.hash.slice(1))));
  /** The outline's dashes, one per link (the wide screen's rail at rest). */
  const ticks = [...box.querySelectorAll<HTMLElement>(".contents-tick")];

  // Opening the outline's panel brings the current item into its view,
  // centred, when the list is taller than the panel.
  const reveal = () => {
    const a = links[current];
    if (!a || list.scrollHeight <= list.clientHeight) return;
    const top = a.getBoundingClientRect().top - list.getBoundingClientRect().top + list.scrollTop;
    list.scrollTop = top - list.clientHeight / 2 + a.offsetHeight / 2;
  };
  on(box, "mouseenter", reveal);
  on(box, "focusin", reveal);

  const bar = doc.createElement("span");
  bar.className = "contents-indicator";
  bar.setAttribute("aria-hidden", "true");
  box.append(bar);
  box.classList.add("has-indicator");
  cleanups.push(() => { bar.remove(); box.classList.remove("has-indicator"); });

  let current = -1;
  /** The item a click sent us to, held until its scroll ends. */
  let held: number | null = null;
  /** Where the indicator is now. */
  let at: { y: number; h: number } | null = null;

  /** Moves the indicator to the current item; `animate` false jumps. */
  const place = (animate = true) => {
    const a = links[current];
    if (!a || !wide.matches) {
      bar.style.opacity = "0";
      at = null;
      return;
    }
    const r = a.getBoundingClientRect();
    const t = box.getBoundingClientRect();
    const to = indicatorBox({ top: r.top, height: r.height }, { top: t.top, scrollTop: box.scrollTop });
    if (!animate) bar.classList.add("is-placing");
    bar.classList.toggle("is-far", settleFor(at, to) === "far");
    bar.style.transform = indicatorTransform(to);
    bar.style.opacity = "1";
    at = to;
    if (!animate) {
      void bar.offsetWidth; // commit the jump before transitions return
      bar.classList.remove("is-placing");
    }
  };

  const select = (i: number) => {
    if (i === current) return;
    const first = current === -1;
    current = i;
    links.forEach((a, j) => (j === i ? a.setAttribute("aria-current", "true") : a.removeAttribute("aria-current")));
    ticks.forEach((t, j) => t.classList.toggle("is-current", j === i));
    place(!first); // appearing, it's placed, not flown in from the top
  };

  const above = heads.map(() => false);
  const spy = new IntersectionObserver((entries) => {
    for (const e of entries) {
      const i = heads.indexOf(e.target as HTMLElement);
      if (i >= 0) above[i] = e.isIntersecting;
    }
    if (held === null) select(activeIndex(above));
  }, { rootMargin: "1000000px 0px -70% 0px" });
  heads.forEach((h) => h && spy.observe(h));
  cleanups.push(() => spy.disconnect());

  // A click holds the indicator on its item until the page stops moving.
  let timer: ReturnType<typeof setTimeout> | undefined;
  const release = () => {
    held = null;
    clearTimeout(timer);
    win.removeEventListener("scroll", onScroll);
    win.removeEventListener("scrollend", release);
  };
  const onScroll = () => {
    clearTimeout(timer);
    timer = setTimeout(release, SCROLL_QUIET_MS);
  };
  cleanups.push(release);
  on(box, "click", (e: MouseEvent) => {
    const a = (e.target as Element).closest?.<HTMLAnchorElement>('a[href^="#"]');
    const i = a ? links.indexOf(a) : -1;
    const head = heads[i];
    if (!a || i < 0 || !head || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    // Handled here, not by ClientRouter: a smooth scroll, with the URL
    // updated in place.
    e.preventDefault();
    release();
    held = i;
    select(i);
    win.addEventListener("scroll", onScroll, { passive: true });
    if ("onscrollend" in win) win.addEventListener("scrollend", release, { once: true });
    timer = setTimeout(release, SCROLL_START_MS);
    win.history.replaceState(win.history.state, "", a.hash);
    if (!head.hasAttribute("tabindex")) head.setAttribute("tabindex", "-1");
    head.focus({ preventScroll: true });
    head.scrollIntoView({ behavior: reduce.matches ? "auto" : "smooth", block: "start" });
  });

  // Items move when the rail reflows: a resize, or the fonts arriving.
  const ro = new ResizeObserver(() => place(false));
  ro.observe(list);
  cleanups.push(() => ro.disconnect());
  let live = true;
  cleanups.push(() => { live = false; });
  const onFonts = () => { if (live) place(false); };
  doc.fonts?.ready.then(onFonts);
  if (doc.fonts) on(doc.fonts, "loadingdone", onFonts);

  return () => cleanups.forEach((c) => c());
}
