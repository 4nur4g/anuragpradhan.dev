// One mark where two would tangle. Each marked rule carries corner marks
// where it meets the column's edges (global.css). Two rules closer than
// MARK_CLEARANCE read as one knotted double mark, so only one of them keeps
// its marks: the page-wide rules' pluses win over the zone rules' Ts, and
// the sticky header's over everything. In a static layout no two marked
// rules come that close (each zone has room above and below it), but the
// header is sticky: scrolling carries every other rule up under it, and at
// the end of a post the end zone's rule can come to rest a few pixels
// below it. So this runs on scroll as well as on load and resize.

/** Rules nearer than this (CSS px) keep only one set of marks. */
export const MARK_CLEARANCE = 24;

/**
 * How much a rule's marks matter when two collide: the header's plus is
 * always on screen, the footer's ends the page, the admin bar's crosses
 * the page; a zone rule's T gives way to all of them.
 */
export const RANK = { header: 3, footer: 2, bar: 1, zone: 0 } as const;

export type Rule = { y: number; rank: number };

/**
 * Which rules give up their marks: true for each rule within `clearance`
 * of a rule that keeps them. Higher rank keeps first; among equals, the
 * earlier rule in the list (document order) does.
 */
export function yielding(rules: Rule[], clearance = MARK_CLEARANCE): boolean[] {
  const order = rules.map((_, i) => i).sort((a, b) => rules[b].rank - rules[a].rank || a - b);
  const kept: number[] = [];
  const out = rules.map(() => false);
  for (const i of order) {
    if (kept.some((k) => Math.abs(rules[k].y - rules[i].y) < clearance)) out[i] = true;
    else kept.push(i);
  }
  return out;
}

// The rules that carry marks, and which edge of their element each sits
// on. Mirrors the marked selectors in global.css and admin.css.
const MARKED: { selector: string; edge: "top" | "bottom"; rank: number }[] = [
  { selector: ".site-header", edge: "bottom", rank: RANK.header },
  { selector: ".site-footer", edge: "top", rank: RANK.footer },
  { selector: ".admin-bar", edge: "bottom", rank: RANK.bar },
  { selector: ".intro-card", edge: "bottom", rank: RANK.zone },
  { selector: ".section ~ .section", edge: "top", rank: RANK.zone },
  { selector: ".article-end", edge: "top", rank: RANK.zone },
  { selector: ":is(.post-nav, .article-foot):not(.article-end *)", edge: "top", rank: RANK.zone },
  { selector: "hr", edge: "top", rank: RANK.zone },
  { selector: ".admin-table tbody tr", edge: "top", rank: RANK.zone },
];

/** Keeps the marks apart on this page; returns a cleanup. */
export function bindMarks(doc: Document = document): () => void {
  const win = doc.defaultView!;
  const wide = win.matchMedia("screen and (min-width: 721px)");
  const els: { el: Element; edge: "top" | "bottom"; rank: number }[] = [];
  for (const m of MARKED) for (const el of doc.querySelectorAll(m.selector)) els.push({ el, ...m });
  // Document order, so the earlier of two equal rules keeps its marks.
  els.sort((a, b) => (a.el.compareDocumentPosition(b.el) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1));

  let frame = 0;
  const update = () => {
    frame = 0;
    if (!wide.matches) {
      for (const { el } of els) el.classList.remove("mark-yields");
      return;
    }
    const rules = els.map(({ el, edge, rank }) => {
      const r = el.getBoundingClientRect();
      return { y: edge === "top" ? r.top : r.bottom, rank, shown: r.height > 0 || r.width > 0 };
    });
    const visible = rules.map((r, i) => ({ ...r, i })).filter((r) => r.shown);
    const gives = yielding(visible);
    const yields = new Set(visible.filter((_, k) => gives[k]).map((r) => r.i));
    els.forEach(({ el }, i) => el.classList.toggle("mark-yields", yields.has(i)));
  };
  const schedule = () => { if (!frame) frame = win.requestAnimationFrame(update); };

  win.addEventListener("scroll", schedule, { passive: true });
  win.addEventListener("resize", schedule);
  wide.addEventListener("change", schedule);
  doc.fonts?.ready.then(schedule);
  update();
  return () => {
    win.removeEventListener("scroll", schedule);
    win.removeEventListener("resize", schedule);
    wide.removeEventListener("change", schedule);
    if (frame) win.cancelAnimationFrame(frame);
    for (const { el } of els) el.classList.remove("mark-yields");
  };
}
