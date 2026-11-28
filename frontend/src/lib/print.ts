// The resume's PDF printer (backend/internal/resume/print.go) loads
// /resume?print=<token>, and the page renders that version for print. The
// token is the version and an HMAC of it under ADMIN_API_TOKEN, which the
// site and the API share, so nobody else can pull up an old version.
import { createHmac, timingSafeEqual } from "node:crypto";

export function printToken(secret: string, version: number): string {
  const mac = createHmac("sha256", secret).update(`resume-print:${version}`).digest("hex").slice(0, 32);
  return `${version}.${mac}`;
}

/** The version a print token is for, or undefined if it isn't valid. */
export function verifyPrintToken(token: string, secret: string | undefined): number | undefined {
  if (!secret) return undefined;
  const m = /^([1-9]\d{0,8})\.[0-9a-f]{32}$/.exec(token);
  if (!m) return undefined;
  const version = Number(m[1]);
  const want = Buffer.from(printToken(secret, version));
  const got = Buffer.from(token);
  return want.length === got.length && timingSafeEqual(want, got) ? version : undefined;
}

// Posts saved over MCP or with the publisher CLI have their diagrams drawn
// by a browser the API sends to /draw-diagrams?token=<token>
// (backend/internal/publishing/diagrams.go). The token is the slug, when it
// stops working (Unix seconds) and an HMAC of both under ADMIN_API_TOKEN.

export function drawToken(secret: string, slug: string, expires: number): string {
  const mac = createHmac("sha256", secret).update(`diagrams-draw:${slug}:${expires}`).digest("hex").slice(0, 32);
  return `${slug}.${expires}.${mac}`;
}

/** The post a drawing token is for, or undefined if it isn't valid or has run out. */
export function verifyDrawToken(token: string, secret: string | undefined, now = Date.now()): string | undefined {
  if (!secret) return undefined;
  const m = /^([a-z0-9]+(?:-[a-z0-9]+)*)\.([1-9]\d{0,11})\.[0-9a-f]{32}$/.exec(token);
  if (!m) return undefined;
  const [, slug, exp] = m;
  if (Number(exp) * 1000 < now) return undefined;
  const want = Buffer.from(drawToken(secret, slug, Number(exp)));
  const got = Buffer.from(token);
  return want.length === got.length && timingSafeEqual(want, got) ? slug : undefined;
}
