// Server-side client for the Go API. Only ever runs inside Astro's server —
// on Railway the API is on the private network and unreachable from browsers.
import { ADMIN_API_TOKEN, API_URL } from "astro:env/server";
import type { Resume } from "./resume.gen";

export interface Post {
  slug: string;
  title: string;
  description: string;
  tags: string[];
  reading_time: number;
  published_at: string;
  updated_at: string;
  /** Share card URL; "" for posts published before cards existed. */
  og_image: string;
}

export interface PostWithContent extends Post {
  content_html: string;
}

async function get<T>(path: string): Promise<T | undefined> {
  const res = await fetch(new URL(path, API_URL), {
    signal: AbortSignal.timeout(5000),
    headers: { accept: "application/json" },
  });
  if (res.status === 404) return undefined;
  if (!res.ok) throw new Error(`API ${path} → ${res.status}`);
  return (await res.json()) as T;
}

export async function listPosts(): Promise<Post[]> {
  return (await get<Post[]>("/api/posts")) ?? [];
}

export async function getPost(slug: string): Promise<PostWithContent | undefined> {
  return get<PostWithContent>(`/api/posts/${encodeURIComponent(slug)}`);
}

// ------------------------------------------------------------------ resume
// The resume lives in the API's database (backend/internal/resume); its
// shape is schema/resume.schema.json, generated into resume.gen.ts.

/** A published resume. */
export interface ResumeVersion {
  version: number;
  published_at: string;
  published_via: "seed" | "web" | "mcp";
  pdf: { status: "none" | "pending" | "ready" | "failed"; error?: string; pages?: number; generated_at?: string };
  resume: Resume;
}

/**
 * The resume readers see. An admin gets the same version with its draft
 * roles still in; everyone else gets it without them.
 */
export async function getResume(admin: boolean): Promise<ResumeVersion> {
  const v = admin
    ? await adminJSON<ResumeVersion>("/admin/api/resume/versions/latest")
    : await get<ResumeVersion>("/api/resume");
  // Migration 0006 seeds version 1, so there is always one.
  if (!v) throw new Error("API has no published resume");
  return v;
}

/** One published version, draft roles included. */
export function getResumeVersion(version: number): Promise<ResumeVersion | undefined> {
  return adminJSON<ResumeVersion>(`/admin/api/resume/versions/${version}`);
}

/** The newest printed PDF, streamed from the API; undefined until there is one. */
export async function getResumePDF(): Promise<Response | undefined> {
  const res = await fetch(new URL("/api/resume.pdf", API_URL), { signal: AbortSignal.timeout(15_000) });
  if (res.status === 404) return undefined;
  if (!res.ok) throw new Error(`API /api/resume.pdf → ${res.status}`);
  return res;
}

/** The working copy, saved as often as the editor likes and never public. */
export interface ResumeDraft {
  revision: number;
  /** The revision last published; less than revision when there are unpublished changes. */
  published_revision: number;
  updated_at: string;
  edited_via: "seed" | "web" | "mcp";
  resume: Resume;
}

// ------------------------------------------------------------------- admin
// The editor's routes on the API (backend/internal/api/admin.go). Callers
// must already have checked locals.admin; the token proves to the API that
// the request comes from this server.

export interface AdminPost extends Omit<Post, "published_at"> {
  /** null for an undated draft. */
  published_at: string | null;
  status: "draft" | "published";
  revision: number;
  edited_via: "cli" | "web" | "mcp";
  /**
   * In the list, when a save made with no editor open left mermaid diagrams
   * undrawn: queued for the API's browser, some that don't parse, or a
   * browser that kept failing. Opening the post in the editor draws them.
   */
  diagrams?: "drawing" | "errors" | "failed";
}

export interface AdminPostWithBody extends AdminPost {
  markdown: string;
  content_html?: string;
}

/** "draft", "scheduled" (published but dated in the future), or "live". */
export type Visibility = "draft" | "scheduled" | "live";

export function visibility(p: AdminPost): Visibility {
  if (p.status === "draft") return "draft";
  // Dates are midnight UTC on the author's calendar; close enough for a label.
  return p.published_at && new Date(p.published_at).getTime() > Date.now() ? "scheduled" : "live";
}

function adminFetch(path: string, init: RequestInit = {}, timeout = 15_000): Promise<Response> {
  const headers = new Headers(init.headers);
  headers.set("X-Admin-Token", ADMIN_API_TOKEN ?? "");
  headers.set("accept", "application/json");
  return fetch(new URL(path, API_URL), { ...init, headers, signal: AbortSignal.timeout(timeout) });
}

async function adminJSON<T>(path: string): Promise<T | undefined> {
  const res = await adminFetch(path);
  if (res.status === 404) return undefined;
  if (!res.ok) throw new Error(`API ${path} → ${res.status}`);
  return (await res.json()) as T;
}

export async function listAll(): Promise<AdminPost[]> {
  return (await adminJSON<AdminPost[]>("/admin/api/posts")) ?? [];
}

export function getAny(slug: string, opts: { html?: boolean } = {}): Promise<AdminPostWithBody | undefined> {
  return adminJSON<AdminPostWithBody>(`/admin/api/posts/${encodeURIComponent(slug)}${opts.html ? "?html=1" : ""}`);
}

export interface SaveInput {
  title: string;
  description: string;
  tags: string[];
  status: string;
  /** YYYY-MM-DD, or "". */
  published_at: string;
  markdown: string;
  /** The revision the editor loaded; 0 for a new post. */
  revision: number;
}

/** The API's answer, passed through: { revision, warning? } or { error, revision? }. */
export interface ApiResult {
  status: number;
  body: { revision?: number; warning?: string; error?: string; ref?: string; html?: string };
}

async function result(res: Response): Promise<ApiResult> {
  const body = await res.json().catch(() => ({ error: `The API answered ${res.status}.` }));
  return { status: res.status, body };
}

export async function savePost(slug: string, input: SaveInput): Promise<ApiResult> {
  const init = { method: "PUT", headers: { "content-type": "application/json" }, body: JSON.stringify(input) };
  // A save draws the share card, checks images, writes R2 and purges the
  // edge. Timing out early would report a failure for a save that landed.
  return result(await adminFetch(`/admin/api/posts/${encodeURIComponent(slug)}`, init, 60_000));
}

export async function previewPost(slug: string, markdown: string): Promise<ApiResult> {
  return result(
    await adminFetch("/admin/api/preview", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ slug, markdown }),
    }),
  );
}

export async function uploadImage(slug: string, file: File): Promise<ApiResult> {
  const form = new FormData();
  form.set("file", file, file.name);
  return result(
    await adminFetch(`/admin/api/posts/${encodeURIComponent(slug)}/images`, { method: "POST", body: form }, 60_000),
  );
}

/** The mermaid blocks in markdown that have no stored drawing (src/lib/diagram.ts). */
export async function missingDiagrams(slug: string, markdown: string): Promise<ApiResult> {
  return result(
    await adminFetch(`/admin/api/posts/${encodeURIComponent(slug)}/diagrams/missing`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ markdown }),
    }),
  );
}

/** Stores one diagram the editor drew; the API checks both drawings. */
export async function putDiagram(slug: string, d: { source: string; light: string; dark: string }): Promise<ApiResult> {
  return result(
    await adminFetch(`/admin/api/posts/${encodeURIComponent(slug)}/diagrams`, {
      method: "PUT",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(d),
    }),
  );
}

/** The elements of a drawing being made over MCP (pages/draw-excalidraw.astro). */
export function getExcalidrawScene(slug: string, name: string, hash: string): Promise<{ elements: unknown[] } | undefined> {
  return adminJSON<{ elements: unknown[] }>(
    `/admin/api/posts/${encodeURIComponent(slug)}/excalidraw/${encodeURIComponent(name)}/${encodeURIComponent(hash)}`,
  );
}

export function getResumeDraft(): Promise<ResumeDraft | undefined> {
  return adminJSON<ResumeDraft>("/admin/api/resume");
}

/** Every published version, newest first, without content. */
export async function listResumeVersions(): Promise<Omit<ResumeVersion, "resume">[]> {
  return (await adminJSON<Omit<ResumeVersion, "resume">[]>("/admin/api/resume/versions")) ?? [];
}

/** The resume editor's writes, passed through: { revision, version?, warning? } or { error, revision? }. */
export interface ResumeResult {
  status: number;
  body: { revision?: number; version?: Omit<ResumeVersion, "resume">; warning?: string; error?: string };
}

function resumeWrite(path: string, method: string, body: unknown): Promise<ResumeResult> {
  const init = { method, headers: { "content-type": "application/json" }, body: JSON.stringify(body) };
  // Publishing purges the edge; don't time out a write that may have landed.
  return adminFetch(path, init, 60_000).then(result) as Promise<ResumeResult>;
}

export const saveResumeDraft = (resume: unknown, revision: number) =>
  resumeWrite("/admin/api/resume", "PUT", { resume, revision });

export const publishResume = (revision: number) => resumeWrite("/admin/api/resume/publish", "POST", { revision });

export const restoreResume = (version: number, revision: number) =>
  resumeWrite(`/admin/api/resume/versions/${version}/restore`, "POST", { revision });

/** Prints a version to PDF again (after a failed print). 202 when started. */
export const printResume = (version: number) => resumeWrite(`/admin/api/resume/versions/${version}/pdf`, "POST", {});

/** The MCP server's sign-in, checked or approved by the API (backend/internal/oauth). */
export type AuthorizeAnswer =
  | { ok: true; client_name: string; issuer: string; code?: string }
  | { ok: false; error: string; error_description: string; redirect: boolean };

export async function authorize(
  params: Omit<import("./oauth").AuthorizeParams, "state">,
  approve: boolean,
): Promise<AuthorizeAnswer> {
  const res = await adminFetch("/admin/api/oauth/authorize", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ ...params, approve }),
  });
  if (res.status === 200) return { ok: true, ...(await res.json()) };
  if (res.status === 400) return { ok: false, ...(await res.json()) };
  // 404: the API has no MCP server configured.
  return { ok: false, error: "server_error", error_description: `The API answered ${res.status}.`, redirect: false };
}

// Dates are formatted in UTC: a post dated 2026-10-01 is midnight UTC, and
// would read as Sep 30 if formatted in a western timezone.
const short = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric", year: "numeric", timeZone: "UTC" });
const long = new Intl.DateTimeFormat("en-US", { month: "long", day: "numeric", year: "numeric", timeZone: "UTC" });

export const formatDate = (iso: string) => short.format(new Date(iso));
export const formatDateLong = (iso: string) => long.format(new Date(iso));
export const isoDate = (iso: string) => iso.slice(0, 10);
