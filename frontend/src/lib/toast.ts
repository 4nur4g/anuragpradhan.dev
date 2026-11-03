// Passing messages, for what just happened: published, updated, couldn't
// save. They stack at the bottom of the screen and go after a few seconds
// (errors stay longer). Admin pages only; styled in styles/admin.css.

export interface Toast {
  kind?: "ok" | "warn" | "error";
  title: string;
  detail?: string;
  link?: { href: string; label: string };
}

const KEY = "toast";

function region(): HTMLElement {
  // Recreated after a client-side navigation replaces the body.
  let el = document.querySelector<HTMLElement>("body > .toasts");
  if (!el) {
    el = document.createElement("div");
    el.className = "toasts";
    document.body.append(el);
  }
  return el;
}

export function toast({ kind = "ok", title, detail, link }: Toast): void {
  const el = document.createElement("div");
  el.className = "toast";
  el.dataset.kind = kind;
  el.setAttribute("role", kind === "error" ? "alert" : "status");
  const text = document.createElement("div");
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
    a.dataset.astroReload = "";
    el.append(a);
  }
  const close = document.createElement("button");
  close.type = "button";
  close.className = "quiet";
  close.setAttribute("aria-label", "Dismiss");
  close.textContent = "✕";
  el.append(close);

  const dismiss = () => {
    el.classList.add("leaving");
    setTimeout(() => el.remove(), 200);
  };
  close.addEventListener("click", dismiss);
  // Hovering holds it, to read or to reach the link.
  let timer = setTimeout(dismiss, kind === "error" ? 12000 : 6000);
  el.addEventListener("mouseenter", () => clearTimeout(timer));
  el.addEventListener("mouseleave", () => { timer = setTimeout(dismiss, 3000); });
  region().append(el);
}

/** Shows a toast on the next page this tab loads: for saves that reload. */
export function toastNext(t: Toast): void {
  try { sessionStorage.setItem(KEY, JSON.stringify(t)); } catch {}
}

/** Shows the toast left by toastNext, if any. */
export function showPending(): void {
  let t: Toast | null = null;
  try {
    t = JSON.parse(sessionStorage.getItem(KEY) ?? "null");
    sessionStorage.removeItem(KEY);
  } catch {}
  if (t) toast(t);
}
