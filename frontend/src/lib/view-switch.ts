// The homepage's switch (pages/index.astro): Topics, Series, Most Recent. Each is
// a real link to a server-rendered page, so it all works without script.
// With script, a click fetches that page and swaps in its shelf and list
// ([data-views]) where they stand: no page load, no flash, and the window
// stays where it was. The address changes in place (replaceState), so the
// view survives a reload, a share, and Back from a post; switching views
// isn't a step of its own in the history, as a tab's isn't.
import { revealOpen } from "./shelf-scroll";

let pending: AbortController | undefined;

async function swap(link: HTMLAnchorElement) {
  const url = new URL(link.href);
  pending?.abort();
  const controller = (pending = new AbortController());
  const hadFocus = document.activeElement === link;
  try {
    const res = await fetch(url, { headers: { accept: "text/html" }, signal: controller.signal });
    if (!res.ok) throw new Error(String(res.status));
    const doc = new DOMParser().parseFromString(await res.text(), "text/html");
    const next = doc.querySelector<HTMLElement>("[data-views]");
    const here = document.querySelector<HTMLElement>("[data-views]");
    if (!next || !here || controller.signal.aborted) throw new Error("no views");
    // Where the window is, kept: scroll anchoring would otherwise move it
    // to make up for the old shelf leaving.
    const y = scrollY;
    here.replaceWith(document.adoptNode(next));
    scrollTo({ top: y, behavior: "instant" });
    // Keep the router's own state (its index and scroll), only the address changes.
    history.replaceState(history.state, "", url.href);
    revealOpen(next);
    if (hadFocus) next.querySelector<HTMLElement>(`.view-switch [data-view="${link.dataset.view}"]`)?.focus();
  } catch (err) {
    if (controller.signal.aborted) return;
    // Whatever went wrong, the link still goes where it says.
    location.assign(url.href);
  }
}

export function bindViewSwitch() {
  // Capture: ahead of ClientRouter, which would load the whole page.
  document.addEventListener("click", (e) => {
    const link = e.target instanceof Element ? e.target.closest<HTMLAnchorElement>(".view-switch a") : null;
    if (!link || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    if (link.getAttribute("aria-current")) return;
    // Mark it at once; the swap brings the rest.
    for (const a of link.parentElement!.querySelectorAll("a")) a.toggleAttribute("aria-current", false);
    link.setAttribute("aria-current", "page");
    void swap(link);
  }, true);
}
