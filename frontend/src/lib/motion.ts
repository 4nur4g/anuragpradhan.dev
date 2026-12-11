// Motion from script, on the same tokens as the CSS (global.css, :root):
// durations are read from the custom properties, so there's one place to
// change them, and nothing moves under reduced motion.

/** A CSS time ("150ms", "0.15s") in milliseconds; `fallback` if it isn't one. */
export function parseMs(value: string, fallback: number): number {
  const m = /^\s*(-?[\d.]+)(ms|s)\s*$/.exec(value);
  if (!m) return fallback;
  const n = parseFloat(m[1]) * (m[2] === "s" ? 1000 : 1);
  return Number.isFinite(n) && n >= 0 ? n : fallback;
}

/** A duration token's value, e.g. token("--dur-exit", 150). */
export function token(name: string, fallback: number): number {
  return parseMs(getComputedStyle(document.documentElement).getPropertyValue(name), fallback);
}

const reduced = () => matchMedia("(prefers-reduced-motion: reduce)").matches;

/** Replaces an element's text, crossfading to the new text: a status line
 *  that says what just happened ("saved", "unpublished changes"). The same
 *  text again does nothing, so repeated calls don't flicker. */
export function swapText(el: HTMLElement, text: string): void {
  if (el.textContent === text) return;
  el.textContent = text;
  if (reduced() || !el.animate) return;
  const easing = getComputedStyle(document.documentElement).getPropertyValue("--ease-out").trim() || "ease-out";
  el.animate([{ opacity: 0.2 }, { opacity: 1 }], { duration: token("--dur-exit", 150), easing });
}
