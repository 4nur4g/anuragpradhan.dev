// Form handling shared by /admin/new and /admin/edit/[slug] when the editor
// is submitted as a plain form (no JavaScript). With JavaScript, the editor
// script posts the same fields as JSON to /admin/save/[slug] instead.
import { savePost, type AdminPostWithBody, type SaveInput } from "./api";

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
    tags: text("tags"),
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
