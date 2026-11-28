// node --test src/lib/print.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { printToken, verifyPrintToken } from "./print.ts";

// The API makes these tokens; backend TestPrintTokenMatchesSite pins the same value.
test("print tokens match the API's", () => {
  assert.equal(printToken("test-secret", 7), "7.49c3745becc6a0242cc645c77ec3b09f");
});

test("only a token signed with the secret verifies", () => {
  const t = printToken("test-secret", 7);
  assert.equal(verifyPrintToken(t, "test-secret"), 7);
  assert.equal(verifyPrintToken(t, "other-secret"), undefined);
  assert.equal(verifyPrintToken(t, undefined), undefined, "no secret, no printing");
  assert.equal(verifyPrintToken(t.replace(/^7/, "8"), "test-secret"), undefined, "another version");
  assert.equal(verifyPrintToken("7", "test-secret"), undefined);
  assert.equal(verifyPrintToken("0." + "0".repeat(32), "test-secret"), undefined);
});
