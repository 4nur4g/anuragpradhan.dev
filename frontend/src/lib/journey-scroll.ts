/** /about's journey, a timeline that scrolls sideways. The scrolling is the
 *  browser's own; this adds the arrows, and the line that fills in behind you
 *  (--done, in px) with the squares it has passed. */
export function bindJourney(): void {
  document.addEventListener("astro:page-load", () => {
    const track = document.querySelector<HTMLElement>(".timeline");
    const [back, on] = document.querySelectorAll<HTMLButtonElement>(".journey-arrows button");
    if (!track || !on) return;
    const entries = [...track.querySelectorAll<HTMLElement>(".timeline-entry")];
    const starts = () => entries.map((e) => e.offsetLeft - entries[0].offsetLeft);
    // Room after the last entry, so the end of the scroll lands on the start
    // of an entry instead of cutting one through.
    const fit = () => {
      const last = entries[entries.length - 1];
      last.style.paddingRight = "";
      const most = track.scrollWidth - track.clientWidth;
      const stop = starts().find((x) => x >= most - 1);
      if (most > 0 && stop !== undefined) last.style.paddingRight = `${Math.max(0, stop - most)}px`;
      update();
    };
    const update = () => {
      const most = track.scrollWidth - track.clientWidth;
      const at = most > 0 ? Math.min(1, Math.max(0, track.scrollLeft / most)) : 1;
      const done = at * track.scrollWidth;
      track.style.setProperty("--done", `${done}px`);
      starts().forEach((x, i) => entries[i].classList.toggle("past", x <= done));
      back.disabled = track.scrollLeft < 2;
      on.disabled = track.scrollLeft > most - 2;
      // What's left on the right, which fades out.
      track.style.setProperty("--more", `${Math.min(96, Math.max(0, most - track.scrollLeft))}px`);
    };
    const go = (left: number | undefined) => {
      const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
      if (left !== undefined) track.scrollTo({ left, behavior: still ? "auto" : "smooth" });
    };
    on.addEventListener("click", () => go(starts().find((x) => x > track.scrollLeft + 8)));
    back.addEventListener("click", () => go(starts().findLast((x) => x < track.scrollLeft - 8)));
    track.addEventListener("scroll", update, { passive: true });
    // Gone with the page: it watches only this page's track.
    new ResizeObserver(fit).observe(track);
    document.fonts.ready.then(fit);
  });
}
