// node --test src/lib/resume.test.ts (pnpm test)
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { generate, output } from "../../scripts/gen-types.mjs";

// The Go side has the same check: TestGeneratedCodeIsCurrent.
test("resume.gen.ts matches schema/resume.schema.json", async () => {
  assert.equal(
    readFileSync(output, "utf8"),
    await generate(),
    "src/lib/resume.gen.ts is out of date: run `pnpm gen:types` from the repository root",
  );
});
