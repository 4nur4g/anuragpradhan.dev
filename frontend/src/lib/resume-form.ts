// How /admin/resume presents schema/resume.schema.json as a form.
//
// The schema says what a resume is; this says how to edit one: labels, which
// fields are textareas, how list items are titled. json-editor reads both
// from one JSON Schema, so formSchema() returns a copy of the schema with
// json-editor's presentation keywords added. Kept out of the schema itself,
// where `title` would rename the generated TypeScript types.
//
// A new field or section needs nothing here to appear in the form. Add an
// entry below only to give it a better label or a textarea.

type Schema = Record<string, any>;

/** Labels where the humanized property name isn't good enough. */
const labels: Record<string, string> = {
  org: "Organization",
  org_note: "What the organization does",
  href: "Link",
  print: "Text on the PDF",
  label: "Label on screen",
  name: "Name",
  url: "Repository URL",
  stack: "Stack",
  lead: "Bold lead-in",
  draft: "Draft (shown only to you)",
  main: "PDF: main column",
  side: "PDF: side column",
  screen: "Screen order",
  items: "Items",
};

/** Long text gets a textarea. */
const textareas = new Set(["tagline", "text"]);

/** Long lists start collapsed; each item's title says what it is. */
const collapsed = new Set(["Link", "Role", "Project", "Education", "Layout"]);

/** Each list item is titled by its own fields, so collapsed items are readable. */
const itemTitles: Record<string, string> = {
  Link: "{{ self.name }}",
  Role: "{{ self.title }}, {{ self.org }}",
  Project: "{{ self.name }}",
  Skill: "{{ self.area }}",
  Education: "{{ self.degree }}, {{ self.school }}",
  Bullet: "{{ self.lead || self.text }}",
};

/**
 * Fills an item title such as "{{ self.title }}, {{ self.org }}" or
 * "{{ self.lead || self.text }}". Unlike
 * json-editor's own engine, a field that isn't filled in yet is left out
 * rather than printed as "undefined", and an item with nothing to show is
 * "New item".
 */
export function renderTitle(template: string, vars: Record<string, any>): string {
  const lookup = (path: string) => path.split(".").reduce((o, k) => o?.[k], vars as any);
  // "{{ a || b }}" is the first of a and b that's filled in.
  const filled = template.replace(/{{([^}]+)}}/g, (_, paths: string) => {
    for (const path of paths.split("||")) {
      const v = lookup(path.trim());
      if (v !== undefined && v !== null && v !== "") return String(v);
    }
    return "";
  });
  // "Engineer, " → "Engineer"; ", " → ""; "3. " → "3"
  return filled.replace(/^[\s,.]+|[\s,.]+$/g, "") || "New item";
}

/** "org_note" → "Org note" */
export const humanize = (key: string) => {
  const words = key.replace(/_/g, " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
};

function decorateObject(schema: Schema, name?: string): void {
  const props: Record<string, Schema> = schema.properties ?? {};
  // Every field shows, optional ones too, and empty ones are left out of the
  // value rather than saved as "" (which "^https://" would reject).
  schema.defaultProperties = Object.keys(props);
  schema.options = { ...schema.options, remove_empty_properties: true };
  if (name && itemTitles[name]) schema.headerTemplate = itemTitles[name];
  if (name && collapsed.has(name)) schema.options.collapsed = true;

  for (const [key, prop] of Object.entries(props)) {
    prop.title ??= labels[key] ?? humanize(key);
    if (textareas.has(key)) prop.format = "textarea";
    // A short list of words or choices, e.g. a project's stack or a column's
    // sections: one row each.
    if (prop.type === "array" && (prop.items?.type === "string" || prop.items?.$ref === "#/definitions/SectionKey")) {
      prop.format = "table";
    }
  }
}

/** The schema, ready for json-editor. Doesn't change its argument. */
export function formSchema(source: Schema): Schema {
  const schema: Schema = structuredClone(source);
  decorateObject(schema);
  schema.title = "Resume";
  // Notes for whoever edits the schema, not the resume.
  delete schema.description;
  delete schema.definitions?.SectionKey?.description;
  // Only ever written by migrations and upgrades, never by hand.
  schema.properties.schema_version.options = { hidden: true };
  for (const [name, def] of Object.entries<Schema>(schema.definitions ?? {})) {
    if (def.type === "object") decorateObject(def, name);
  }
  return schema;
}
