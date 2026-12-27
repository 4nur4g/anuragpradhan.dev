import { navigate } from "astro:transitions/client";
import { search, type Entry } from "./search";

// The command menu: ⌘K, or the header's search button, on every page but the
// bare ones. A native modal dialog, so focus, Escape and the backdrop are the
// browser's; the list is a combobox's, moved through with the arrow keys
// while the input keeps the focus. Styles in styles/command-menu.css.

const PAGES: Entry[] = [
  { kind: "page", title: "Home", href: "/" },
  { kind: "page", title: "Writings", href: "/writings", text: "blog posts bookshelf archive" },
  { kind: "page", title: "Series", href: "/series" },
  { kind: "page", title: "Topics", href: "/tags", text: "tags" },
  { kind: "page", title: "About", href: "/about", text: "journey highlights bio" },
  { kind: "page", title: "Resume", href: "/resume", text: "cv work experience jobs hire" },
];
const THEME: Entry = { kind: "action", title: "Switch theme", href: "theme", text: "dark light mode colour color" };

// Tabler Icons v3 outline, MIT, as in ContactIcon.astro.
const ICONS: Record<Exclude<Entry["kind"], "post">, string[]> = {
  page: ["M14 3v4a1 1 0 0 0 1 1h4", "M17 21h-10a2 2 0 0 1 -2 -2v-14a2 2 0 0 1 2 -2h7l5 5v11a2 2 0 0 1 -2 2"],
  series: ["M12 4l-8 4l8 4l8 -4l-8 -4", "M4 12l8 4l8 -4", "M4 16l8 4l8 -4"],
  topic: ["M5 9l14 0", "M5 15l14 0", "M11 4l-4 16", "M17 4l-4 16"],
  link: ["M17 7l-10 10", "M8 7l9 0l0 9"],
  action: ["M12 3c.132 0 .263 0 .393 0a7.5 7.5 0 0 0 7.92 12.446a9 9 0 1 1 -8.313 -12.454z"],
};

let entries: Entry[] = [];
let loading: Promise<void> | undefined;
let dialog: HTMLDialogElement | undefined;
let input: HTMLInputElement, list: HTMLElement;
let at = 0;

const el = <K extends keyof HTMLElementTagNameMap>(tag: K, cls: string, text = "") => {
  const n = document.createElement(tag);
  n.className = cls;
  n.textContent = text;
  return n;
};

/** Once; again next time if it failed. Until then, the pages still work. */
const load = () => (loading ??= fetch("/search.json")
  .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
  .then((found: Entry[]) => { entries = found; if (dialog?.open) render(); })
  .catch(() => { loading = undefined; }));

function icon(entry: Entry): HTMLElement {
  const tile = el("span", "cmd-tile");
  if (entry.kind === "post") {
    tile.classList.add("cmd-book");
    if (entry.paper) tile.style.background = entry.paper;
    if (entry.art && entry.box) {
      tile.innerHTML = `<svg viewBox="${entry.box}" aria-hidden="true"><path d="${entry.art}"/></svg>`;
    }
  } else {
    tile.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true">${ICONS[entry.kind].map((d) => `<path d="${d}"/>`).join("")}</svg>`;
  }
  return tile;
}

const options = () => [...list.querySelectorAll<HTMLAnchorElement>(".cmd-item")];

function select(i: number, scroll = true) {
  const all = options();
  at = all.length ? (i + all.length) % all.length : 0;
  all.forEach((o, k) => o.setAttribute("aria-selected", String(k === at)));
  if (all[at]) input.setAttribute("aria-activedescendant", all[at].id);
  else input.removeAttribute("aria-activedescendant");
  if (!scroll) return;
  if (at === 0) list.scrollTop = 0; // with its heading
  else all[at]?.scrollIntoView({ block: "nearest" });
}

function render() {
  const query = input.value.trim();
  const groups: [string, Entry[]][] = query
    ? [["Results", search([...PAGES, ...entries, THEME], query)]]
    : [["Latest", entries.filter((e) => e.kind === "post").slice(0, 4)], ["Go to", PAGES], ["More", [THEME, ...entries.filter((e) => e.kind === "link")]]];
  let n = 0;
  list.replaceChildren(...groups.filter(([, found]) => found.length).map(([name, found]) => {
    const group = el("div", "cmd-group");
    group.setAttribute("role", "group");
    group.setAttribute("aria-label", name);
    const head = el("p", "label", name);
    head.setAttribute("aria-hidden", "true");
    group.append(head, ...found.map((entry) => {
      const a = el("a", "cmd-item");
      a.id = `cmd-${n++}`;
      a.href = entry.kind === "action" ? "#" : entry.href;
      a.tabIndex = -1;
      a.setAttribute("role", "option");
      a.dataset.kind = entry.kind;
      a.append(icon(entry), el("span", "cmd-title", entry.title), el("span", "cmd-note", entry.note ?? ""));
      return a;
    }));
    return group;
  }));
  if (n === 0) list.append(el("p", "cmd-empty", loading ? `Nothing found for “${query}”` : "Search couldn't load. Try again."));
  select(0);
}

function run(a: HTMLAnchorElement, newTab: boolean) {
  const { kind } = a.dataset, href = a.getAttribute("href")!;
  dialog!.close();
  if (kind === "action") document.querySelector<HTMLButtonElement>(".theme-toggle")?.click();
  else if (href.startsWith("mailto:")) location.href = href;
  else if (newTab || kind === "link") window.open(href, "_blank", "noopener");
  else navigate(href);
}

function build() {
  dialog = el("dialog", "cmd");
  dialog.setAttribute("aria-label", "Search the site");
  const box = el("div", "cmd-box"), bar = el("div", "cmd-bar");
  bar.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 10a7 7 0 1 0 14 0a7 7 0 1 0 -14 0"/><path d="M21 21l-6 -6"/></svg>`;
  input = el("input", "cmd-input");
  Object.assign(input, { type: "text", placeholder: "Search posts, topics, pages", autocomplete: "off", spellcheck: false });
  for (const [k, v] of Object.entries({ role: "combobox", "aria-expanded": "true", "aria-controls": "cmd-list", "aria-autocomplete": "list", "aria-label": "Search", enterkeyhint: "go" })) input.setAttribute(k, v);
  const esc = el("button", "cmd-esc", "esc");
  esc.type = "button";
  esc.setAttribute("aria-label", "Close search");
  esc.addEventListener("click", () => dialog!.close());
  bar.append(input, esc);
  list = el("div", "cmd-list");
  list.id = "cmd-list";
  list.setAttribute("role", "listbox");
  list.setAttribute("aria-label", "Results");
  box.append(bar, list);
  dialog.append(box);

  input.addEventListener("input", render);
  dialog.addEventListener("keydown", (e) => {
    if (e.isComposing) return;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); select(at + (e.key === "ArrowDown" ? 1 : -1)); }
    else if (e.key === "Enter" && e.target === input) { e.preventDefault(); const a = options()[at]; if (a) run(a, e.metaKey || e.ctrlKey); }
  });
  // mousemove, not mouseover: scrolling the list under a still pointer
  // mustn't take the selection from the arrow keys.
  list.addEventListener("mousemove", (e) => {
    const i = options().indexOf((e.target as Element).closest(".cmd-item") as HTMLAnchorElement);
    if (i >= 0 && i !== at) select(i, false);
  });
  list.addEventListener("click", (e) => {
    const a = (e.target as Element).closest<HTMLAnchorElement>(".cmd-item");
    if (!a) return;
    e.preventDefault();
    e.stopPropagation(); // or ClientRouter follows it too
    run(a, e.metaKey || e.ctrlKey);
  });
  // The dialog itself is only its backdrop; .cmd-box fills it.
  dialog.addEventListener("click", (e) => { if (e.target === dialog) dialog!.close(); });
}

function open() {
  if (dialog?.open) return dialog.close();
  if (!dialog) build();
  if (!dialog!.isConnected) document.body.append(dialog!); // a page change drops it
  input.value = "";
  void load();
  render();
  dialog!.showModal();
  input.focus();
}

export function bindCommandMenu() {
  if (!document.querySelector(".search-button")) return; // the editor
  const mac = /Mac|iPhone|iPad/.test(navigator.platform);
  const key = document.querySelector(".search-button kbd");
  if (key && !mac) key.textContent = "Ctrl K";
  document.addEventListener("keydown", (e) => {
    if (e.key.toLowerCase() !== "k" || !(mac ? e.metaKey : e.ctrlKey) || e.shiftKey || e.altKey || e.defaultPrevented) return;
    if (!document.querySelector(".search-button")) return;
    e.preventDefault();
    open();
  });
  document.addEventListener("click", (e) => { if ((e.target as Element).closest?.(".search-button")) open(); });
  // Ready before it's asked for.
  document.addEventListener("pointerover", (e) => { if ((e.target as Element).closest?.(".search-button")) void load(); });
  document.addEventListener("astro:before-swap", () => dialog?.close());
}
