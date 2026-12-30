// The homepage's three ways of standing the books (pages/index.astro):
// Topics, the shelf as buildShelf stands it; Series, each series in its
// parts' order and then everything else; Most Recent, every post newest
// first. Each
// gives the shelf's groups and the list under it, grouped the same way. A
// book is the same book in every view (its colour, height and drawing come
// from buildShelf); only the shelf's arrangement and spacing change.
// Plain functions over plain data, tested in shelf-views.test.ts.
import { layoutShelf, newestFirst, topicLabel, type Book, type Shelf, type ShelfPost, type ShelfTag } from "./bookshelf.ts";

export type View = "topics" | "series" | "recent";

/** The switch, in order. Topics is the homepage itself. */
export const VIEWS: { view: View; label: string; href: string }[] = [
  { view: "topics", label: "Topics", href: "/" },
  { view: "series", label: "Series", href: "/?by=series" },
  { view: "recent", label: "Most Recent", href: "/?by=recent" },
];

/** `?by=`'s value as a view; anything else (`topics` included) is Topics. */
export const viewOf = (by: string | null | undefined): View => (by === "series" || by === "recent" ? by : "topics");

/** A post in the list: the shelf's posts, and for an admin drafts and
 *  scheduled posts as well, which have no book. */
export interface ListPost {
  slug: string;
  title: string;
  tags: string[];
  published_at: string | null;
}

export interface ListGroup<P extends ListPost> {
  slug: string;
  /** "" for none (Most Recent). */
  label: string;
  posts: P[];
  /** Standalone, in Series: its posts again, by topic. */
  topics?: ListGroup<P>[];
}

/** A series and its posts' slugs in part order. */
export interface SeriesIn { slug: string; title: string; posts: { slug: string }[] }

export interface Arranged<P extends ListPost, S extends ShelfPost> {
  shelf: Shelf<S>;
  list: ListGroup<P>[];
  /** The book that's open on load: the view's first, so the shelf starts at
   *  its left edge, where the list starts. */
  open?: string;
}

export const STANDALONE = "Standalone";

/**
 * One view of the homepage. `shelf` is buildShelf over the published posts
 * (Topics' groups, and every book); `posts` is the list's posts, which for an
 * admin includes drafts; `series` is in homepage order. The shelf only ever
 * holds books, so a post without one is in the list alone. The view's first
 * book is open on load.
 */
export function arrange<P extends ListPost, S extends ShelfPost>(
  view: View,
  { shelf, posts, series, tags }: { shelf: Shelf<S>; posts: P[]; series: SeriesIn[]; tags: ShelfTag[] },
): Arranged<P, S> {
  const books = new Map(shelf.groups.flatMap((g) => g.books.map((b) => [b.post.slug, b] as const)));
  const ordered = [...posts].sort(newestFirst);
  const bookOf = (ps: P[]) => ps.flatMap((p) => books.get(p.slug) ?? []);

  // Every post's topic: its book's group, or for a post without a book the
  // first of its tags that names a group, else its first tag.
  const groupOf = new Map(shelf.groups.flatMap((g) => g.books.map((b) => [b.post.slug, g.slug] as const)));
  const groupSlugs = shelf.groups.map((g) => g.slug);
  const topicOf = (p: P) => groupOf.get(p.slug) ?? p.tags.find((t) => groupSlugs.includes(t)) ?? p.tags[0] ?? "";
  /** posts by topic, in the shelf's topic order, then any topic only a draft has. */
  const byTopic = (ps: P[]): ListGroup<P>[] => {
    const out = new Map<string, P[]>(groupSlugs.map((s) => [s, []]));
    for (const p of ps) out.set(topicOf(p), [...(out.get(topicOf(p)) ?? []), p]);
    return [...out].filter(([, own]) => own.length > 0).map(([slug, own]) => ({ slug, label: topicLabel(tags, slug), posts: own }));
  };

  let list: ListGroup<P>[];
  let groups: { slug: string; label: string; books: Book<S>[] }[];
  if (view === "recent") {
    list = ordered.length ? [{ slug: "recent", label: "", posts: ordered }] : [];
    groups = list.length ? [{ slug: "recent", label: "", books: bookOf(ordered) }] : [];
  } else if (view === "topics") {
    list = byTopic(ordered);
    groups = list.map((g) => ({ slug: g.slug, label: g.label, books: bookOf(g.posts) }));
  } else {
    // A post is in the first series that has it, and in no other place.
    const bySlug = new Map(ordered.map((p) => [p.slug, p]));
    const placed = new Set<string>();
    list = [];
    for (const s of series) {
      const parts = s.posts.flatMap((x) => (placed.has(x.slug) ? [] : bySlug.get(x.slug) ?? []));
      for (const p of parts) placed.add(p.slug);
      if (parts.length) list.push({ slug: s.slug, label: s.title, posts: parts });
    }
    const rest = ordered.filter((p) => !placed.has(p.slug));
    if (rest.length) {
      const topics = byTopic(rest);
      list.push({ slug: "standalone", label: STANDALONE, posts: topics.flatMap((t) => t.posts), topics });
    }
    groups = list.map((g) => ({ slug: g.slug, label: g.label, books: bookOf(g.posts) }));
  }

  const shelved = groups.filter((g) => g.books.length > 0);
  return { shelf: layoutShelf(shelved), list, open: shelved[0]?.books[0]?.post.slug };
}
