// Generates src/lib/resume.gen.ts from schema/resume.schema.json, the shape
// the Go API shares (backend/internal/resume), and copies the schema to
// src/lib/resume.schema.json for the editor's form: the site's Docker build
// sees only frontend/. Run `pnpm gen:types` from the repository root, which
// also regenerates the Go side.
//
//   node scripts/gen-types.mjs           write the file
//   node scripts/gen-types.mjs --check   fail if it's out of date (pnpm test)

import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { compileFromFile } from "json-schema-to-typescript";

const schema = fileURLToPath(new URL("../../schema/resume.schema.json", import.meta.url));
export const output = fileURLToPath(new URL("../src/lib/resume.gen.ts", import.meta.url));
export const schemaCopy = fileURLToPath(new URL("../src/lib/resume.schema.json", import.meta.url));

export const schemaSource = () => readFileSync(schema, "utf8");

export async function generate() {
  return compileFromFile(schema, {
    // Keep `maxItems` as a doc comment, not a union of every tuple length.
    maxItems: -1,
    unreachableDefinitions: true,
    bannerComment:
      "// Generated from schema/resume.schema.json by scripts/gen-types.mjs. Do not edit:\n// change the schema and run `pnpm gen:types` from the repository root.",
  });
}

if (import.meta.url === `file://${process.argv[1]}`) {
  const ts = await generate();
  if (process.argv.includes("--check")) {
    if (readFileSync(output, "utf8") !== ts || readFileSync(schemaCopy, "utf8") !== schemaSource()) {
      console.error("src/lib/resume.gen.ts is out of date: run `pnpm gen:types` from the repository root.");
      process.exit(1);
    }
  } else {
    writeFileSync(output, ts);
    writeFileSync(schemaCopy, schemaSource());
  }
}
