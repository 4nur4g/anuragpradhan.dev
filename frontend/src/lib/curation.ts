// The curation pages' logic (pages/admin/tags, series, start-here), kept
// apart from the pages so it can be tested and shared with their scripts.
// Pure: no API calls, no DOM.

/** A post as the tag grid sees it. */
export interface GridPost {
  slug: string;
  title: string;
  tags: string[];
}

/** Below this many posts, a tag hardly groups anything. */
export const THIN_TAG = 3;
/** Above this many tags, a post's tags stop saying what it's about. */
export const MAX_POST_TAGS = 3;
/** Start here, as these pages keep it (the API takes up to 6). */
export const MAX_START_HERE = 5;

export interface TagWarnings {
  /** Tags on fewer than THIN_TAG posts, with how many. */
  thin: { slug: string; count: number }[];
  /** Posts with no tag. */
  untagged: string[];
  /** Posts with more than MAX_POST_TAGS tags. */
  crowded: string[];
}

/** What to point out about a set of tags on posts: drafts count too. */
export function tagWarnings(posts: GridPost[], tags: string[]): TagWarnings {
  const count = new Map(tags.map((t) => [t, 0]));
  for (const p of posts) for (const t of p.tags) if (count.has(t)) count.set(t, count.get(t)! + 1);
  return {
    thin: tags.filter((t) => count.get(t)! < THIN_TAG).map((slug) => ({ slug, count: count.get(slug)! })),
    untagged: posts.filter((p) => p.tags.length === 0).map((p) => p.slug),
    crowded: posts.filter((p) => p.tags.length > MAX_POST_TAGS).map((p) => p.slug),
  };
}

/** A retag the grid asks for: one post's whole new set of tags. */
export interface TagChange {
  slug: string;
  revision: number;
  tags: string[];
}

/** Read a field as a comma-separated list. */
const list = (s: string) => s.split(",").map((t) => t.trim()).filter(Boolean);

/**
 * The posts the submitted tag grid changes. Each row sends `post` (its
 * slug), `rev.<slug>`, `was.<slug>` (its tags when the page was drawn) and
 * a `tags.<slug>` per ticked box. A post keeps the order of the tags it
 * had; new ones follow, in the grid's order.
 */
export function gridChanges(form: FormData): TagChange[] {
  const out: TagChange[] = [];
  for (const slug of form.getAll("post").map(String)) {
    const was = list(String(form.get(`was.${slug}`) ?? ""));
    const ticked = form.getAll(`tags.${slug}`).map(String);
    if (sameSet(was, ticked)) continue;
    const tags = [...was.filter((t) => ticked.includes(t)), ...ticked.filter((t) => !was.includes(t))];
    out.push({ slug, revision: Number(form.get(`rev.${slug}`)) || 0, tags });
  }
  return out;
}

export function sameSet(a: string[], b: string[]): boolean {
  const x = new Set(a), y = new Set(b);
  return x.size === y.size && [...x].every((t) => y.has(t));
}

/**
 * A list after one of the reorder buttons: `up:<slug>`, `down:<slug>` or
 * `remove:<slug>`. Anything else, or a slug that isn't there, leaves it as
 * it was.
 */
export function reorder(items: string[], action: string): string[] {
  const i = action.indexOf(":");
  const verb = action.slice(0, i), slug = action.slice(i + 1);
  const at = items.indexOf(slug);
  if (i < 0 || at < 0) return items;
  const out = [...items];
  switch (verb) {
    case "up":
      if (at > 0) [out[at - 1], out[at]] = [out[at], out[at - 1]];
      return out;
    case "down":
      if (at < out.length - 1) [out[at + 1], out[at]] = [out[at], out[at + 1]];
      return out;
    case "remove":
      out.splice(at, 1);
      return out;
  }
  return items;
}

/** A slug from a label: "Real-time systems" → "real-time-systems". */
export function slugify(s: string): string {
  return s
    .normalize("NFKD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60);
}

/** 1st, 2nd, 3rd, 4th… */
export function ordinal(n: number): string {
  const tens = n % 100;
  const suffix = tens >= 11 && tens <= 13 ? "th" : ["th", "st", "nd", "rd"][n % 10] ?? "th";
  return `${n}${suffix}`;
}

/** "1 post", "3 posts". */
export const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;
