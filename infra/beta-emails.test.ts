// node --test *.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { parseBetaEmails } from "./beta-emails.ts";

test("splits on commas, trims and lowercases", () => {
  assert.deepEqual(parseBetaEmails(" A@Example.com ,b@example.org"), ["a@example.com", "b@example.org"]);
});

test("one address", () => {
  assert.deepEqual(parseBetaEmails("someone@example.com"), ["someone@example.com"]);
});

test("unset, empty, blank and bare commas all give no one", () => {
  for (const raw of [undefined, "", "   ", ",", " , ,"]) assert.deepEqual(parseBetaEmails(raw), [], String(raw));
});

test("skips blank entries and duplicates", () => {
  assert.deepEqual(parseBetaEmails("a@example.com,,A@EXAMPLE.COM, b@example.com,"), ["a@example.com", "b@example.com"]);
});

test("rejects anything that isn't an address, without echoing it", () => {
  for (const raw of ["a@example.com;b@example.com", "nope", "a@b", "a b@example.com", "@example.com", "a@@example.com"]) {
    assert.throws(
      () => parseBetaEmails(raw),
      (e: Error) => /^BETA_EMAILS: entry \d+ of \d+ isn't an email address\.$/.test(e.message) && !e.message.includes(raw),
      raw,
    );
  }
});

test("names the bad entry's position", () => {
  assert.throws(() => parseBetaEmails("a@example.com, oops"), /entry 2 of 2/);
});
