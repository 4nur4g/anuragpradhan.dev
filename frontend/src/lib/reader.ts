// What the public pages work out from the API's lists: the homepage's months,
// a post's related posts, its table of contents, and the feed's full text.
// Plain functions over plain data, so they're tested without the API
// (reader.test.ts).
import type { Heading, Post, Tag } from "./api";

// UTC, as everywhere else: a post dated 2026-10-01 is midnight UTC.
const monthName = new Intl.DateTimeFormat("en-US", { month: "short", timeZone: "UTC" });

/** "08": the day of the month, two digits; the month is the heading beside it. */
export const dayOfMonth = (iso: string) => String(new Date(iso).getUTCDate()).padStart(2, "0");

/**
 * Posts (newest first) under their month, newest month first: the
 * homepage's archive. A month in the current year is labelled "Dec"; any
 * other year's, "Dec 2025". An admin's undated drafts come under "Undated".
 * key is unique per group ("2026-12", or "undated").
 */
export function byMonth<P extends { published_at: string | null }>(
  posts: P[],
  now = new Date(),
): { key: string; label: string; posts: P[] }[] {
  const thisYear = now.getUTCFullYear();
  const months: { key: string; label: string; posts: P[] }[] = [];
  for (const p of posts) {
    const d = p.published_at ? new Date(p.published_at) : null;
    const key = d ? `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}` : "undated";
    const last = months.at(-1);
    if (last?.key === key) {
      last.posts.push(p);
      continue;
    }
    const label = !d
      ? "Undated"
      : d.getUTCFullYear() === thisYear
        ? monthName.format(d)
        : `${monthName.format(d)} ${d.getUTCFullYear()}`;
    months.push({ key, label, posts: [p] });
  }
  return months;
}

/**
 * The archive's months in two columns for a wide homepage, read down the
 * first and then the second, so newest-first still reads in order. A month
 * is never split. The break goes where the taller column is shortest, a
 * month weighing its posts plus one for its own padding and label; on a
 * tie the first column takes the extra. With one month the second column
 * is empty.
 */
export function splitMonths<M extends { posts: unknown[] }>(months: M[]): [M[], M[]] {
  const weight = (m: M) => m.posts.length + 1;
  const total = months.reduce((n, m) => n + weight(m), 0);
  let best = months.length;
  let tallest = total;
  let left = 0;
  for (let k = 1; k <= months.length; k++) {
    left += weight(months[k - 1]);
    const t = Math.max(left, total - left);
    if (t < tallest) [best, tallest] = [k, t];
  }
  return [months.slice(0, best), months.slice(best)];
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

/**
 * A post's contents come in two places, with two costs. From 1180px they're
 * a rail in the empty margin right of the text, which costs the reader
 * nothing, so any post with a few sections to skim gets one. Below that
 * they're a box at the top of the article, which pushes the article down,
 * so only a long post with enough sections earns it.
 */
export const CONTENTS_RAIL_MIN_HEADINGS = 3;
export const CONTENTS_MIN_WORDS = 1200;
export const CONTENTS_MIN_HEADINGS = 4;

type Contents = { words?: number; headings?: Heading[] };

/** The box at the top of the article, below 1180px. */
export function showContents(post: Contents): boolean {
  return (post.words ?? 0) >= CONTENTS_MIN_WORDS && (post.headings?.length ?? 0) >= CONTENTS_MIN_HEADINGS;
}

/** The rail beside the text, from 1180px. Every post with a box has a rail. */
export function showContentsRail(post: Contents): boolean {
  return showContents(post) || (post.headings?.length ?? 0) >= CONTENTS_RAIL_MIN_HEADINGS;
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
