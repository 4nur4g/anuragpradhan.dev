// Cloudflare Access in front of a copy of the site (the beta, infra/README.md
// "Beta"). Access signs a JWT for every request it lets through and sends it
// in Cf-Access-Jwt-Assertion. A request that reached the server some other
// way, such as straight to Railway's edge with the right Host header, has no
// valid token and is refused here.
//
// Validation follows Cloudflare's "Validate JWTs" guide
// (https://developers.cloudflare.com/cloudflare-one/identity/authorization-cookie/validating-json/):
// an RS256 signature by one of the keys at <team domain>/cdn-cgi/access/certs,
// aud containing the application's audience tag, iss equal to the team
// domain, and exp (and nbf, if present). Node's crypto does the RSA check.
//
// On with CF_ACCESS_TEAM_DOMAIN and CF_ACCESS_AUD both set. With neither,
// it's off and nothing here runs. With only one, or a team domain that isn't
// an https origin, every request is refused: never open by mistake.
import { createPublicKey, verify as verifySignature, type KeyObject } from "node:crypto";

export const ACCESS_HEADER = "Cf-Access-Jwt-Assertion";

/** Answers 403 to everyone else. Says nothing about the site. */
export function accessDenied(): Response {
  return new Response("Forbidden\n", {
    status: 403,
    headers: {
      "Content-Type": "text/plain; charset=utf-8",
      "Cache-Control": "no-store",
      "X-Robots-Tag": "noindex, nofollow",
    },
  });
}

export type AccessGate =
  | { kind: "off" }
  | { kind: "misconfigured"; reason: string; allows: (token: string | null) => Promise<boolean> }
  | { kind: "on"; issuer: string; allows: (token: string | null) => Promise<boolean> };

export interface VerifierOptions {
  /** Defaults to globalThis.fetch. */
  fetch?: typeof fetch;
  /** Milliseconds since the epoch. Defaults to Date.now. */
  now?: () => number;
  /** Fewest milliseconds between two fetches of the keys, whatever triggers them. */
  minRefetchMs?: number;
  /** Keys older than this are refetched on the next request. */
  refreshMs?: number;
  /** Keys older than this, with every refetch failing since, are no longer trusted. */
  maxKeyAgeMs?: number;
  /** Logs a failed fetch of the keys. */
  log?: (message: string) => void;
}

const MAX_TOKEN_LENGTH = 8192;
const LEEWAY_S = 30; // for nbf and iat only: exp is exact
const B64URL = /^[A-Za-z0-9_-]+$/;

/** The gate for these two settings. */
export function accessGate(teamDomain: string | undefined, aud: string | undefined, options: VerifierOptions = {}): AccessGate {
  const team = teamDomain?.trim() ?? "";
  const audience = aud?.trim() ?? "";
  if (!team && !audience) return { kind: "off" };
  const refuse = async () => false;
  if (!team || !audience) {
    return { kind: "misconfigured", reason: "only one of CF_ACCESS_TEAM_DOMAIN and CF_ACCESS_AUD is set", allows: refuse };
  }
  const issuer = teamOrigin(team);
  if (!issuer) return { kind: "misconfigured", reason: "CF_ACCESS_TEAM_DOMAIN isn't an https origin", allows: refuse };
  const verifier = makeVerifier({ issuer, aud: audience, certsUrl: `${issuer}/cdn-cgi/access/certs` }, options);
  return { kind: "on", issuer, allows: (token) => (token ? verifier(token) : Promise.resolve(false)) };
}

/** https://team.cloudflareaccess.com from that or from the bare host name. */
function teamOrigin(team: string): string | undefined {
  try {
    const url = new URL(team.includes("://") ? team : `https://${team}`);
    if (url.protocol !== "https:" || url.username || url.password || url.search || url.hash) return undefined;
    if (url.pathname !== "/" && url.pathname !== "") return undefined;
    return url.origin;
  } catch {
    return undefined;
  }
}

/** A token checker for one application. Exported for the tests. */
export function makeVerifier(
  config: { issuer: string; aud: string; certsUrl: string },
  options: VerifierOptions = {},
): (token: string) => Promise<boolean> {
  const doFetch = options.fetch ?? globalThis.fetch;
  const now = options.now ?? Date.now;
  const minRefetchMs = options.minRefetchMs ?? 30_000;
  const refreshMs = options.refreshMs ?? 60 * 60_000;
  const maxKeyAgeMs = options.maxKeyAgeMs ?? 24 * 60 * 60_000;
  const log = options.log ?? ((m: string) => console.error(m));

  let keys = new Map<string, KeyObject>();
  let fetchedAt = -Infinity; // when `keys` was last fetched successfully
  let attemptedAt = -Infinity; // when a fetch last started
  let inFlight: Promise<void> | undefined;

  // At most one fetch per minRefetchMs, and one at a time, however many
  // requests (valid or junk) ask for it.
  function refresh(): Promise<void> {
    if (inFlight) return inFlight;
    if (now() - attemptedAt < minRefetchMs) return Promise.resolve();
    attemptedAt = now();
    inFlight = fetchKeys()
      .then((fresh) => {
        keys = fresh;
        fetchedAt = now();
      })
      .catch((err) => log(`access: couldn't fetch ${config.certsUrl}: ${err instanceof Error ? err.message : err}`))
      .finally(() => {
        inFlight = undefined;
      });
    return inFlight;
  }

  async function fetchKeys(): Promise<Map<string, KeyObject>> {
    const res = await doFetch(config.certsUrl, { signal: AbortSignal.timeout(5000), headers: { accept: "application/json" } });
    if (!res.ok) throw new Error(`status ${res.status}`);
    const body = (await res.json()) as { keys?: unknown };
    if (!Array.isArray(body?.keys)) throw new Error("no keys in the response");
    const out = new Map<string, KeyObject>();
    for (const jwk of body.keys as Record<string, unknown>[]) {
      if (typeof jwk?.kid !== "string" || jwk.kty !== "RSA") continue;
      if (jwk.alg !== undefined && jwk.alg !== "RS256") continue;
      if (jwk.use !== undefined && jwk.use !== "sig") continue;
      try {
        const key = createPublicKey({ key: { kty: "RSA", n: jwk.n, e: jwk.e } as never, format: "jwk" });
        if (key.asymmetricKeyType === "rsa" && (key.asymmetricKeyDetails?.modulusLength ?? 0) >= 2048) out.set(jwk.kid, key);
      } catch {
        // Not a usable RSA key: skip it.
      }
    }
    if (out.size === 0) throw new Error("no usable RS256 keys");
    return out;
  }

  async function keyFor(kid: string): Promise<KeyObject | undefined> {
    if (now() - fetchedAt > refreshMs) await refresh();
    if (!keys.has(kid)) await refresh();
    if (now() - fetchedAt > maxKeyAgeMs) return undefined;
    return keys.get(kid);
  }

  return async (token: string) => {
    const parsed = parse(token);
    if (!parsed) return false;
    const { header, payload, signed, signature } = parsed;
    // Only RS256. This also turns away "none", and HS256 signed with the
    // public key, before any key is touched.
    if (header.alg !== "RS256" || typeof header.kid !== "string" || header.kid.length === 0 || header.kid.length > 256) return false;
    // Claims first: a token that can't pass never costs a fetch.
    if (!claimsOk(payload, config, now() / 1000)) return false;
    const key = await keyFor(header.kid);
    if (!key) return false;
    try {
      return verifySignature("sha256", Buffer.from(signed), key, signature);
    } catch {
      return false;
    }
  };
}

function parse(token: string) {
  if (typeof token !== "string" || token.length > MAX_TOKEN_LENGTH) return undefined;
  const parts = token.split(".");
  if (parts.length !== 3 || !parts.every((p) => B64URL.test(p))) return undefined;
  const header = json(parts[0]);
  const payload = json(parts[1]);
  if (!header || !payload) return undefined;
  return { header, payload, signed: `${parts[0]}.${parts[1]}`, signature: Buffer.from(parts[2], "base64url") };
}

function json(part: string): Record<string, unknown> | undefined {
  try {
    const value: unknown = JSON.parse(Buffer.from(part, "base64url").toString("utf8"));
    return value !== null && typeof value === "object" && !Array.isArray(value) ? (value as Record<string, unknown>) : undefined;
  } catch {
    return undefined;
  }
}

function claimsOk(p: Record<string, unknown>, config: { issuer: string; aud: string }, nowS: number): boolean {
  if (p.iss !== config.issuer) return false;
  const aud = p.aud;
  if (!(aud === config.aud || (Array.isArray(aud) && aud.includes(config.aud)))) return false;
  if (typeof p.exp !== "number" || !(nowS < p.exp)) return false;
  if (p.nbf !== undefined && (typeof p.nbf !== "number" || p.nbf > nowS + LEEWAY_S)) return false;
  if (p.iat !== undefined && (typeof p.iat !== "number" || p.iat > nowS + LEEWAY_S)) return false;
  return true;
}
