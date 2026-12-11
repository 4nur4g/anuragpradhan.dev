// The curation pages' small scripts (pages/admin/tags, series, start-here).
// Every page works without them, as forms that post and reload; these make
// the reload land where you were, filter the post pickers, keep the slug
// in step with a label, and count the tag grid as you tick it.
import { MAX_POST_TAGS, plural, sameSet, slugify, tagWarnings, THIN_TAG } from "./curation";

const FOCUS_KEY = "curation:focus";

/** Binds everything a curation page has; returns the unbinding. */
export function bindCuration(root: ParentNode = document): () => void {
  const cleanups: (() => void)[] = [];
  const on = (el: EventTarget, type: string, fn: (e: any) => void, opts?: AddEventListenerOptions) => {
    el.addEventListener(type, fn, opts);
    cleanups.push(() => el.removeEventListener(type, fn, opts));
  };

  // ---- the button you pressed has focus again after the page reloads, or
  // its neighbour if it's now disabled (moved to the top, say), so moving a
  // part several places is several presses of the same key.
  on(root, "submit", (e: SubmitEvent) => {
    const b = e.submitter as HTMLButtonElement | null;
    if (!b?.name) return;
    const confirmText = b.dataset.confirm;
    if (confirmText && !confirm(confirmText)) {
      e.preventDefault();
      return;
    }
    try { sessionStorage.setItem(FOCUS_KEY, JSON.stringify({ path: location.pathname, name: b.name, value: b.value })); } catch {}
  });
  restoreFocus(root);

  // ---- the pickers: a text box filters the select under it.
  for (const input of root.querySelectorAll<HTMLInputElement>("input[data-filter]")) {
    const select = document.getElementById(input.dataset.filter!) as HTMLSelectElement | null;
    if (!select) continue;
    input.hidden = false;
    const filter = () => {
      const q = input.value.trim().toLowerCase();
      let first: HTMLOptionElement | undefined;
      for (const o of select.options) {
        const show = !q || o.text.toLowerCase().includes(q);
        o.hidden = !show;
        if (show && !o.disabled && o.value && !first) first = o;
      }
      for (const g of select.querySelectorAll("optgroup")) g.hidden = ![...g.children].some((o) => !(o as HTMLOptionElement).hidden);
      // Typing then Enter adds the first match.
      if (q && first && (select.selectedOptions[0]?.hidden ?? true)) select.value = first.value;
    };
    on(input, "input", filter);
    on(input, "keydown", (e: KeyboardEvent) => {
      if (e.key === "ArrowDown") { e.preventDefault(); select.focus(); }
    });
  }

  // ---- a tag's "merge…" waits for a tag to merge into. Without this script
  // the select's `required` stops an empty submit instead, with the
  // browser's own message.
  for (const form of root.querySelectorAll<HTMLFormElement>("form.tag-merge")) {
    const select = form.querySelector<HTMLSelectElement>("select[name=into]");
    const button = form.querySelector<HTMLButtonElement>("button[type=submit]");
    if (!select || !button) continue;
    const sync = () => { button.disabled = !select.value; };
    sync();
    on(select, "change", sync);
    on(select, "input", sync);
    cleanups.push(() => { button.disabled = false; });
  }

  // ---- a new tag's or series' slug follows its label until typed into.
  for (const slug of root.querySelectorAll<HTMLInputElement>("input[data-slug-from]")) {
    // The label in the same form: the page has others (each tag's own).
    const from = slug.form?.elements.namedItem(slug.dataset.slugFrom!) as HTMLInputElement | null;
    if (!from) continue;
    let touched = slug.value !== "";
    on(slug, "input", () => { touched = true; });
    on(from, "input", () => { if (!touched) slug.value = slugify(from.value); });
  }

  const grid = root.querySelector<HTMLFormElement>("form[data-tag-grid]");
  if (grid) cleanups.push(bindGrid(grid));

  return () => cleanups.forEach((c) => c());
}

function restoreFocus(root: ParentNode) {
  let saved: { path: string; name: string; value: string } | null = null;
  try {
    saved = JSON.parse(sessionStorage.getItem(FOCUS_KEY) ?? "null");
    sessionStorage.removeItem(FOCUS_KEY);
  } catch {}
  if (!saved || saved.path !== location.pathname) return;
  const buttons = [...root.querySelectorAll<HTMLButtonElement>(`button[name="${CSS.escape(saved.name)}"]`)];
  const same = buttons.find((b) => b.value === saved!.value);
  // Up at the top (or down at the bottom) is disabled: the other way isn't.
  const target = same && !same.disabled ? same : same?.closest("li, tr")?.querySelector<HTMLButtonElement>("button:not(:disabled)");
  target?.focus({ preventScroll: false });
}

/**
 * The tag grid: counts per post and per tag, the warnings and how many
 * posts a save would change, all kept up to date as boxes are ticked; and
 * a question before leaving with ticks unsaved.
 */
function bindGrid(form: HTMLFormElement): () => void {
  const columns = [...form.querySelectorAll<HTMLElement>("[data-col]")].map((th) => th.dataset.col!);
  const rows = [...form.querySelectorAll<HTMLTableRowElement>("tr[data-post]")];
  const changedNote = form.querySelector<HTMLElement>("[data-changed]");
  const saveButton = form.querySelector<HTMLButtonElement>("[data-grid-save]");
  const warnings = document.querySelector<HTMLElement>("[data-grid-warnings]");
  const titles = new Map(rows.map((r) => [r.dataset.post!, r.dataset.title ?? r.dataset.post!]));

  const ticked = (row: HTMLTableRowElement) =>
    [...row.querySelectorAll<HTMLInputElement>("input[type=checkbox]:checked")].map((c) => c.value);
  const was = (row: HTMLTableRowElement) => (row.dataset.was ?? "").split(",").map((t) => t.trim()).filter(Boolean);

  let changed = 0;
  const update = () => {
    const posts = rows.map((r) => ({ slug: r.dataset.post!, title: titles.get(r.dataset.post!)!, tags: ticked(r) }));
    changed = 0;
    rows.forEach((row, i) => {
      const n = posts[i].tags.length;
      const cell = row.querySelector<HTMLElement>("[data-row-count]");
      if (cell) {
        cell.textContent = String(n);
        cell.dataset.warn = String(n === 0 || n > MAX_POST_TAGS);
      }
      const dirty = !sameSet(was(row), posts[i].tags);
      row.classList.toggle("changed", dirty);
      if (dirty) changed++;
    });
    for (const slug of columns) {
      const n = posts.filter((p) => p.tags.includes(slug)).length;
      const cell = form.querySelector<HTMLElement>(`[data-col-count="${CSS.escape(slug)}"]`);
      if (!cell) continue;
      cell.textContent = String(n);
      // Unlisted tags are on their way out: only listed ones should be on more.
      cell.dataset.warn = String(cell.dataset.listed === "true" && n < THIN_TAG);
    }
    if (changedNote) changedNote.textContent = changed ? `${plural(changed, "post")} changed` : "No changes";
    if (saveButton) saveButton.disabled = changed === 0;
    if (warnings) {
      const listed = columns.filter((c) => form.querySelector(`[data-col-count="${CSS.escape(c)}"][data-listed="true"]`));
      showWarnings(warnings, tagWarnings(posts, listed), titles);
    }
  };

  const onChange = () => update();
  const onLeave = (e: BeforeUnloadEvent) => { if (changed && !saving) e.preventDefault(); };
  let saving = false;
  const onSubmit = () => { saving = true; };
  form.addEventListener("change", onChange);
  form.addEventListener("submit", onSubmit);
  window.addEventListener("beforeunload", onLeave);
  update();
  return () => {
    form.removeEventListener("change", onChange);
    form.removeEventListener("submit", onSubmit);
    window.removeEventListener("beforeunload", onLeave);
  };
}

/** Rewrites the warning lines the page drew, from the grid as it is now. */
function showWarnings(el: HTMLElement, w: ReturnType<typeof tagWarnings>, titles: Map<string, string>) {
  const set = (key: string, items: string[]) => {
    const line = el.querySelector<HTMLElement>(`[data-warning="${key}"]`);
    if (!line) return;
    line.hidden = items.length === 0;
    const list = line.querySelector<HTMLElement>("[data-items]");
    if (list) list.textContent = items.join(", ");
  };
  set("thin", w.thin.map((t) => `${t.slug} (${t.count})`));
  set("untagged", w.untagged.map((s) => titles.get(s) ?? s));
  set("crowded", w.crowded.map((s) => titles.get(s) ?? s));
  el.hidden = !w.thin.length && !w.untagged.length && !w.crowded.length;
}
