// Passing messages, for what just happened: published, updated, couldn't
// save. They stack at the bottom of the screen and go after a few seconds
// (errors stay longer). Admin pages only; styled in styles/admin.css.
import { token } from "./motion";

export interface Toast {
  kind?: "ok" | "warn" | "error";
  title: string;
  detail?: string;
  link?: { href: string; label: string };
}

const KEY = "toast";

/**
 * The live region toasts go in. Screen readers announce what's added to a
 * region that already exists, not one that arrives with its message, so
 * pages call this on load (showPending does). Recreated after a
 * client-side navigation replaces the body.
 */
export function region(): HTMLElement {
  let el = document.querySelector<HTMLElement>("body > .toasts");
  if (!el) {
    el = document.createElement("div");
    el.className = "toasts";
    el.setAttribute("aria-live", "polite");
    document.body.append(el);
  }
  return el;
}

export function toast({ kind = "ok", title, detail, link }: Toast): void {
  const el = document.createElement("div");
  el.className = "toast";
  el.dataset.kind = kind;
  // Errors interrupt; the rest wait their turn (the region is polite).
  if (kind === "error") el.setAttribute("role", "alert");
  const text = document.createElement("p");
  const t = document.createElement("strong");
  t.textContent = title;
  text.append(t);
  if (detail) {
    const d = document.createElement("span");
    d.textContent = detail;
    text.append(d);
  }
  el.append(text);
  if (link) {
    const a = document.createElement("a");
    a.href = link.href;
    a.textContent = link.label;
    a.className = "quiet";
    a.dataset.astroReload = "";
    el.append(a);
  }
  const close = document.createElement("button");
  close.type = "button";
  close.className = "quiet";
  close.setAttribute("aria-label", "Dismiss");
  close.textContent = "✕";
  el.append(close);

  // Always goes: a pointer resting where the toast appears (Chrome counts
  // that as entering it) mustn't hold it open. Moving over it, to reach the
  // link, keeps it a moment past the last move; keyboard focus inside it
  // keeps it until focus leaves.
  const until = Date.now() + (kind === "error" ? 12000 : 6000);
  let last = 0;
  const dismiss = () => {
    clearInterval(tick);
    el.classList.add("leaving");
    setTimeout(() => el.remove(), token("--dur-exit", 150));
  };
  const tick = setInterval(() => {
    if (!el.isConnected) return clearInterval(tick);
    if (el.contains(document.activeElement)) return void (last = Date.now());
    if (Date.now() >= Math.max(until, last + 2000)) dismiss();
  }, 250);
  el.addEventListener("pointermove", () => { last = Date.now(); });
  close.addEventListener("click", dismiss);
  region().append(el);
}

/** Shows a toast on the next page this tab loads: for saves that reload. */
export function toastNext(t: Toast): void {
  try { sessionStorage.setItem(KEY, JSON.stringify(t)); } catch {}
}

/** Shows the toast left by toastNext, if any. */
export function showPending(): void {
  region();
  let t: Toast | null = null;
  try {
    t = JSON.parse(sessionStorage.getItem(KEY) ?? "null");
    sessionStorage.removeItem(KEY);
  } catch {}
  // A beat after the region, so it's there to be announced into.
  if (t) setTimeout(() => toast(t), 150);
}
