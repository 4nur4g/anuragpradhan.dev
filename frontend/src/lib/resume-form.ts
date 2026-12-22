// How /admin/resume presents schema/resume.schema.json as a form.
//
// The schema says what a resume is; this says how to edit one: labels,
// which fields sit side by side, how a collapsed entry is titled. The
// editor (lib/resume-editor.ts) builds its form from the two, so a field or
// section added to the schema shows up with nothing to change here. Add to
// this file only to make it look better: a label, a place in a row.
//
// Kept out of the schema itself, where `title` would rename the generated
// TypeScript types. Everything here is plain data and pure functions, so
// `pnpm test` covers it without a browser.

export type Schema = Record<string, any>;

/** How one kind of object (a schema definition, or "Resume" for the root) is edited. */
export interface Hints {
  /** Fields that share a row, in order. Fields left out follow, one per row. */
  rows?: string[][];
  /** A list of these is "cards" (collapsed to a title, opened to edit) or
   *  "rows" (every field on one line). Cards unless said otherwise. */
  list?: "cards" | "rows";
  /** A collapsed card's title and the quieter line beside it. */
  title?: string;
  subtitle?: string;
  /** What "add" adds: "+ add role". */
  noun?: string;
  /** For "rows": the width of each field's column, as a CSS grid template.
   *  Equal columns unless given. */
  columns?: string;
}

export const hints: Record<string, Hints> = {
  Resume: { rows: [["name", "site"], ["tagline"]] },
  Link: { list: "rows", rows: [["label", "name", "href", "print"]], noun: "link", columns: "88px 104px 1.5fr 1fr" },
  Role: {
    rows: [["title", "org"], ["org_note"], ["start", "end", "location"], ["bullets"], ["draft"]],
    title: "{{ title }}, {{ org }}",
    subtitle: "{{ start }} – {{ end }}",
    noun: "role",
  },
  Project: {
    rows: [["name", "url"], ["stack"], ["bullets"]],
    title: "{{ name }}",
    subtitle: "{{ stack }}",
    noun: "project",
  },
  Skill: { list: "rows", rows: [["area", "items"]], noun: "skill area", columns: "150px 1fr" },
  Education: {
    rows: [["degree", "school"], ["start", "end", "location"], ["logo"]],
    title: "{{ degree }}, {{ school }}",
    subtitle: "{{ start }} – {{ end }}",
    noun: "entry",
  },
};

/** The order sections come in on the page; any others follow in schema order. */
export const sectionOrder = ["experience", "projects", "skills", "education", "links", "layout"];

/** Labels where the humanized property name isn't good enough. */
export const labels: Record<string, string> = {
  org: "Organization",
  org_note: "What it does",
  href: "URL",
  print: "Text on the PDF",
  label: "Label",
  url: "Repository",
  bullets: "Highlights",
  draft: "Draft: only you can see this entry",
  items: "Skills",
  site: "Site",
};

/** Greyed-out examples, where the label alone leaves you guessing. */
export const placeholders: Record<string, string> = {
  start: "Jul 2023",
  end: "Present",
  location: "Bengaluru, India",
  href: "https://",
  url: "https://github.com/…",
  stack: "Go, Kafka, React",
  items: "Go, TypeScript, Python",
  area: "Languages",
  label: "github",
  print: "github.com/you",
  logo: "/logos/iit-roorkee.svg",
};

/** Long text gets a textarea that grows. */
export const multiline = new Set(["tagline"]);

/** A list of strings is edited as one field: "lines" (a line each, like a
 *  markdown list) or "tags" (comma-separated). Lines unless said otherwise. */
export const stringLists: Record<string, "lines" | "tags"> = { stack: "tags" };

/** Never edited by hand. */
export const hidden = new Set(["schema_version"]);

/** What a failed `pattern` means, in words. */
const patterns: Record<string, string> = {
  "^https://": "Must start with https://",
  "^(https://|mailto:)": "Must start with https:// or mailto:",
  "^[a-z0-9-]+$": "Lowercase letters, numbers and hyphens only",
  "^/logos/[a-z0-9-]+\\.(svg|png|webp)$": "A file in the site's /logos/ folder, such as /logos/iit-roorkee.svg",
};

/** "org_note" → "Org note" */
export const humanize = (key: string) => {
  const words = key.replace(/_/g, " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
};

export const labelFor = (key: string) => labels[key] ?? humanize(key);

/**
 * Fills a title such as "{{ title }}, {{ org }}" from an entry. A field
 * that isn't filled in yet is left out rather than printed as "undefined",
 * a list is joined with " · ", and an entry with nothing to show is "".
 */
export function renderTitle(template: string, entry: Record<string, unknown>): string {
  const filled = template.replace(/{{\s*(\w+)\s*}}/g, (_, key: string) => {
    const v = entry[key];
    if (Array.isArray(v)) return v.join(" · ");
    return v === undefined || v === null ? "" : String(v);
  });
  // "Engineer, " → "Engineer"; " – " → ""; "Jul 2023 – " → "Jul 2023"
  return filled.replace(/^[\s,.–-]+|[\s,.–-]+$/g, "");
}

// ------------------------------------------------------------------ schema

/** A property's schema with its $ref followed, and the definition's name if it had one. */
export function resolve(root: Schema, prop: Schema): { schema: Schema; name?: string } {
  const ref: string | undefined = prop.$ref;
  if (!ref) return { schema: prop };
  const name = ref.replace("#/definitions/", "");
  return { schema: root.definitions[name], name };
}

/** The fields of an object schema as rows, per its hints: hinted rows
 *  first, then every other field on a row of its own. */
export function fieldRows(schema: Schema, name: string): string[][] {
  const all = Object.keys(schema.properties ?? {}).filter((k) => !hidden.has(k));
  const hinted = (hints[name]?.rows ?? []).map((row) => row.filter((k) => all.includes(k))).filter((r) => r.length);
  const placed = new Set(hinted.flat());
  return [...hinted, ...all.filter((k) => !placed.has(k)).map((k) => [k])];
}

/** A new, empty value for a schema: what "add" adds. Required fields are
 *  there (and fail validation until filled in); optional ones are left out. */
export function blank(root: Schema, prop: Schema): unknown {
  const { schema } = resolve(root, prop);
  if (schema.type === "array") return [];
  if (schema.type === "boolean") return false;
  if (schema.type === "object") {
    const out: Record<string, unknown> = {};
    for (const key of schema.required ?? []) out[key] = blank(root, schema.properties[key]);
    return out;
  }
  return schema.enum ? schema.enum[0] : "";
}

// -------------------------------------------------------------- validation

/** Something wrong with one field: the object it's on, which field, and why. */
export interface Problem {
  owner: object;
  key: string;
  message: string;
}

/**
 * Checks a value against the schema the way the API will (required, length,
 * pattern, list sizes), so the form can say what's wrong beside the field
 * before anything is sent. The API still has the last word.
 */
export function validate(root: Schema, value: Record<string, any>, schema: Schema = root): Problem[] {
  const problems: Problem[] = [];
  const required = new Set<string>(schema.required ?? []);
  for (const [key, prop] of Object.entries<Schema>(schema.properties ?? {})) {
    if (hidden.has(key)) continue;
    const { schema: s } = resolve(root, prop);
    const v = value[key];
    const fail = (message: string) => problems.push({ owner: value, key, message });

    if (s.type === "string") {
      const text: string = v ?? "";
      if (!text) {
        if (required.has(key)) fail("Required");
        continue;
      }
      if (s.minLength && text.length < s.minLength) fail(`At least ${s.minLength} characters`);
      else if (s.maxLength && [...text].length > s.maxLength) fail(`Too long: ${[...text].length} of ${s.maxLength} characters`);
      else if (s.pattern && !new RegExp(s.pattern).test(text)) fail(patterns[s.pattern] ?? "Not in the expected format");
    } else if (s.type === "array") {
      const list: unknown[] = v ?? [];
      if (s.maxItems && list.length > s.maxItems) fail(`At most ${s.maxItems}; there are ${list.length}`);
      const { schema: item } = resolve(root, s.items ?? {});
      if (item.type === "string" && !item.enum) {
        const long = list.findIndex((x) => item.maxLength && [...String(x)].length > item.maxLength);
        if (long >= 0) fail(`Line ${long + 1} is too long: ${[...String(list[long])].length} of ${item.maxLength} characters`);
      } else if (item.type === "object") {
        for (const entry of list) problems.push(...validate(root, entry as Record<string, any>, item));
      }
    } else if (s.type === "object" && v) {
      problems.push(...validate(root, v, s));
    }
  }
  return problems;
}

// ------------------------------------------------------------ string lists

/** A bullet list as text: a "- " paragraph each, like a markdown list, with
 *  a blank line between so long bullets that wrap stay easy to tell apart. */
export const linesToText = (lines: string[]) => lines.map((l) => `- ${l}`).join("\n\n");

/** And back: a bullet per line that has text, with or without its "- ". */
export const textToLines = (text: string) =>
  text
    .split("\n")
    .map((l) => l.replace(/^\s*[-*•]\s+/, "").replace(/^\s*[-*•]$/, "").trim())
    .filter(Boolean);

export const tagsToText = (tags: string[]) => tags.join(", ");
export const textToTags = (text: string) =>
  text
    .split(",")
    .map((t) => t.trim())
    .filter(Boolean);
