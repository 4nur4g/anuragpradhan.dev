// node --test src/lib/access.test.ts (pnpm test)
import assert from "node:assert/strict";
import { createHmac, createSign, generateKeyPairSync, type KeyObject } from "node:crypto";
import { test } from "node:test";
import { accessDenied, accessGate, makeVerifier } from "./access.ts";

const ISSUER = "https://team.cloudflareaccess.com";
const AUD = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";
const CERTS = `${ISSUER}/cdn-cgi/access/certs`;

const pair = () => generateKeyPairSync("rsa", { modulusLength: 2048 });
const good = pair();
const other = pair();

const b64 = (v: unknown) => Buffer.from(typeof v === "string" ? v : JSON.stringify(v)).toString("base64url");
const jwk = (key: KeyObject, kid: string) => ({ ...key.export({ format: "jwk" }), kid, alg: "RS256", use: "sig" });

function sign(claims: Record<string, unknown>, opts: { key?: KeyObject; kid?: string; header?: Record<string, unknown> } = {}) {
  const header = opts.header ?? { alg: "RS256", kid: opts.kid ?? "k1", typ: "JWT" };
  const input = `${b64(header)}.${b64(claims)}`;
  const sig = createSign("RSA-SHA256").update(input).sign(opts.key ?? good.privateKey);
  return `${input}.${sig.toString("base64url")}`;
}

const nowS = () => Math.floor(Date.now() / 1000);
const claims = (over: Record<string, unknown> = {}) => ({
  aud: [AUD],
  email: "reviewer@example.com",
  exp: nowS() + 3600,
  iat: nowS(),
  nbf: nowS(),
  iss: ISSUER,
  sub: "user",
  ...over,
});

/** A fake certs endpoint that counts its calls. */
function certs(keys: object[] | (() => Response)) {
  let calls = 0;
  const fetch = (async (url: string) => {
    calls++;
    assert.equal(url, CERTS);
    if (typeof keys === "function") return keys();
    return new Response(JSON.stringify({ keys, public_cert: {}, public_certs: [] }), { headers: { "content-type": "application/json" } });
  }) as unknown as typeof globalThis.fetch;
  return { fetch, calls: () => calls };
}

const verifier = (c: ReturnType<typeof certs>, extra = {}) =>
  makeVerifier({ issuer: ISSUER, aud: AUD, certsUrl: CERTS }, { fetch: c.fetch, log: () => {}, ...extra });

test("a valid token passes", async () => {
  const c = certs([jwk(good.publicKey, "k1")]);
  assert.equal(await verifier(c)(sign(claims())), true);
});

test("aud may be a plain string", async () => {
  const c = certs([jwk(good.publicKey, "k1")]);
  assert.equal(await verifier(c)(sign(claims({ aud: AUD }))), true);
});

test("expired, not yet valid, or without exp is refused", async () => {
  const v = verifier(certs([jwk(good.publicKey, "k1")]));
  assert.equal(await v(sign(claims({ exp: nowS() - 1 }))), false, "expired");
  assert.equal(await v(sign(claims({ exp: nowS() - 3600 }))), false, "long expired");
  assert.equal(await v(sign(claims({ exp: undefined }))), false, "no exp");
  assert.equal(await v(sign(claims({ exp: String(nowS() + 3600) }))), false, "exp not a number");
  assert.equal(await v(sign(claims({ nbf: nowS() + 600 }))), false, "nbf in the future");
  assert.equal(await v(sign(claims({ nbf: undefined }))), true, "nbf is optional");
});

test("wrong audience is refused", async () => {
  const v = verifier(certs([jwk(good.publicKey, "k1")]));
  assert.equal(await v(sign(claims({ aud: ["another-app"] }))), false);
  assert.equal(await v(sign(claims({ aud: [] }))), false);
  assert.equal(await v(sign(claims({ aud: undefined }))), false);
});

test("wrong issuer is refused", async () => {
  const v = verifier(certs([jwk(good.publicKey, "k1")]));
  assert.equal(await v(sign(claims({ iss: "https://other.cloudflareaccess.com" }))), false);
  assert.equal(await v(sign(claims({ iss: `${ISSUER}/` }))), false);
  assert.equal(await v(sign(claims({ iss: undefined }))), false);
});

test("a token signed by another key is refused", async () => {
  const v = verifier(certs([jwk(good.publicKey, "k1")]));
  assert.equal(await v(sign(claims(), { key: other.privateKey, kid: "k1" })), false);
});

test("a tampered payload is refused", async () => {
  const v = verifier(certs([jwk(good.publicKey, "k1")]));
  const [h, , s] = sign(claims()).split(".");
  assert.equal(await v(`${h}.${b64(claims({ email: "intruder@example.com" }))}.${s}`), false);
});

test("alg none is refused, without a fetch", async () => {
  const c = certs([jwk(good.publicKey, "k1")]);
  const v = verifier(c);
  const t = `${b64({ alg: "none", kid: "k1" })}.${b64(claims())}.`;
  assert.equal(await v(t), false, "empty signature");
  assert.equal(await v(`${b64({ alg: "none", kid: "k1" })}.${b64(claims())}.${b64("x")}`), false);
  assert.equal(c.calls(), 0);
});

test("HS256 signed with the public key is refused", async () => {
  const c = certs([jwk(good.publicKey, "k1")]);
  const v = verifier(c);
  const pem = good.publicKey.export({ type: "spki", format: "pem" });
  const input = `${b64({ alg: "HS256", kid: "k1" })}.${b64(claims())}`;
  const mac = createHmac("sha256", pem).update(input).digest("base64url");
  assert.equal(await v(`${input}.${mac}`), false);
  assert.equal(c.calls(), 0);
});

test("any alg but RS256 is refused", async () => {
  const v = verifier(certs([jwk(good.publicKey, "k1")]));
  for (const alg of ["RS384", "RS512", "PS256", "ES256", "rs256", "HS512", ""]) {
    assert.equal(await v(sign(claims(), { header: { alg, kid: "k1" } })), false, alg);
  }
  assert.equal(await v(sign(claims(), { header: { kid: "k1" } })), false, "no alg");
  assert.equal(await v(sign(claims(), { header: { alg: "RS256" } })), false, "no kid");
});

test("malformed tokens are refused", async () => {
  const c = certs([jwk(good.publicKey, "k1")]);
  const v = verifier(c);
  const t = sign(claims());
  for (const bad of ["", "abc", "a.b", "a.b.c.d", `${t}.`, t.replace(".", ".."), `${t} `, "!!!.???.###", `${b64("not json")}.${b64(claims())}.AAAA`, `${b64([1])}.${b64(claims())}.AAAA`, "x".repeat(9000)]) {
    assert.equal(await v(bad), false, bad.slice(0, 40));
  }
  assert.equal(c.calls(), 0, "nothing malformed costs a fetch");
});

test("a missing token is refused by the gate", async () => {
  const c = certs([jwk(good.publicKey, "k1")]);
  const gate = accessGate(ISSUER, AUD, { fetch: c.fetch, log: () => {} });
  assert.ok(gate.kind === "on");
  assert.equal(await gate.allows(null), false);
  assert.equal(await gate.allows(""), false);
  assert.equal(await gate.allows(sign(claims())), true);
});

test("keys are cached, and an unknown kid refetches, at most once per interval", async () => {
  let t = Date.now();
  let served = [jwk(good.publicKey, "k1")];
  const c = certs(() => new Response(JSON.stringify({ keys: served })));
  const v = verifier(c, { now: () => t, minRefetchMs: 30_000 });
  assert.equal(await v(sign(claims())), true);
  assert.equal(await v(sign(claims())), true);
  assert.equal(c.calls(), 1, "cached");

  // A flood of junk kids: no extra fetch inside the interval.
  for (let i = 0; i < 50; i++) assert.equal(await v(sign(claims(), { kid: `junk${i}` })), false);
  assert.equal(c.calls(), 1, "rate-limited");

  // Cloudflare rotates: the new kid is picked up once the interval has passed.
  served = [jwk(good.publicKey, "k1"), jwk(other.publicKey, "k2")];
  assert.equal(await v(sign(claims(), { key: other.privateKey, kid: "k2" })), false, "still inside the interval");
  t += 30_001;
  assert.equal(await v(sign(claims(), { key: other.privateKey, kid: "k2" })), true, "refetched");
  assert.equal(c.calls(), 2);
  for (let i = 0; i < 50; i++) await v(sign(claims(), { kid: `junk-again${i}` }));
  assert.equal(c.calls(), 2, "rate-limited again");
});

test("concurrent requests share one fetch", async () => {
  const c = certs([jwk(good.publicKey, "k1")]);
  const v = verifier(c);
  const results = await Promise.all(Array.from({ length: 20 }, () => v(sign(claims()))));
  assert.ok(results.every(Boolean));
  assert.equal(c.calls(), 1);
});

test("certs endpoint down: refused, and retried only after the interval", async () => {
  let t = Date.now();
  let up = false;
  const c = certs(() => (up ? new Response(JSON.stringify({ keys: [jwk(good.publicKey, "k1")] })) : new Response("down", { status: 503 })));
  const v = verifier(c, { now: () => t });
  assert.equal(await v(sign(claims())), false);
  assert.equal(await v(sign(claims())), false);
  assert.equal(c.calls(), 1);
  up = true;
  t += 30_001;
  assert.equal(await v(sign(claims())), true);
});

test("certs endpoint unreachable or answering junk: refused", async () => {
  const throwing = { fetch: (async () => { throw new Error("ECONNREFUSED"); }) as unknown as typeof fetch, calls: () => 0 };
  assert.equal(await verifier(throwing)(sign(claims())), false);
  for (const body of ["not json", "{}", '{"keys":[]}', '{"keys":[{"kid":"k1","kty":"EC"}]}']) {
    assert.equal(await verifier(certs(() => new Response(body)))(sign(claims())), false, body);
  }
  const small = generateKeyPairSync("rsa", { modulusLength: 1024 });
  assert.equal(await verifier(certs([jwk(small.publicKey, "k1")]))(sign(claims(), { key: small.privateKey })), false, "1024-bit key");
});

test("stale keys are refreshed hourly, and dropped after a day of failed refreshes", async () => {
  let t = Date.now();
  let up = true;
  const c = certs(() => (up ? new Response(JSON.stringify({ keys: [jwk(good.publicKey, "k1")] })) : new Response("", { status: 500 })));
  const v = verifier(c, { now: () => t });
  const token = () => sign(claims({ exp: Math.floor(t / 1000) + 3600, iat: Math.floor(t / 1000), nbf: Math.floor(t / 1000) }));
  assert.equal(await v(token()), true);
  t += 61 * 60_000;
  assert.equal(await v(token()), true);
  assert.equal(c.calls(), 2, "refreshed after an hour");
  up = false;
  t += 2 * 60 * 60_000;
  assert.equal(await v(token()), true, "a failed refresh keeps the last good keys for now");
  t += 23 * 60 * 60_000;
  assert.equal(await v(token()), false, "not after a day");
});

test("both unset: off, and nothing is fetched", () => {
  assert.deepEqual(accessGate(undefined, undefined), { kind: "off" });
  assert.deepEqual(accessGate("", "  "), { kind: "off" });
});

test("only one set, or a bad team domain: refuses everything", async () => {
  const c = certs([jwk(good.publicKey, "k1")]);
  for (const [team, aud] of [[ISSUER, undefined], [undefined, AUD], [ISSUER, ""], ["http://team.cloudflareaccess.com", AUD], ["https://team.cloudflareaccess.com/path", AUD], ["https://u:p@team.cloudflareaccess.com", AUD], ["not a url at all", AUD]] as const) {
    const gate = accessGate(team, aud, { fetch: c.fetch, log: () => {} });
    assert.ok(gate.kind === "misconfigured", `${team} ${aud}`);
    assert.equal(await gate.allows(sign(claims())), false);
  }
  assert.equal(c.calls(), 0);
});

test("the team domain may be a bare host or have a trailing slash", async () => {
  for (const team of ["team.cloudflareaccess.com", `${ISSUER}/`, ISSUER]) {
    const gate = accessGate(team, AUD, { fetch: certs([jwk(good.publicKey, "k1")]).fetch, log: () => {} });
    assert.equal(gate.kind === "on" && gate.issuer, ISSUER, team);
    if (gate.kind === "on") assert.equal(await gate.allows(sign(claims())), true);
  }
});

test("the refusal says nothing about the site", async () => {
  const res = accessDenied();
  assert.equal(res.status, 403);
  assert.equal(await res.text(), "Forbidden\n");
  assert.equal(res.headers.get("cache-control"), "no-store");
  assert.equal(res.headers.get("x-robots-tag"), "noindex, nofollow");
  assert.equal(res.headers.get("content-type"), "text/plain; charset=utf-8");
});
