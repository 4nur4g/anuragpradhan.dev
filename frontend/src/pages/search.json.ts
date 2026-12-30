import type { APIRoute } from "astro";
import { formatDate, getHome, getResume, listPosts, listTags } from "../lib/api";
import { artBox, buildShelf } from "../lib/bookshelf";
import { cacheAtEdge, PAGE } from "../lib/cache";
import { tagLabel } from "../lib/reader";
import type { Entry } from "../lib/search";

// What the command menu searches (lib/command-menu.ts), fetched the first
// time it opens. Only what's on the site, even for an admin.
export const GET: APIRoute = async () => {
  const [posts, tags, home, links] = await Promise.all([
    listPosts(), listTags(), getHome(),
    // As on the homepage: without the resume, just no contact links.
    getResume(false).then((v) => v.resume.links, () => undefined),
  ]);
  const covers = new Map(buildShelf(posts, tags).groups.flatMap((g) => g.books.map((b) =>
    [b.post.slug, { paper: b.paper, art: b.small.join(""), box: artBox(b.small) }])));
  const parts = (n: number, one: string) => `${n} ${n === 1 ? one : `${one}s`}`;
  const entries: Entry[] = [
    ...posts.map((p): Entry => ({
      kind: "post", title: p.title, href: `/blog/${p.slug}`, note: formatDate(p.published_at),
      text: `${p.description} ${p.tags.map((t) => tagLabel(tags, t)).join(" ")}`, ...covers.get(p.slug),
    })),
    ...home.series.map((s): Entry => ({ kind: "series", title: s.title, href: `/series/${s.slug}`, note: parts(s.count, "part"), text: `${s.description} series` })),
    ...tags.map((t): Entry => ({ kind: "topic", title: t.label, href: `/topics/${t.slug}`, note: parts(t.count, "post"), text: `${t.description} topic tag` })),
    ...(links ?? []).map((l): Entry => l.href.startsWith("mailto:")
      ? { kind: "link", title: "Say hello by email", href: l.href, text: "contact mail" }
      : { kind: "link", title: /github/.test(l.href) ? "GitHub" : /linkedin/.test(l.href) ? "LinkedIn" : /\/\/(x|twitter)\.com/.test(l.href) ? "X" : new URL(l.href).hostname, href: l.href, text: "profile contact social twitter" }),
  ];
  const response = Response.json(entries);
  if (links) cacheAtEdge(response.headers, PAGE);
  return response;
};
