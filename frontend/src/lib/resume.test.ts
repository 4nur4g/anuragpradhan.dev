// node --test src/lib/resume.test.ts (pnpm test)
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { generate, output, schemaCopy, schemaSource } from "../../scripts/gen-types.mjs";
import {
  blank, fieldRows, hints, linesToText, renderTitle, resolve, tagsToText, textToLines, textToTags, validate,
} from "./resume-form.ts";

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

const schema = JSON.parse(schemaSource());
const def = (name: string) => schema.definitions[name];

test("every hint names fields the schema has", () => {
  for (const [name, hint] of Object.entries(hints)) {
    const s = name === "Resume" ? schema : def(name);
    assert.ok(s, `${name} is a definition`);
    for (const key of (hint.rows ?? []).flat()) assert.ok(s.properties[key], `${name}.${key} exists`);
    for (const t of [hint.title, hint.subtitle]) {
      for (const m of (t ?? "").matchAll(/{{\s*(\w+)\s*}}/g)) assert.ok(s.properties[m[1]!], `${name}.${m[1]} exists`);
    }
  }
});

test("a field the hints don't mention still gets a row", () => {
  const role = structuredClone(def("Role"));
  role.properties.team = { type: "string" };
  const rows = fieldRows(role, "Role");
  assert.deepEqual(rows[0], ["title", "org"]);
  assert.deepEqual(rows.at(-1), ["team"]);
  assert.ok(!fieldRows(schema, "Resume").flat().includes("schema_version"), "schema_version is never edited by hand");
});

test("entry titles leave out what isn't filled in yet", () => {
  const t = "{{ title }}, {{ org }}";
  assert.equal(renderTitle(t, { title: "Engineer", org: "Clueso" }), "Engineer, Clueso");
  assert.equal(renderTitle(t, { title: "Engineer", org: "" }), "Engineer");
  assert.equal(renderTitle(t, {}), "");
  assert.equal(renderTitle("{{ start }} – {{ end }}", { start: "Jul 2023" }), "Jul 2023");
  assert.equal(renderTitle("{{ stack }}", { stack: ["Go", "Kafka"] }), "Go · Kafka");
});

test("a new entry has its required fields, empty, and fails validation until filled", () => {
  const role = blank(schema, { $ref: "#/definitions/Role" }) as Record<string, unknown>;
  assert.deepEqual(role, { title: "", org: "", start: "", end: "", location: "", bullets: [] });
  const resume = { ...(blank(schema, schema) as object), experience: [role] } as Record<string, any>;
  const problems = validate(schema, resume).filter((p) => p.owner === role);
  assert.deepEqual(problems.map((p) => p.key).sort(), ["end", "location", "org", "start", "title"]);
  assert.ok(problems.every((p) => p.message === "Required"));
});

test("validation says what's wrong in words", () => {
  const link = { label: "Git Hub", name: "GitHub", href: "http://github.com/x", print: "x" };
  const project = { name: "P", url: "", stack: [], bullets: ["ok", "x".repeat(801)] };
  const resume = { ...(blank(schema, schema) as object), name: "A", site: "https://a.dev", tagline: "t", links: [link], projects: [project] };
  const by = Object.fromEntries(validate(schema, resume).map((p) => [p.key, p.message]));
  assert.equal(by.label, "Lowercase letters, numbers and hyphens only");
  assert.equal(by.href, "Must start with https:// or mailto:");
  assert.equal(by.bullets, "Line 2 is too long: 801 of 800 characters");
  assert.equal(by.url, undefined, "an empty optional field is fine");
  assert.equal(resolve(schema, schema.properties.layout).name, "Layout");
});

test("bullets and tags round-trip through their text", () => {
  const bullets = ["**Led it**, from a to b.", "Built the other thing."];
  assert.equal(linesToText(bullets), "- **Led it**, from a to b.\n\n- Built the other thing.");
  assert.deepEqual(textToLines(linesToText(bullets)), bullets);
  assert.deepEqual(textToLines("first\n\n  - second \n* third\n- "), ["first", "second", "third"]);
  assert.deepEqual(textToTags(tagsToText(["Go", "Kafka"]) + ", , React "), ["Go", "Kafka", "React"]);
});
