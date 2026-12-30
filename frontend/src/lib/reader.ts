// What the public pages work out from the API's lists: a post's related
// posts, its table of contents, and the feed's full text.
// Plain functions over plain data, so they're tested without the API
// (reader.test.ts).
import type { Heading, Post, SeriesSummary, Tag } from "./api";
import { skyFor } from "./skies.ts";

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

/** Tags most used first (Tags). */
export function tagsByCount(tags: Tag[]): Tag[] {
  return [...tags].sort((a, b) => b.count - a.count || a.label.localeCompare(b.label));
}

/** Every series as /series shows it: in the owner's order, set in the admin,
 *  as the API gives it and the homepage's Series view has it. Never sorted:
 *  a series' place there gives its cover's gradient, on /series and on its
 *  own page (seriesSky). Topics are ordered by posts instead (tagsByCount). */
export function seriesCovers(series: SeriesSummary[]) {
  return series.map((s) => ({
    href: `/series/${s.slug}`,
    title: s.title,
    count: `${s.count} ${s.count === 1 ? "part" : "parts"}`,
    description: s.description,
  }));
}

/** A series' gradient: its cover's on /series, for its place in the
 *  owner's order. */
export function seriesSky(series: Pick<SeriesSummary, "slug">[], slug: string | undefined): string {
  return skyFor(Math.max(0, series.findIndex((s) => s.slug === slug)));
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
