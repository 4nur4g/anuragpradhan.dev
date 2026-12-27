/** Pointing at a cover, or tabbing to it, plays its drawing (.art) once
 *  through, even if the pointer leaves early; then it can play again. What
 *  each drawing does is in art-motion.ts, fetched the first time it's needed. */
const LENGTH = 1900; // ms, the same for every drawing

export function playArt(links: string): void {
  document.addEventListener("astro:page-load", () => {
    for (const link of document.querySelectorAll<HTMLAnchorElement>(links)) {
      const art = link.querySelector<SVGElement>(".art");
      if (!art) continue;
      let playing = false;
      const play = async () => {
        if (playing || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
        playing = true;
        const { MOTIONS } = await import("./art-motion");
        const still = art.innerHTML;
        const moment = MOTIONS[Number(art.dataset.drawing)];
        const paths: SVGPathElement[] = [];
        art.replaceChildren();
        const start = performance.now();
        const frame = (now: number) => {
          const p = Math.min(1, Math.max(0, (now - start) / LENGTH));
          if (p === 1 || !art.isConnected) {
            art.innerHTML = still;
            playing = false;
            return;
          }
          moment(p).forEach((d, i) => {
            paths[i] ??= art.appendChild(document.createElementNS("http://www.w3.org/2000/svg", "path"));
            paths[i].setAttribute("d", d);
          });
          requestAnimationFrame(frame);
        };
        frame(start);
      };
      link.addEventListener("pointerenter", (e) => { if (e.pointerType === "mouse") play(); });
      link.addEventListener("focus", () => { if (link.matches(":focus-visible")) play(); });
    }
  });
}
