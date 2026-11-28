// node --test src/lib/print.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { drawToken, printToken, verifyDrawToken, verifyPrintToken } from "./print.ts";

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

// backend TestDrawTokenMatchesSite pins the same value.
test("drawing tokens match the API's", () => {
  assert.equal(drawToken("test-secret", "my-post", 1800000000), "my-post.1800000000.d5f5d561ec944d96b9731610c8366ba5");
});

const DRAW = drawToken("test-secret", "my-post", 1800000000);

test("only a live token signed with the secret verifies", () => {
  const before = 1800000000 * 1000 - 1;
  assert.equal(verifyDrawToken(DRAW, "test-secret", before), "my-post");
  assert.equal(verifyDrawToken(DRAW, "test-secret", 1800000001 * 1000), undefined, "run out");
  assert.equal(verifyDrawToken(DRAW, "other-secret", before), undefined);
  assert.equal(verifyDrawToken(DRAW, undefined, before), undefined);
  assert.equal(verifyDrawToken(DRAW.replace("my-post", "my-other"), "test-secret", before), undefined, "another post");
  assert.equal(verifyDrawToken(DRAW.replace(".1800000000.", ".1900000000."), "test-secret", before), undefined, "a later expiry");
  assert.equal(verifyDrawToken("my-post", "test-secret", before), undefined);
});
