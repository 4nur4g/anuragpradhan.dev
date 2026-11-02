// node --test src/lib/auth.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { hashPassword, issueSession, Lockout, sameString, SESSION_SECONDS, verifyPassword, verifySession } from "./auth.ts";

const SECRET = "s".repeat(64);

test("a password verifies against its own hash only", async () => {
  const hash = await hashPassword("correct horse");
  assert.match(hash, /^scrypt:32768:8:1:[\w-]+:[\w-]+$/);
  assert.equal(await verifyPassword("correct horse", hash), true);
  assert.equal(await verifyPassword("correct horsE", hash), false);
  assert.equal(await verifyPassword("correct horse", "not-a-hash"), false);
  assert.notEqual(await hashPassword("correct horse"), hash, "salted: the same password hashes differently");
});

test("a session verifies until it expires", () => {
  const now = Date.UTC(2026, 10, 2);
  const s = issueSession(SECRET, now);
  assert.equal(verifySession(s, SECRET, now), true);
  assert.equal(verifySession(s, SECRET, now + (SESSION_SECONDS - 1) * 1000), true);
  assert.equal(verifySession(s, SECRET, now + SESSION_SECONDS * 1000), false);
});

test("a tampered or foreign session fails", () => {
  const now = Date.now();
  const s = issueSession(SECRET, now);
  const [v, exp, sig] = s.split(".");
  assert.equal(verifySession(`${v}.${Number(exp) + 999999}.${sig}`, SECRET, now), false, "extended expiry");
  assert.equal(verifySession(s, "x".repeat(64), now), false, "another secret");
  assert.equal(verifySession(s, "", now), false, "no secret configured");
  for (const bad of [undefined, "", "v1", "v1.123", "v2.123.abc", `${v}.${exp}.`, "garbage.with.dots.here"]) {
    assert.equal(verifySession(bad, SECRET, now), false, String(bad));
  }
});

test("sameString", () => {
  assert.equal(sameString("anurag", "anurag"), true);
  assert.equal(sameString("anurag", "anura"), false);
});

test("a burst of attempts recorded up front locks the rest out", () => {
  // admin.ts records each attempt before the slow password check.
  const l = new Lockout(3, 1000);
  let admitted = 0;
  for (let i = 0; i < 50; i++) {
    if (l.lockedFor(5) === 0) {
      admitted++;
      l.fail(5);
    }
  }
  assert.equal(admitted, 3);
});

test("logins lock after too many failures, then unlock", () => {
  const l = new Lockout(3, 1000);
  for (let t = 0; t < 3; t++) {
    assert.equal(l.lockedFor(t), 0);
    l.fail(t);
  }
  assert.ok(l.lockedFor(10) > 0, "locked after the third failure");
  assert.equal(l.lockedFor(1000), 0, "the first failure aged out");
  l.fail(1000);
  l.reset();
  assert.equal(l.lockedFor(1001), 0, "a success clears the count");
});
