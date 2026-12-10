// Form handling shared by /admin/new and /admin/edit/[slug] when the editor
// is submitted as a plain form (no JavaScript). With JavaScript, the editor
// script posts the same fields as JSON to /admin/save/[slug] instead.
import {
  adminGetStartHere,
  adminListSeries,
  adminListTags,
  getAny,
  savePost,
  type AdminPostWithBody,
  type AdminTag,
  type SaveInput,
  type SeriesPlace,
} from "./api";

/** What the editor form shows. */
export interface EditorValues {
  slug: string;
  title: string;
  description: string;
  tags: string;
  status: "draft" | "published";
  published_at: string;
  markdown: string;
  revision: number;
}

export const emptyValues: EditorValues = {
  slug: "",
  title: "",
  description: "",
  tags: "",
  status: "draft",
  published_at: "",
  markdown: "",
  revision: 0,
};

export function valuesFromPost(p: AdminPostWithBody): EditorValues {
  return {
    slug: p.slug,
    title: p.title,
    description: p.description,
    tags: p.tags.join(", "),
    status: p.status,
    published_at: p.published_at ? p.published_at.slice(0, 10) : "",
    markdown: p.markdown,
    revision: p.revision,
  };
}

export function valuesFromForm(form: FormData): EditorValues {
  const text = (k: string) => String(form.get(k) ?? "");
  return {
    slug: text("slug").trim(),
    // One line each, though the editor shows them as wrapping text boxes.
    title: text("title").replace(/\s*[\r\n]+\s*/g, " "),
    description: text("description").replace(/\s*[\r\n]+\s*/g, " "),
    // Chips (one "tag" per ticked box) when the managed list has tags; the
    // free-text box when it doesn't.
    tags: form.has("tag_chips") ? form.getAll("tag").map(String).join(", ") : text("tags"),
    // The clicked button names the status: "Save draft" or "Publish".
    status: text("status") === "published" ? "published" : "draft",
    published_at: text("published_at"),
    // Browsers submit textarea line breaks as CRLF.
    markdown: text("markdown").replace(/\r\n/g, "\n"),
    revision: Number(text("revision")) || 0,
  };
}

export function toSaveInput(v: EditorValues): SaveInput {
  return {
    title: v.title,
    description: v.description,
    tags: v.tags.split(",").map((t) => t.trim()).filter(Boolean),
    status: v.status,
    published_at: v.published_at,
    markdown: v.markdown,
    revision: v.revision,
  };
}

export type SubmitOutcome =
  | { redirect: string }
  | { error: string; values: EditorValues; status: number };

/** Saves a submitted editor form: a redirect on success, or the error and what was typed. */
export async function submitEditor(form: FormData): Promise<SubmitOutcome> {
  const values = valuesFromForm(form);
  const { status, body } = await savePost(values.slug, toSaveInput(values));
  if (status === 200) {
    const q = new URLSearchParams({ saved: String(body.revision) });
    if (body.warning) q.set("warning", body.warning);
    return { redirect: `/admin/edit/${values.slug}?${q}` };
  }
  return { error: body.error ?? `Save failed (${status}).`, values, status };
}

/** What the settings drawer shows beside the post's own fields. */
export interface EditorCuration {
  /** The managed list; empty means tags are typed freely. */
  tags: Pick<AdminTag, "slug" | "label">[];
  /** Every series, with the revision a move into it needs. */
  series: SeriesOption[];
  /** The post's series, with that series' revision; absent if in none. */
  place?: SeriesPlace & { revision: number };
  /** Its place in Start here, from 1, and how many there are. */
  startHere?: { at: number; of: number };
}

export interface SeriesOption {
  slug: string;
  title: string;
  revision: number;
  parts: number;
}

export const seriesOptions = (all: Awaited<ReturnType<typeof adminListSeries>>): SeriesOption[] =>
  all.map((s) => ({ slug: s.slug, title: s.title, revision: s.revision, parts: s.posts.length }));

/**
 * The drawer's curation for a post (or a new one, with no slug). A failure
 * to load it leaves the drawer as it was before curation: free-text tags.
 */
export async function editorCuration(slug?: string, post?: AdminPostWithBody): Promise<EditorCuration> {
  try {
    const [tags, series, start, p] = await Promise.all([
      adminListTags(),
      adminListSeries(),
      slug ? adminGetStartHere() : undefined,
      slug && !post ? getAny(slug) : post,
    ]);
    const at = start?.posts.findIndex((x) => x.slug === slug) ?? -1;
    return {
      tags: tags.tags.map(({ slug, label }) => ({ slug, label })),
      series: seriesOptions(series),
      place: p?.series,
      startHere: at >= 0 ? { at: at + 1, of: start!.posts.length } : undefined,
    };
  } catch {
    return { tags: [], series: [] };
  }
}
