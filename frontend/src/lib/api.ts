// Server-side client for the Go API. Only ever runs inside Astro's server —
// on Railway the API is on the private network and unreachable from browsers.
import { API_URL } from "astro:env/server";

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

// Dates are formatted in UTC: a post dated 2026-10-01 is midnight UTC, and
// would read as Sep 30 if formatted in a western timezone.
const short = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric", year: "numeric", timeZone: "UTC" });
const long = new Intl.DateTimeFormat("en-US", { month: "long", day: "numeric", year: "numeric", timeZone: "UTC" });

export const formatDate = (iso: string) => short.format(new Date(iso));
export const formatDateLong = (iso: string) => long.format(new Date(iso));
export const isoDate = (iso: string) => iso.slice(0, 10);
