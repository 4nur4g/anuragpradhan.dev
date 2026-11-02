// The admin login, as plain functions of their secrets, so they can be
// tested without Astro (auth.test.ts). src/lib/admin.ts binds them to the
// environment.
//
// One account. Its password is stored only as an scrypt hash; a successful
// login gets a cookie holding an expiry and an HMAC of it under
// SESSION_SECRET, so the server can trust the cookie without remembering
// anything. Rotating SESSION_SECRET signs out every device.
import { createHash, createHmac, randomBytes, scrypt, timingSafeEqual, type ScryptOptions } from "node:crypto";

export const SESSION_COOKIE = "admin_session";
export const SESSION_SECONDS = 30 * 24 * 60 * 60;

// ~100 ms per check on a laptop: nothing for one login, ruinous for guessing.
const N = 2 ** 15, R = 8, P = 1, KEYLEN = 32;

function derive(password: string, salt: Buffer, opts: ScryptOptions): Promise<Buffer> {
  return new Promise((resolve, reject) =>
    scrypt(password.normalize("NFKC"), salt, KEYLEN, { ...opts, maxmem: 128 * opts.N! * opts.r! * 2 }, (err, key) =>
      err ? reject(err) : resolve(key),
    ),
  );
}

/** Hashes a password as `scrypt:N:r:p:salt:hash` (base64url). No `$`, so dotenv and compose leave it alone. */
export async function hashPassword(password: string): Promise<string> {
  const salt = randomBytes(16);
  const key = await derive(password, salt, { N, r: R, p: P });
  return ["scrypt", N, R, P, salt.toString("base64url"), key.toString("base64url")].join(":");
}

export async function verifyPassword(password: string, stored: string): Promise<boolean> {
  const [scheme, n, r, p, salt, hash] = stored.split(":");
  if (scheme !== "scrypt" || !salt || !hash) return false;
  const expected = Buffer.from(hash, "base64url");
  const key = await derive(password, Buffer.from(salt, "base64url"), { N: Number(n), r: Number(r), p: Number(p) });
  return key.length === expected.length && timingSafeEqual(key, expected);
}

/** Compares two strings in time independent of where they differ. */
export function sameString(a: string, b: string): boolean {
  const digest = (s: string) => createHash("sha256").update(s).digest();
  return timingSafeEqual(digest(a), digest(b));
}

const sign = (payload: string, secret: string) => createHmac("sha256", secret).update(payload).digest("base64url");

/** A session cookie value: `v1.<expiry, unix seconds>.<signature>`. */
export function issueSession(secret: string, now = Date.now()): string {
  const payload = `v1.${Math.floor(now / 1000) + SESSION_SECONDS}`;
  return `${payload}.${sign(payload, secret)}`;
}

export function verifySession(value: string | undefined, secret: string, now = Date.now()): boolean {
  if (!value || !secret) return false;
  const i = value.lastIndexOf(".");
  const payload = value.slice(0, i), sig = value.slice(i + 1);
  const [version, exp] = payload.split(".");
  if (i < 0 || version !== "v1" || !/^\d+$/.test(exp ?? "")) return false;
  const expected = Buffer.from(sign(payload, secret));
  const given = Buffer.from(sig);
  if (given.length !== expected.length || !timingSafeEqual(given, expected)) return false;
  return Number(exp) * 1000 > now;
}

export function sessionCookie(value: string, secure: boolean): string {
  return `${SESSION_COOKIE}=${value}; Path=/; Max-Age=${SESSION_SECONDS}; HttpOnly; SameSite=Strict${secure ? "; Secure" : ""}`;
}

export function clearedSessionCookie(secure: boolean): string {
  return `${SESSION_COOKIE}=; Path=/; Max-Age=0; HttpOnly; SameSite=Strict${secure ? "; Secure" : ""}`;
}

/**
 * Failed logins, counted for the whole site rather than per IP: there is one
 * account, and per-IP counting trusts a client-supplied header whenever the
 * site isn't behind Cloudflare. A locked-out author can still publish from
 * the CLI.
 */
export class Lockout {
  private failures: number[] = [];
  private readonly max: number;
  private readonly windowMs: number;

  constructor(max = 10, windowMs = 15 * 60 * 1000) {
    this.max = max;
    this.windowMs = windowMs;
  }

  /** Milliseconds until logins are accepted again; 0 if they are now. */
  lockedFor(now = Date.now()): number {
    this.failures = this.failures.filter((t) => now - t < this.windowMs);
    return this.failures.length >= this.max ? this.failures[0]! + this.windowMs - now : 0;
  }

  fail(now = Date.now()): void {
    this.failures.push(now);
  }

  reset(): void {
    this.failures = [];
  }
}
