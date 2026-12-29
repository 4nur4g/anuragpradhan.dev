// Builds the resume editor's form from the schema and lib/resume-form.ts,
// and keeps a plain object (the resume) in step with it. No framework: the
// form is a few kinds of element, built once and patched where a list
// changes. lib/resume-editor.ts owns saving; this owns the fields.
//
// The page: a row of jump links, "basics" (the resume's own fields), then a
// section per list. A list is "cards" (an entry collapses to its title and
// opens to edit) or "rows" (each entry on one line). Entries reorder by
// dragging the handle or with the arrow buttons.
import {
  blank,
  fieldRows,
  hidden,
  hints,
  humanize,
  labelFor,
  linesToText,
  multiline,
  placeholders,
  renderTitle,
  resolve,
  sectionOrder,
  stringLists,
  tagsToText,
  textToLines,
  textToTags,
  validate,
  type Problem,
  type Schema,
} from "./resume-form";

type Obj = Record<string, any>;

export interface FormUI {
  /** The resume as the form has it now. */
  value(): Obj;
  problems(): Problem[];
  /** Shows every problem, opens the entry with the first one, and puts the cursor there. */
  reveal(): void;
}

type Child = Node | string | false | null | undefined;

function h<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  props: Partial<HTMLElementTagNameMap[K]> & { class?: string; data?: Record<string, string>; aria?: Record<string, string> } = {},
  ...children: Child[]
): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  const { class: cls, data, aria, ...rest } = props;
  if (cls) el.className = cls;
  Object.assign(el, rest);
  for (const [k, v] of Object.entries(data ?? {})) el.dataset[k] = v;
  for (const [k, v] of Object.entries(aria ?? {})) el.setAttribute(`aria-${k}`, v);
  for (const c of children) if (c) el.append(c);
  return el;
}

/** A textarea as tall as its text. */
function autosize(el: HTMLTextAreaElement): void {
  el.style.height = "auto";
  el.style.height = `${el.scrollHeight + 2}px`;
}

export function buildForm(holder: HTMLElement, root: Schema, value: Obj, onChange: () => void): FormUI {
  /** Fields the cursor has left, or that a refused save pointed at: the only ones that show an error. */
  const touched = new WeakMap<object, Set<string>>();
  /** Card entries that are open. Kept by entry, so a reorder doesn't close anything. */
  const open = new WeakSet<object>();
  interface FieldRef { owner: object; key: string; control: HTMLElement; error: HTMLElement }
  interface CardRef { entry: object; el: HTMLElement; setOpen(on: boolean): void }
  let fields: FieldRef[] = [];
  let cards: CardRef[] = [];
  let problems: Problem[] = [];

  const touch = (owner: object, key: string) => {
    if (!touched.has(owner)) touched.set(owner, new Set());
    touched.get(owner)!.add(key);
  };
  const isTouched = (owner: object, key: string) => touched.get(owner)?.has(key) ?? false;

  /** Re-checks the resume and shows each touched field's problem beside it. */
  function refresh(): void {
    problems = validate(root, value);
    fields = fields.filter((f) => f.control.isConnected);
    cards = cards.filter((c) => c.el.isConnected);
    for (const f of fields) {
      const p = isTouched(f.owner, f.key) ? problems.find((p) => p.owner === f.owner && p.key === f.key) : undefined;
      f.error.textContent = p?.message ?? "";
      f.error.hidden = !p;
      if (p) f.control.setAttribute("aria-invalid", "true");
      else f.control.removeAttribute("aria-invalid");
    }
    for (const c of cards) {
      c.el.classList.toggle("has-problem", problems.some((p) => p.owner === c.entry && isTouched(p.owner, p.key)));
    }
  }

  function changed(): void {
    refresh();
    onChange();
  }

  // ---------------------------------------------------------------- fields

  /** One labelled field of `owner`, by the kind of value the schema gives it. */
  function field(owner: Obj, key: string, parent: Schema, opts: { bare?: boolean; onInput?: () => void } = {}): HTMLElement {
    const { schema, name } = resolve(root, parent.properties[key]);
    const required = (parent.required ?? []).includes(key);
    const label = labelFor(key);
    const error = h("span", { class: "rf-error", hidden: true });
    const after = () => {
      opts.onInput?.();
      changed();
    };
    const blur = () => {
      touch(owner, key);
      refresh();
    };
    const register = (control: HTMLElement) => {
      fields.push({ owner, key, control, error });
      control.addEventListener("blur", blur);
      return control;
    };
    const hint = schema.description ? h("span", { class: "rf-hint" }, schema.description) : null;
    const wrap = (control: HTMLElement, extra?: Child) =>
      h("label", { class: "rf-field", data: { key } },
        h("span", { class: opts.bare ? "rf-label visually-hidden" : "rf-label" }, label, required || schema.type !== "string" ? "" : h("span", { class: "rf-optional" }, " optional")),
        control, extra, error, !opts.bare && hint);

    if (schema.type === "boolean") {
      const box = h("input", { type: "checkbox", checked: Boolean(owner[key]) });
      box.addEventListener("change", () => {
        if (box.checked) owner[key] = true;
        else delete owner[key];
        after();
      });
      return h("label", { class: "rf-check", data: { key } }, box, h("span", {}, label));
    }

    if (schema.type === "array") {
      const { schema: item } = resolve(root, schema.items ?? {});
      if (item.type === "object") return list(owner, key, parent);
      // A list of strings, edited as one field.
      const set = (items: string[]) => {
        owner[key] = items;
        after();
      };
      if (stringLists[key] === "tags") {
        const input = h("input", { type: "text", value: tagsToText(owner[key] ?? []), placeholder: placeholders[key] ?? "", autocomplete: "off" });
        input.addEventListener("input", () => set(textToTags(input.value)));
        return wrap(register(input), h("span", { class: "rf-hint always" }, "Separated by commas."));
      }
      const area = h("textarea", { rows: 2, spellcheck: true, placeholder: "- One per line" });
      area.value = linesToText(owner[key] ?? []);
      area.addEventListener("input", () => {
        autosize(area);
        set(textToLines(area.value));
      });
      area.addEventListener("keydown", (e) => listKeys(e, area));
      // Tidy on the way out: every line gets its "- ".
      area.addEventListener("blur", () => {
        area.value = linesToText(owner[key] ?? []);
        autosize(area);
      });
      queueMicrotask(() => autosize(area));
      return wrap(register(area), h("span", { class: "rf-hint always" }, "One bullet per line. **bold**, *italic*, [text](https://link). ⌘B bolds the selection."));
    }

    if (schema.type === "object") {
      return name === "Layout" ? layout(owner[key]) : group(owner[key], schema, name ?? humanize(key));
    }

    // Text.
    const write = (text: string) => {
      if (text === "" && !required) delete owner[key];
      else owner[key] = text;
      after();
    };
    if (multiline.has(key)) {
      const area = h("textarea", { rows: 2, spellcheck: true });
      area.value = owner[key] ?? "";
      area.addEventListener("input", () => {
        autosize(area);
        write(area.value);
      });
      queueMicrotask(() => autosize(area));
      return wrap(register(area));
    }
    const input = h("input", { type: "text", value: owner[key] ?? "", placeholder: placeholders[key] ?? "", autocomplete: "off", spellcheck: !schema.pattern });
    if (opts.bare) input.setAttribute("aria-label", label);
    input.addEventListener("input", () => write(input.value));
    return wrap(register(input));
  }

  /** Enter starts the next "- " bullet; ⌘B and ⌘I wrap the selection. */
  function listKeys(e: KeyboardEvent, area: HTMLTextAreaElement): void {
    const wrapWith = (mark: string) => {
      e.preventDefault();
      const { selectionStart: a, selectionEnd: b } = area;
      area.setRangeText(mark + area.value.slice(a, b) + mark, a, b, "select");
      area.setSelectionRange(a + mark.length, b + mark.length);
      area.dispatchEvent(new Event("input", { bubbles: true }));
    };
    if ((e.metaKey || e.ctrlKey) && e.key === "b") return wrapWith("**");
    if ((e.metaKey || e.ctrlKey) && e.key === "i") return wrapWith("*");
    const { selectionStart: at, selectionEnd: end, value: text } = area;
    const lineStart = text.lastIndexOf("\n", at - 1) + 1;
    const emptyBullet = at === end && /^\s*[-*•]\s*$/.test(text.slice(lineStart, at)) && !text.slice(at).split("\n")[0];
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      // Enter on an empty bullet ends the list rather than adding another.
      if (emptyBullet) return void area.blur();
      area.setRangeText("\n\n- ", at, end, "end");
      area.dispatchEvent(new Event("input", { bubbles: true }));
    } else if (e.key === "Backspace" && emptyBullet && lineStart > 0) {
      // Backspace on an empty bullet takes it away, back to the end of the one before.
      e.preventDefault();
      const prevEnd = text.slice(0, lineStart).trimEnd().length;
      area.setRangeText("", prevEnd, at, "end");
      area.dispatchEvent(new Event("input", { bubbles: true }));
    }
  }

  /** An object's fields, laid out in the rows its hints give. */
  function rows(owner: Obj, schema: Schema, name: string, only?: (key: string) => boolean, onInput?: () => void): HTMLElement {
    const out = h("div", { class: "rf-rows" });
    for (const row of fieldRows(schema, name)) {
      const keys = row.filter((k) => !only || only(k));
      if (!keys.length) continue;
      out.append(h("div", { class: "rf-row", data: { n: String(keys.length) } }, ...keys.map((k) => field(owner, k, schema, { onInput }))));
    }
    return out;
  }

  function group(owner: Obj, schema: Schema, name: string): HTMLElement {
    return h("fieldset", { class: "rf-group" }, h("legend", { class: "rf-label" }, name), rows(owner, schema, name));
  }

  // ----------------------------------------------------------------- lists

  /** A list of entries: cards or rows, each with a handle, arrows and delete. */
  function list(owner: Obj, key: string, parent: Schema): HTMLElement {
    const prop = parent.properties[key];
    const { schema: itemSchema, name = "" } = resolve(root, prop.items);
    const hint = hints[name] ?? {};
    const style = hint.list ?? "cards";
    const noun = hint.noun ?? "item";
    const el = h("div", { class: "rf-list", data: { style } });
    const entries = (): Obj[] => owner[key];
    const titleOf = (entry: Obj) => (hint.title ? renderTitle(hint.title, entry) : "") || `New ${noun}`;
    let dragging: number | undefined;

    function move(from: number, to: number, focus?: "up" | "down"): void {
      if (to < 0 || to >= entries().length || from === to) return;
      const [entry] = entries().splice(from, 1);
      entries().splice(to, 0, entry!);
      render();
      changed();
      if (focus) el.querySelectorAll<HTMLElement>(`:scope > .rf-item > .rf-item-head [data-move="${focus}"]`)[to]?.focus();
    }

    function remove(i: number): void {
      const entry = entries()[i]!;
      const filled = Object.values(entry).some((v) => (Array.isArray(v) ? v.length : v));
      if (filled && !confirm(`Delete “${titleOf(entry)}”?`)) return;
      entries().splice(i, 1);
      render();
      changed();
    }

    function add(): void {
      const entry = blank(root, prop.items) as Obj;
      entries().push(entry);
      open.add(entry);
      render();
      changed();
      const items = el.querySelectorAll<HTMLElement>(":scope > .rf-item:not(.rf-columns)");
      items[items.length - 1]?.querySelector<HTMLElement>("input[type=text], textarea")?.focus();
    }

    function item(entry: Obj, i: number): HTMLElement {
      const handle = h("span", { class: "rf-handle", draggable: true, title: "Drag to reorder" }, "⠿");
      handle.setAttribute("aria-hidden", "true");
      const actions = h("span", { class: "rf-actions" },
        h("button", { type: "button", class: "rf-icon", title: "Move up", disabled: i === 0, data: { move: "up" }, onclick: () => move(i, i - 1, "up") }, "↑"),
        h("button", { type: "button", class: "rf-icon", title: "Move down", disabled: i === entries().length - 1, data: { move: "down" }, onclick: () => move(i, i + 1, "down") }, "↓"),
        h("button", { type: "button", class: "rf-icon danger", title: `Delete this ${noun}`, onclick: () => remove(i) }, "✕"));

      let head: HTMLElement;
      let body: HTMLElement | undefined;
      const root_ = h("div", { class: "rf-item" });

      if (style === "rows") {
        // Every field on the line; the column labels sit once above the list.
        const cells = h("div", { class: "rf-cells" }, ...fieldRows(itemSchema, name).flat().map((k) => field(entry, k, itemSchema, { bare: true })));
        if (hint.columns) cells.style.gridTemplateColumns = hint.columns;
        head = h("div", { class: "rf-item-head" }, handle, cells, actions);
      } else {
        const title = h("span", { class: "rf-title" });
        const sub = h("span", { class: "rf-subtitle" });
        const tag = h("span", { class: "status-tag", data: { status: "draft" } }, "draft");
        const describe = () => {
          title.textContent = titleOf(entry);
          sub.textContent = hint.subtitle ? renderTitle(hint.subtitle, entry) : "";
          tag.hidden = !entry.draft;
        };
        describe();
        const toggle = h("button", { type: "button", class: "rf-toggle" }, h("span", { class: "rf-chevron", aria: { hidden: "true" } }, "›"), title, tag, sub);
        head = h("div", { class: "rf-item-head" }, handle, toggle, actions);
        const setOpen = (on: boolean) => {
          if (on) open.add(entry);
          else open.delete(entry);
          root_.classList.toggle("open", on);
          toggle.setAttribute("aria-expanded", String(on));
          // Built when first opened: a long resume is a short page until then.
          if (on && !body) root_.append((body = h("div", { class: "rf-item-body" }, rows(entry, itemSchema, name, undefined, describe))));
          if (body) body.hidden = !on;
        };
        toggle.addEventListener("click", () => setOpen(!open.has(entry)));
        setOpen(open.has(entry));
        cards.push({ entry, el: root_, setOpen });
      }
      root_.prepend(head);

      // Drag the handle; drop above or below another entry of this list.
      handle.addEventListener("dragstart", (e) => {
        dragging = i;
        e.dataTransfer!.effectAllowed = "move";
        e.dataTransfer!.setData("text/plain", String(i));
        e.dataTransfer!.setDragImage(root_, 12, 12);
        root_.classList.add("dragging");
      });
      handle.addEventListener("dragend", () => {
        dragging = undefined;
        el.querySelectorAll(".dragging, .drop-before, .drop-after").forEach((n) => n.classList.remove("dragging", "drop-before", "drop-after"));
      });
      const below = (e: DragEvent) => {
        const r = root_.getBoundingClientRect();
        return e.clientY > r.top + r.height / 2;
      };
      root_.addEventListener("dragover", (e) => {
        if (dragging === undefined) return; // another list's entry, or a file
        e.preventDefault();
        root_.classList.toggle("drop-before", !below(e));
        root_.classList.toggle("drop-after", below(e));
      });
      root_.addEventListener("dragleave", () => root_.classList.remove("drop-before", "drop-after"));
      root_.addEventListener("drop", (e) => {
        if (dragging === undefined) return;
        e.preventDefault();
        const from = dragging;
        let to = below(e) ? i + 1 : i;
        if (from < to) to--; // the entry leaves its old place first
        dragging = undefined;
        move(from, to);
      });
      return root_;
    }

    function columnLabels(): HTMLElement {
      const cells = h("div", { class: "rf-cells" }, ...fieldRows(itemSchema, name).flat().map((k) => h("span", { class: "rf-label" }, labelFor(k))));
      if (hint.columns) cells.style.gridTemplateColumns = hint.columns;
      return cells;
    }

    function render(): void {
      const max: number | undefined = prop.maxItems;
      const full = max !== undefined && entries().length >= max;
      const header =
        style === "rows" && entries().length > 0 &&
        h("div", { class: "rf-item rf-columns", aria: { hidden: "true" } },
          h("div", { class: "rf-item-head" }, h("span", { class: "rf-handle" }),
            columnLabels(),
            h("span", { class: "rf-actions" })));
      el.replaceChildren(
        ...(header ? [header] : []),
        ...entries().map(item),
        h("div", { class: "rf-list-foot" },
          h("button", { type: "button", class: "button rf-add", disabled: full, onclick: add }, `+ add ${noun}`),
          full && h("span", { class: "hint" }, `That's the most there can be (${max}).`)),
      );
    }
    render();
    return el;
  }

  // ---------------------------------------------------------------- layout

  /**
   * Where each section goes: a PDF column (or hidden), and its place in the
   * single column on screen. Built so the three lists can't disagree: a
   * section is in one column or none, and on screen exactly when it's in one.
   */
  function layout(l: { main: string[]; side: string[]; screen: string[] }): HTMLElement {
    const all: string[] = root.definitions.SectionKey.enum;
    const el = h("div", { class: "rf-layout" });
    const columns = [["main", "Main column"], ["side", "Side column"]] as const;

    function place(section: string, where: "main" | "side" | "hidden"): void {
      for (const [c] of columns) l[c] = l[c].filter((s) => s !== section);
      if (where === "hidden") l.screen = l.screen.filter((s) => s !== section);
      else {
        l[where].push(section);
        if (!l.screen.includes(section)) l.screen.push(section);
      }
      render();
      changed();
    }
    function shift(listKey: "main" | "side" | "screen", i: number, by: number): void {
      const arr = l[listKey];
      const j = i + by;
      if (j < 0 || j >= arr.length) return;
      [arr[i], arr[j]] = [arr[j]!, arr[i]!];
      render();
      changed();
    }
    const arrows = (listKey: "main" | "side" | "screen", i: number, n: number) =>
      h("span", { class: "rf-actions" },
        h("button", { type: "button", class: "rf-icon", title: "Move up", disabled: i === 0, onclick: () => shift(listKey, i, -1) }, "↑"),
        h("button", { type: "button", class: "rf-icon", title: "Move down", disabled: i === n - 1, onclick: () => shift(listKey, i, 1) }, "↓"));
    const chooser = (section: string, now: "main" | "side" | "hidden") => {
      const sel = h("select", { title: `Where ${labelFor(section)} goes on the PDF` },
        ...[...columns, ["hidden", "Hidden"] as const].map(([v, text]) => h("option", { value: v, selected: v === now }, text)));
      sel.addEventListener("change", () => place(section, sel.value as "main" | "side" | "hidden"));
      return sel;
    };

    function render(): void {
      const hiddenOnes = all.filter((s) => !l.main.includes(s) && !l.side.includes(s));
      const column = (key: "main" | "side", title: string) =>
        h("div", { class: "rf-layout-col" }, h("span", { class: "rf-label" }, title),
          ...(l[key].length ? l[key].map((s, i) => h("div", { class: "rf-chip" }, h("span", { class: "rf-chip-name" }, labelFor(s)), chooser(s, key), arrows(key, i, l[key].length))) : [h("span", { class: "hint" }, "Empty")]));
      const parts: (HTMLElement | false)[] = [
        h("div", { class: "rf-layout-part" }, h("p", { class: "rf-layout-title" }, "On the PDF", h("span", { class: "hint" }, " · two columns, as on a wide screen")),
          h("div", { class: "rf-layout-cols" }, column("main", "Main column"), column("side", "Side column"))),
        hiddenOnes.length > 0 && h("div", { class: "rf-layout-part" }, h("p", { class: "rf-layout-title" }, "Hidden", h("span", { class: "hint" }, " · not shown anywhere")),
          ...hiddenOnes.map((s) => h("div", { class: "rf-chip" }, h("span", { class: "rf-chip-name" }, labelFor(s)), chooser(s, "hidden")))),
        h("div", { class: "rf-layout-part" }, h("p", { class: "rf-layout-title" }, "On a narrow screen", h("span", { class: "hint" }, " · one column, top to bottom")),
          ...l.screen.map((s, i) => h("div", { class: "rf-chip" }, h("span", { class: "rf-chip-name" }, labelFor(s)), arrows("screen", i, l.screen.length)))),
      ];
      el.replaceChildren(...parts.filter((p) => p !== false));
    }
    render();
    return el;
  }

  // ------------------------------------------------------------------ page

  const props: Record<string, Schema> = root.properties;
  const isSection = (k: string) => ["array", "object"].includes(resolve(root, props[k]!).schema.type);
  const sectionKeys = Object.keys(props).filter((k) => !hidden.has(k) && isSection(k));
  sectionKeys.sort((a, b) => (sectionOrder.indexOf(a) + 1 || 99) - (sectionOrder.indexOf(b) + 1 || 99));

  const section = (id: string, title: string, body: HTMLElement, count?: () => number) => {
    const n = h("span", { class: "rf-count" });
    const el = h("section", { class: "rf-section", id: `rf-${id}` }, h("h2", { class: "rf-section-title" }, title, n), body);
    return { el, update: () => { n.textContent = count ? String(count()) : ""; } };
  };
  const sections = [
    section("basics", "Basics", rows(value, root, "Resume", (k) => !isSection(k))),
    ...sectionKeys.map((k) => section(k, labelFor(k), field(value, k, root), Array.isArray(value[k]) ? () => value[k].length : undefined)),
  ];
  const nav = h("nav", { class: "rf-nav", aria: { label: "Sections" } },
    ...sections.map((s) => {
      // A link, so lowercase like the admin bar's and the curation nav's,
      // though it names a section whose heading is in sentence case.
      const a = h("a", { href: `#${s.el.id}` }, s.el.querySelector("h2")!.firstChild!.textContent!.toLowerCase());
      a.addEventListener("click", (e) => {
        e.preventDefault();
        s.el.scrollIntoView({ behavior: "smooth", block: "start" });
      });
      return a;
    }));
  holder.replaceChildren(nav, ...sections.map((s) => s.el));

  // Text wraps differently at another width, so the textareas are measured again.
  new ResizeObserver(() => holder.querySelectorAll("textarea").forEach(autosize)).observe(holder);

  const counts = () => sections.forEach((s) => s.update());
  const notify = onChange;
  onChange = () => {
    counts();
    notify();
  };
  counts();
  refresh();

  return {
    value: () => value,
    problems: () => problems,
    reveal() {
      for (const p of problems) touch(p.owner, p.key);
      const first = problems[0];
      if (first) cards.find((c) => c.entry === first.owner)?.setOpen(true);
      refresh();
      const target = first && fields.find((f) => f.owner === first.owner && f.key === first.key)?.control;
      target?.scrollIntoView({ behavior: "smooth", block: "center" });
      target?.focus({ preventScroll: true });
    },
  };
}
