// The homepage's shelf (components/Bookshelf.astro): every post as a
// book. Posts stand together by topic, a book is as thick as the post is
// long, no two share a colour, and its cover carries an abstract drawn only
// in strokes. All of it follows from the post, counted from the oldest,
// so publishing a new one never redraws the others.

export interface ShelfPost {
  slug: string;
  title: string;
  tags: string[];
  reading_time: number;
  published_at: string;
}
export interface ShelfTag { slug: string; label: string }

export interface Book<P extends ShelfPost = ShelfPost> {
  post: P;
  /** Spine width and book height, px. */
  width: number;
  height: number;
  /** The book's colour. */
  paper: string;
  /** Its topic, up the cover's side, whichever group it stands in. */
  topic: string;
  /** Which of DRAWINGS it has. */
  drawing: number;
  /** The cover's drawing: SVG path data, ART_W × ART_H, stroked. */
  art: string[];
  /** The same drawing with fewer lines, for a cover the size of an icon. */
  small: string[];
}
export interface ShelfGroup<P extends ShelfPost = ShelfPost> {
  slug: string;
  /** Its name under the shelf; "" for none (the homepage's Most Recent). */
  label: string;
  books: Book<P>[];
  /** Board before its first book, px: GROUP_GAP, or more when the group
   *  before is too thin for its name. 0 for the first. */
  gap: number;
  /** The least width its name needs over two lines, px; 0 without one. */
  labelWidth: number;
}
export interface Shelf<P extends ShelfPost = ShelfPost> {
  width: number;
  groups: ShelfGroup<P>[];
  /** Board after the last book, so its group's name has room. */
  trailing: number;
}

export const COVER_W = 196;
/** The wide column's inner width; the shelf fills it exactly. */
export const SHELF_W = 1072;
export const GROUP_GAP = 35;
export const BOOK_GAP = 1;
/** The thinnest a spine gets on average before the shelf outgrows the
 *  column and scrolls instead: room for its title, a little smaller. */
const MIN_SPINE = 12;
export const ART_W = 168;
export const ART_H = 140;

/** One topic per post: its first tag, unless that would leave it alone on a
 *  shelf and another of its tags already has company. */
export function shelve<P extends ShelfPost>(posts: P[]): Map<string, P[]> {
  const first = (p: P) => p.tags[0] ?? "";
  const count = new Map<string, number>();
  for (const p of posts) count.set(first(p), (count.get(first(p)) ?? 0) + 1);
  const home = (p: P) => {
    if ((count.get(first(p)) ?? 0) > 1) return first(p);
    return p.tags.slice(1).find((t) => count.has(t)) ?? first(p);
  };
  const out = new Map<string, P[]>();
  for (const p of posts) out.set(home(p), [...(out.get(home(p)) ?? []), p]);
  return out;
}

/** A topic's name: its tag's label, or the slug, or "Notes" for no tag. */
export const topicLabel = (tags: ShelfTag[], slug: string) => tags.find((t) => t.slug === slug)?.label ?? (slug || "Notes");

/** Newest first; on the same day, the later slug first (the shelf's order). */
export const newestFirst = <P extends { slug: string; published_at: string | null }>(a: P, b: P) =>
  (b.published_at ?? "9999").localeCompare(a.published_at ?? "9999") || b.slug.localeCompare(a.slug);

export function buildShelf<P extends ShelfPost>(posts: P[], tags: ShelfTag[]): Shelf<P> {
  const oldest = [...posts].sort((a, b) => a.published_at.localeCompare(b.published_at) || a.slug.localeCompare(b.slug));
  // Fullest shelf first.
  const groups = [...shelve(oldest)].sort((a, b) => b[1].length - a[1].length || topicLabel(tags, a[0]).localeCompare(topicLabel(tags, b[0])));

  const cloths = colour(oldest, groups.map(([, own]) => own));
  const order = new Map(oldest.map((p, i) => [p.slug, i]));
  return layoutShelf(groups.map(([slug, own]) => ({
    slug,
    label: topicLabel(tags, slug),
    books: own
      .map((post) => {
        const r = random(post.slug);
        return {
          post,
          width: 0,
          height: 282 + Math.round(r() * 9) * 4,
          paper: cloths.get(post.slug)!,
          topic: topicLabel(tags, slug),
          drawing: order.get(post.slug)! % DRAWINGS.length,
          art: DRAWINGS[order.get(post.slug)! % DRAWINGS.length](),
          small: smallArt(order.get(post.slug)! % DRAWINGS.length),
        };
      })
      .reverse(), // newest first, as everywhere on the site
  })));
}

// ── layout ──────────────────────────────────────────────────────────────

/** A group's name under the shelf: 10.5px Geist, two lines at most. */
export const LABEL_SIZE = 10.5;
/** Clear space between one name's end and the next name. */
export const LABEL_GAP = 12;
/** How much wider than textWidth a name's box is kept, so it still sets in
 *  two lines in an engine that measures or breaks a little wider. */
export const LABEL_SLACK = 1.12;

/** Roughly how wide Geist sets a run of text at LABEL_SIZE, erring wide:
 *  it's only used to keep room, never to place anything. */
export function textWidth(text: string): number {
  let em = 0;
  for (const c of text) {
    if (c === " ") em += 0.28;
    else if ("ijlI.,:;'’!|".includes(c)) em += 0.3;
    else if ("frt()-".includes(c)) em += 0.42;
    else if ("mwMW".includes(c)) em += 0.9;
    else if (/[A-Z0-9]/.test(c)) em += 0.68;
    else em += 0.6;
  }
  return em * LABEL_SIZE;
}

/** The narrowest box, in whole px, that sets `label` in two lines or fewer,
 *  breaking only between words, with every width taken LABEL_SLACK wide. */
export function labelWidth(label: string): number {
  if (!label) return 0;
  const words = label.split(/\s+/).filter(Boolean);
  const wide = (t: string) => textWidth(t) * LABEL_SLACK;
  const space = wide(" ");
  const lines = (w: number) => {
    let n = 1, line = 0;
    for (const word of words) {
      const ww = wide(word);
      if (line > 0 && line + space + ww > w) { n++; line = ww; } else line += (line > 0 ? space : 0) + ww;
    }
    return n;
  };
  let w = Math.ceil(Math.max(...words.map(wide)));
  while (lines(w) > 2) w++;
  return w;
}

/**
 * Sizes the books of a shelf so it fills SHELF_W exactly with its thinnest
 * book open: a book's spine is as thick as its post is long, shared out of
 * what the cover, the gaps and the board leave. Opening any other book hides
 * a thicker spine, so the shelf is never wider than that, and the last group
 * takes up the few px of slack (the page sets `width` as the row's least
 * width). A group too thin for its name gets a wider gap after it, so no name
 * is ever cut or runs into the next, whichever book is open (an open book
 * only widens its group). Past what fits, spines stop at MIN_SPINE on average
 * and the shelf is wider than the column.
 */
export function layoutShelf<P extends ShelfPost>(
  groups: { slug: string; label: string; books: Book<P>[] }[],
): Shelf<P> {
  const all = groups.flatMap((g) => g.books);
  const n = all.length;
  const weight = (p: ShelfPost) => 1 + Math.min(p.reading_time, 14) / 12;
  const total = all.reduce((s, b) => s + weight(b.post), 0);
  const thinnest = all.reduce<Book<P> | undefined>((a, b) => (!a || weight(b.post) < weight(a.post) ? b : a), undefined);
  // The open book shows no spine, so the others share out what's left.
  const shown = n > 1 ? total - (thinnest ? weight(thinnest.post) : 0) : 1;
  const names = groups.map((g) => labelWidth(g.label));

  let gaps: number[] = groups.map((_, i) => (i === 0 ? 0 : GROUP_GAP));
  let trailing = 0;
  let unit = 0;
  for (let round = 0; round < 50; round++) {
    const fixed = COVER_W + BOOK_GAP * n + gaps.reduce((s, g) => s + g, 0) + trailing;
    const room = Math.max(SHELF_W - fixed, Math.max(1, n - 1) * MIN_SPINE);
    unit = room / shown;
    // Each group's width with every book shut: the least it can be.
    const shut = groups.map((g) => g.books.reduce((s, b) => s + Math.round(unit * weight(b.post) * 100) / 100 + BOOK_GAP, 0));
    const next = groups.map((_, i) => (i === 0 ? 0 : Math.max(GROUP_GAP, Math.ceil(names[i - 1] + LABEL_GAP - shut[i - 1]))));
    const tail = groups.length ? Math.max(0, Math.ceil(names.at(-1)! - shut.at(-1)!)) : 0;
    if (next.every((g, i) => g === gaps[i]) && tail === trailing) break;
    gaps = next;
    trailing = tail;
  }

  const laid = groups.map((g, i) => ({
    slug: g.slug,
    label: g.label,
    gap: gaps[i],
    labelWidth: names[i],
    books: g.books.map((b) => ({ ...b, width: Math.round(unit * weight(b.post) * 100) / 100 })),
  }));
  const spine = (slug?: string) => laid.flatMap((g) => g.books).find((b) => b.post.slug === slug)?.width ?? 0;
  const width = (n ? COVER_W : 0) - spine(thinnest?.post.slug) + trailing
    + laid.reduce((s, g) => s + g.gap + g.books.reduce((t, b) => t + b.width + BOOK_GAP, 0), 0);
  return { width: Math.round(width), groups: laid, trailing };
}

// ── colour ──────────────────────────────────────────────────────────────

/** The one ink on every book: a soft black, for type and drawing alike. */
export const INK = "#1e1c22";

/** A colour each for this many books: the reference images' hues, all
 *  brought up to one light range so no book is heavy on the shelf, and set
 *  apart from each other. Light means the ink reads at 9:1 or better, which
 *  is tested; nothing darker belongs here. */
export const CLOTHS = [
  "#ffc9cf", "#8cccff", "#d3f673", "#e1bd96", "#b5ffff", "#ffad8e", "#d7c8ff", "#f9f989", "#a0cce2",
  "#e2f0ff", "#d5c675", "#e3aaff", "#ffc3ff", "#55e0cf", "#ffc292", "#a8fda2", "#e4b5c6", "#c0c5c9",
  "#ffedea", "#aed7a5", "#d9fdd9", "#ffa9b0", "#cbb7fe", "#f5bcb0", "#b4d3fc", "#f3ca43", "#d1d157",
  "#d5cdb7", "#8cd6d2", "#f7bc60", "#ffb7d3", "#aec2fe", "#b0d37c", "#e9b6ed", "#7edcab",
];
const rgb = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
export const apart = (a: string, b: string) => Math.hypot(...rgb(a).map((v, i) => v - rgb(b)[i]));

/** A colour for every post, none used twice until all have been. Oldest
 *  first, each takes the next one that stands well clear of the two books
 *  before it on its shelf. */
function colour<P extends ShelfPost>(oldest: P[], shelves: P[][]): Map<string, string> {
  const out = new Map<string, string>();
  let left: string[] = [];
  for (const p of oldest) {
    if (left.length === 0) left = [...CLOTHS];
    const own = shelves.find((s) => s.includes(p))!;
    const at = own.indexOf(p);
    const beside = own.slice(Math.max(0, at - 2), at).map((q) => out.get(q.slug)!);
    const clear = (c: string) => Math.min(Infinity, ...beside.map((b) => apart(b, c)));
    const pick = left.find((c) => clear(c) > 90) ?? left.reduce((a, b) => (clear(b) > clear(a) ? b : a));
    left = left.filter((c) => c !== pick);
    out.set(p.slug, pick);
  }
  return out;
}

// ── drawing ─────────────────────────────────────────────────────────────

type Random = () => number;

/** A small seeded generator (mulberry32 over an FNV hash of the slug). */
export function random(seed: string): Random {
  let h = 2166136261;
  for (const c of seed) h = Math.imul(h ^ c.charCodeAt(0), 16777619);
  return () => {
    h = (h + 0x6d2b79f5) | 0;
    let t = Math.imul(h ^ (h >>> 15), 1 | h);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

export type Point = [number, number];
const n = (v: number) => String(Math.round(v * 10) / 10);
export const line = (pts: Point[], close = false) => `M${pts.map(([x, y]) => `${n(x)} ${n(y)}`).join("L")}${close ? "Z" : ""}`;
export const range = (count: number) => Array.from({ length: count }, (_, i) => i);
/** A smooth line through f(0) … f(1). */
export const curve = (f: (t: number) => Point, steps = 60, close = false) => line(range(steps + 1).map((i) => f(i / steps)), close);
export const TAU = Math.PI * 2;
/** The point `d` from (x, y) at `a` turns: 0 is right, a quarter is down. */
export const polar = (x: number, y: number, d: number, a: number): Point => [x + d * Math.cos(a * TAU), y + d * Math.sin(a * TAU)];
export const arc = (x: number, y: number, d: number, from: number, to: number) => curve((t) => polar(x, y, d, from + (to - from) * t), Math.max(8, Math.ceil(Math.abs(to - from) * 60)));
/** An ellipse, turned by `rot` degrees. */
export const ellipse = (cx: number, cy: number, rx: number, ry = rx, rot = 0) => {
  const a = (rot * Math.PI) / 180, dx = rx * Math.cos(a), dy = rx * Math.sin(a);
  const half = `A${n(rx)} ${n(ry)} ${n(rot)} 1 1`;
  return `M${n(cx - dx)} ${n(cy - dy)}${half} ${n(cx + dx)} ${n(cy + dy)}${half} ${n(cx - dx)} ${n(cy - dy)}`;
};
export const rect = (x: number, y: number, w: number, h: number) => line([[x, y], [x + w, y], [x + w, y + h], [x, y + h]], true);

/** One drawing per post, none repeated: the oldest post has the first, and
 *  so on, so each was drawn with its post in mind (named beside it). A post
 *  past the end of the list starts it again, so add a drawing for it here,
 *  and how it moves to art-motion.ts. Each starts at the box's left edge, on the title's line,
 *  and stands ART_H tall or less. */
export const DRAWINGS: (() => string[])[] = [
  // Our real-time streaming layer: a stream, swelling mid-flow.
  () => range(9).map((i) => { const amp = 14 * Math.sin(((i + 1) / 10) * Math.PI); return curve((t) => [t * 168, 10 + i * 15 + amp * Math.sin(t * TAU * 2 + i * 0.35)]); }),
  // An agent that streams, and stops: a signal going out.
  () => [ellipse(7, 70, 6), ...range(8).map((i) => arc(7, 70, 20 + i * 13, -0.095, 0.095))],
  // A chat took production down: bars, falling away.
  () => range(9).map((i) => { const h = 128 * Math.exp(-i * 0.32) + 5; return rect(1 + i * 17, 136 - h, 10, h); }),
  // A local backup of every recording: frames kept inside frames.
  () => range(8).map((i) => rect(1 + i * 8, 4 + i * 8, 132 - i * 16, 132 - i * 16)),
  // MCP Dev Summit: every kind of plug, one hub.
  () => [ellipse(69, 70, 27), ellipse(69, 70, 11), ...range(8).flatMap((i) => { const a = i / 8, u = Math.cos(a * TAU), v = Math.sin(a * TAU); const at = (d: number, w: number): Point => [69 + u * d - v * w, 70 + v * d + u * w]; return [line([at(41, -9), at(56, -9), at(56, 9), at(41, 9)], true), line([at(30, -4), at(41, -4)]), line([at(30, 4), at(41, 4)]), line([at(56, 0), at(67, 0)])]; })],
  // Why colours shift: overlapping filters.
  () => range(3).flatMap((row) => range(3).map((col) => ellipse(30 + col * 38, 32 + row * 38, 29))),
  // A homelab with two doors.
  () => [39, 119].flatMap((cx, s) => range(5).map((i) => { const d = 38 - i * 6.6, y = s ? 46 : 78; return `M${n(cx - d)} 134V${y}A${n(d)} ${n(d)} 0 0 1 ${n(cx + d)} ${y}V134`; })),
  // Agents aren't colleagues: two ring systems that only overlap.
  () => [48, 116].flatMap((x) => range(5).map((i) => ellipse(x, 70, 47 - i * 9))),
  // A document as a graph.
  () => { const p: Point[] = [[14, 30], [62, 12], [112, 34], [146, 84], [98, 80], [46, 74], [18, 118], [78, 126], [132, 128]]; const e = [[0, 1], [1, 2], [2, 3], [2, 4], [1, 5], [0, 5], [4, 5], [5, 6], [6, 7], [4, 7], [7, 8], [3, 8], [4, 3]]; return [...p.map(([x, y]) => ellipse(x, y, 8)), ...e.map(([a, b]) => { const [x, y] = p[a], [u, v] = p[b], d = Math.hypot(u - x, v - y), k = 8 / d; return line([[x + (u - x) * k, y + (v - y) * k], [u - (u - x) * k, v - (v - y) * k]]); })]; },
  // Migrating 379,000 documents: a full drum.
  () => [...range(7).map((i) => ellipse(57, 20 + i * 16.7, 56, 17)), line([[1, 20], [1, 120]]), line([[113, 20], [113, 120]])],
  // Saving patches: thin layers, one on another.
  () => range(7).map((i) => { const y = 31 + i * 13; return line([[67, y - 27], [133, y], [67, y + 27], [1, y]], true); }),
  // A project in another region: a globe.
  () => [ellipse(69, 70, 67), ...[50, 27].map((w) => ellipse(69, 70, w, 67)), line([[69, 3], [69, 137]]), ...[-45, -23, 0, 23, 45].map((y) => { const w = Math.sqrt(67 ** 2 - y ** 2); return line([[69 - w, 70 + y], [69 + w, 70 + y]]); })],
  // The backend was 2% of it: a dial with one thin slice.
  () => [ellipse(69, 70, 44), ...range(50).map((i) => line([polar(69, 70, 52, i / 50), polar(69, 70, i % 5 ? 59 : 67, i / 50)])), line([[69, 70], polar(69, 70, 44, -0.25)]), line([[69, 70], polar(69, 70, 44, -0.22)])],
  // Three bugs behind one badge.
  () => [[69, 38], [38, 92], [100, 92]].flatMap(([x, y]) => range(4).map((i) => ellipse(x, y, 36 - i * 9))),
  // What broke after the switch: even lines, one band slipped.
  () => range(11).map((i) => { const x = 11 + i * 13; return line([[x, 4], [x, 44], [x - 10, 51], [x - 10, 84], [x, 91], [x, 136]]); }),
  // Two records of one fact: the same shape twice, not quite aligned.
  () => [[56, 58], [86, 82]].flatMap(([x, y]) => range(4).map((i) => { const d = 54 - i * 14; return line([[x, y - d], [x + d, y], [x, y + d], [x - d, y]], true); })),
  // When the rollback breaks: winding back in on itself.
  () => [curve((t) => polar(69, 70, 68 * t, t * 6), 360)],
  // Recording a desktop app: a screen within a screen, away to a corner.
  () => range(8).map((i) => { const k = 0.78 ** i; return rect(1 + 150 * (1 - k), 14 + 24 * (1 - k), 164 * k, 112 * k); }),
  // A cleanup job: one broad sweep.
  () => [...range(9).map((i) => arc(1, 136, 28 + i * 13, -0.25, 0)), line([[1, 4], [1, 136], [133, 136]])],
  // Opening the editor early: a square turning open.
  () => range(9).map((i) => { const d = 70 * 0.84 ** i; return line(range(4).map((k) => polar(51, 70, d, 0.125 + i * 0.028 + k / 4)), true); }),
  // Desks on dev boxes: a stack of boxes.
  () => { const box = (x: number, y: number, a: number) => { const h = a * 0.5, w = a * 0.866; return [line([[x, y - a], [x + w, y - h], [x + w, y + h], [x, y + a], [x - w, y + h], [x - w, y - h]], true), line([[x - w, y - h], [x, y], [x + w, y - h]]), line([[x, y], [x, y + a]])]; }; return [...box(63, 38, 35), ...box(32.7, 90.5, 35), ...box(93.3, 90.5, 35)]; },
  // A queue for browsers: one behind another.
  () => range(9).map((i) => ellipse(34 + i * 12, 70, 33, 62)),
  // Signing in without a password: a round maze, one way through.
  () => range(6).map((i) => arc(69, 70, 67 - i * 11, 0.05 + i * 0.37, 0.95 + i * 0.37)).concat(range(5).map((i) => line([polar(69, 70, 67 - i * 11, 0.62 + i * 0.29), polar(69, 70, 56 - i * 11, 0.62 + i * 0.29)]))),
  // An agent driving the editor: a pointer, and where it's been.
  () => range(5).map((i) => { const x = 1 + i * 22, y = 4 + i * 13; return line([[x, y], [x, y + 72], [x + 19, y + 55], [x + 46, y + 55]], true); }),
  // Small bugs: a honeycomb.
  () => range(3).flatMap((row) => range(row % 2 ? 3 : 4).map((col) => { const x = 21 + col * 36 + (row % 2) * 18, y = 36 + row * 33; return line(range(6).map((k) => polar(x, y, 20, k / 6 + 1 / 12)), true); })),
  // Five ways to lose a recording: five paths out of one.
  () => range(5).flatMap((k) => range(3).map((i) => curve((t) => { const e = t * t * (3 - 2 * t); return [1 + t * 160, 70 + (i - 1) * 4 + (k - 2) * 28 * e]; }))),
  // Logging across services: entries, one to a line.
  () => range(12).flatMap((i) => { const a = [34, 58, 22, 46, 70, 30, 52, 26, 64, 40, 20, 56][i], b = [70, 32, 96, 54, 40, 84, 28, 92, 44, 62, 100, 36][i], y = 6 + i * 11.6; return [line([[1, y], [1 + a, y]]), line([[13 + a, y], [13 + a + b, y]])]; }),
  // How this site runs: a server, handing pages to a browser.
  () => [...[14, 53, 92].flatMap((y) => [rect(1, y, 58, 32), ellipse(12, y + 16, 3.5), line([[24, y + 16], [49, y + 16]])]), ...[30, 69, 108].flatMap((y) => [line([[66, y], [88, y]]), line([[82, y - 5], [88, y], [82, y + 5]])]), rect(96, 14, 71, 110), line([[96, 32], [167, 32]]), ...[104, 113, 122].map((x) => ellipse(x, 23, 2.6)), rect(106, 42, 51, 28), ...[82, 93, 104].map((y, i) => line([[106, y], [157 - i * 12, y]]))],
  // Every word zero pixels wide: a page squeezed to nothing.
  () => range(15).map((i) => { const u = (i - 7) / 7; return curve((t) => [76 + u * 74 * Math.abs(2 * t - 1) ** 1.6, 4 + t * 132]); }),
  // An error like an empty list: a ring round nothing.
  () => range(14).map((i) => { const [x, y] = polar(69, 70, 53, i / 14); return ellipse(x, y, 14); }),
  // Where the time went: an hourglass.
  () => [...range(8).map((i) => { const k = 1 - i / 8, w = 56 * k; return line([[57 - w, 4 + i * 8], [57 + w, 4 + i * 8]]); }), ...range(8).map((i) => { const w = 56 * (1 - i / 8); return line([[57 - w, 136 - i * 8], [57 + w, 136 - i * 8]]); }), line([[1, 4], [113, 136]]), line([[113, 4], [1, 136]])],
  // Reviewing notes: a page, with comments beside its lines.
  () => [line([[1, 4], [66, 4], [86, 24], [86, 136], [1, 136]], true), line([[66, 4], [66, 24], [86, 24]]), ...range(9).map((i) => line([[13, 36 + i * 11], [[74, 66, 74, 52, 74, 70, 74, 60, 40][i], 36 + i * 11]])), ...[[36, 24], [91, 80]].flatMap(([from, y]) => [line([[80, from], [100, from]]), line([[100, y], [160, y], [160, y + 34], [118, y + 34], [109, y + 44], [109, y + 34], [100, y + 34]], true), line([[110, y + 12], [150, y + 12]]), line([[110, y + 22], [136, y + 22]])])],
  // Four copies in one box.
  () => [rect(1, 4, 132, 132), ...[[1, 4, 0], [133, 4, 0.25], [133, 136, 0.5], [1, 136, 0.75]].flatMap(([x, y, a]) => range(5).map((i) => arc(x, y, 13 + i * 13, a, a + 0.25)))],
  // On autopilot: round and round, by itself.
  () => range(6).map((i) => curve((t) => { const a = t * TAU, k = 1 - i * 0.15; return [81 + 80 * k * Math.sin(a), 70 + 62 * k * Math.sin(a * 2) * 0.9]; }, 90, true)),
  // A script that needs the agent: each reaching for the other.
  () => [ellipse(84, 70, 5), ...range(6).flatMap((i) => { const h = 62 - i * 3, x = 70 - i * 9; return [line([[x - 24, 70 - h], [x, 70], [x - 24, 70 + h]]), line([[168 - x + 24, 70 - h], [168 - x, 70], [168 - x + 24, 70 + h]])]; })],
  // For the next posts: rays, a wound star.
  () => [...range(17).map((i) => line([polar(83, 116, 34, -0.5 + i / 32), polar(83, 116, i % 2 ? 66 : 82, -0.5 + i / 32)])), arc(83, 116, 26, -0.5, 0)],
  () => [curve((t) => polar(69, 70, 68, (Math.round(t * 17) * 7) / 17), 17)],
];

/** Drawings that are still themselves with every other line gone, and those
 *  whose lines come in twos, so go two at a time. The rest need every line. */
const HALVED = new Set([0, 1, 3, 6, 7, 9, 10, 11, 12, 13, 14, 15, 17, 18, 19, 21, 22, 23, 25, 28, 31, 32, 33, 35]);
const PAIRED = new Set([34]);
export function smallArt(drawing: number): string[] {
  const art = DRAWINGS[drawing]();
  if (HALVED.has(drawing)) return art.filter((_, i) => i % 2 === 0);
  if (PAIRED.has(drawing)) return art.filter((_, i) => i === 0 || (i - 1) % 4 < 2);
  return art;
}

/** The viewBox that fits a drawing exactly, for showing it centred. Reads
 *  what the helpers above write: M, L and V points, and half ellipses. */
export function artBox(art: string[]): string {
  let x = 0, y = 0, x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
  const see = (cx: number, cy: number, dx = 0, dy = 0) => {
    x0 = Math.min(x0, cx - dx); x1 = Math.max(x1, cx + dx);
    y0 = Math.min(y0, cy - dy); y1 = Math.max(y1, cy + dy);
  };
  for (const [, cmd, rest] of art.join("").matchAll(/([MLVA])([^MLVAZ]*)/g)) {
    const v = (rest.match(/-?[\d.]+/g) ?? []).map(Number);
    if (cmd === "A") {
      const [rx, ry, rot, , , ex, ey] = v, a = (rot * Math.PI) / 180;
      see((x + ex) / 2, (y + ey) / 2, Math.hypot(rx * Math.cos(a), ry * Math.sin(a)), Math.hypot(rx * Math.sin(a), ry * Math.cos(a)));
      [x, y] = [ex, ey];
    } else {
      if (cmd === "V") y = v[0]; else [x, y] = v;
      see(x, y);
    }
  }
  return [x0, y0, x1 - x0, y1 - y0].map(n).join(" ");
}
