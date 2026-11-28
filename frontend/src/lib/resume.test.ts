// node --test src/lib/resume.test.ts (pnpm test)
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { generate, output, schemaCopy, schemaSource } from "../../scripts/gen-types.mjs";
import { formSchema, humanize, renderTitle } from "./resume-form.ts";

// The Go side has the same check: TestGeneratedCodeIsCurrent.
test("resume.gen.ts matches schema/resume.schema.json", async () => {
  assert.equal(
    readFileSync(output, "utf8"),
    await generate(),
    "src/lib/resume.gen.ts is out of date: run `pnpm gen:types` from the repository root",
  );
});

test("resume.schema.json is a current copy of schema/resume.schema.json", () => {
  assert.equal(readFileSync(schemaCopy, "utf8"), schemaSource(), "run `pnpm gen:types` from the repository root");
});

test("the form schema labels every field and leaves the schema alone", () => {
  const source = JSON.parse(schemaSource());
  const before = JSON.stringify(source);
  const form = formSchema(source);
  assert.equal(JSON.stringify(source), before, "formSchema changed its argument");

  const objects = [form, ...Object.values<any>(form.definitions).filter((d) => d.type === "object")];
  for (const o of objects) {
    assert.deepEqual(o.defaultProperties, Object.keys(o.properties), "every field shows, optional ones too");
    assert.equal(o.options.remove_empty_properties, true, "empty optional fields are left out, not saved as \"\"");
    for (const [key, p] of Object.entries<any>(o.properties)) assert.ok(p.title, `${key} has a label`);
  }
  assert.equal(form.definitions.Role.properties.org_note.title, "What the organization does");
  assert.equal(form.definitions.Bullet.properties.text.format, "textarea");
  assert.equal(form.definitions.Project.properties.stack.format, "table");
  assert.equal(form.definitions.Layout.properties.screen.format, "table");
  assert.equal(form.definitions.Role.options.collapsed, true);
  assert.equal(form.definitions.Role.headerTemplate, "{{ self.title }}, {{ self.org }}");
  assert.equal(form.properties.schema_version.options.hidden, true);
  assert.equal(humanize("org_note"), "Org note");
});

test("item titles leave out what isn't filled in yet", () => {
  const t = "{{ self.title }}, {{ self.org }}";
  assert.equal(renderTitle(t, { self: { title: "Engineer", org: "Clueso" } }), "Engineer, Clueso");
  assert.equal(renderTitle(t, { self: { title: "Engineer" } }), "Engineer");
  assert.equal(renderTitle(t, { self: {} }), "New item");
  const bullet = "{{ self.lead || self.text }}";
  assert.equal(renderTitle(bullet, { self: { lead: "Led it,", text: "and more" } }), "Led it");
  assert.equal(renderTitle(bullet, { self: { text: "No lead here." } }), "No lead here");
  assert.equal(renderTitle(bullet, { self: {} }), "New item");
});
