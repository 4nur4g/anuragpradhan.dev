// What the public pages work out from the API's lists: the homepage's years,
// a post's related posts, its table of contents, and the feed's full text.
// Plain functions over plain data, so they're tested without the API
// (reader.test.ts).
import type { Heading, Post, Tag } from "./api";

// UTC, as everywhere else: a post dated 2026-10-01 is midnight UTC.
const day = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric", timeZone: "UTC" });

/** "Nov 27": the year is the heading above it. */
export const formatDay = (iso: string) => day.format(new Date(iso));

/**
 * Posts (newest first) under their year, newest year first. An admin's
 * undated drafts come under year null.
 */
export function byYear<P extends { published_at: string | null }>(posts: P[]): { year: number | null; posts: P[] }[] {
  const years: { year: number | null; posts: P[] }[] = [];
  for (const p of posts) {
    const year = p.published_at ? new Date(p.published_at).getUTCFullYear() : null;
    const last = years.at(-1);
    if (last?.year === year) last.posts.push(p);
    else years.push({ year, posts: [p] });
  }
  return years;
}

/**
 * Up to n posts to read next: those sharing the most tags with post, newest
 * first among equals, then the newest of the rest. Leaves out post itself and
 * anything in exclude (its series, which has its own box). posts is the
 * site's list, newest first.
 */
export function related<P extends Pick<Post, "slug" | "tags" | "published_at">>(
  post: Pick<Post, "slug" | "tags">,
  posts: P[],
  exclude: Iterable<string> = [],
  n = 3,
): P[] {
  const skip = new Set([post.slug, ...exclude]);
  const mine = new Set(post.tags);
  const candidates = posts
    .filter((p) => !skip.has(p.slug))
    .map((p, i) => ({ p, i, shared: p.tags.filter((t) => mine.has(t)).length }));
  // The list is newest first, so its index breaks ties by date.
  const ranked = [...candidates].sort((a, b) => b.shared - a.shared || a.i - b.i);
  return ranked.slice(0, n).map((c) => c.p);
}

/** Tags for "Browse by tag", most used first. */
export function tagsByCount(tags: Tag[]): Tag[] {
  return [...tags].sort((a, b) => b.count - a.count || a.label.localeCompare(b.label));
}

/** A slug's label from the tag list, or the slug itself if it isn't on it. */
export function tagLabel(tags: Pick<Tag, "slug" | "label">[], slug: string): string {
  return tags.find((t) => t.slug === slug)?.label || slug;
}

/** Contents earn their place on a long post with enough sections to skim. */
export const CONTENTS_MIN_WORDS = 1200;
export const CONTENTS_MIN_HEADINGS = 4;

export function showContents(post: { words?: number; headings?: Heading[] }): boolean {
  return (post.words ?? 0) >= CONTENTS_MIN_WORDS && (post.headings?.length ?? 0) >= CONTENTS_MIN_HEADINGS;
}

/**
 * A post's HTML as a feed reader should get it: every link and image
 * absolute (a reader has no page to resolve "/blog/x" or "#part" against),
 * without the "#" heading anchors, and with only the light drawing of each
 * diagram (readers ignore the CSS that hides the other).
 */
export function feedHTML(html: string, pageURL: string): string {
  return html
    .replace(/<a class="anchor" href="[^"]*" aria-label="Link to this section">#<\/a>/g, "")
    .replace(/<div class="diagram-dark">[\s\S]*?<\/div><\/div>(?=<figcaption>|<\/figure>)/g, "</div>")
    .replace(/\s(href|src)="([^"]*)"/g, (whole, attr: string, value: string) => {
      // Already absolute (https:, mailto:), or nothing to resolve.
      if (value === "" || /^[a-z][a-z0-9+.-]*:/i.test(value)) return whole;
      // Entities in attributes (&amp;) survive URL parsing as written.
      return ` ${attr}="${new URL(value.replaceAll("&amp;", "&"), pageURL).href.replaceAll("&", "&amp;")}"`;
    });
}
