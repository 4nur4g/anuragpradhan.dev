// The sign-in page for the MCP server (src/pages/oauth/authorize.astro), as
// plain functions so they can be tested without Astro (oauth.test.ts).
//
// The page is the "authorization endpoint" of standard MCP sign-in. Claude
// sends the browser here with a request; the admin types the password (the
// editor's own login and lockout); the page asks the API for a one-time code
// and sends the browser back to Claude with it. The API decides which apps
// may sign in and where a code may go (backend/internal/oauth); this page
// never redirects anywhere the API hasn't approved.

/** The query a client sends to the authorization endpoint. */
export interface AuthorizeParams {
  response_type: string;
  client_id: string;
  redirect_uri: string;
  code_challenge: string;
  code_challenge_method: string;
  resource: string;
  state: string;
}

const KEYS = [
  "response_type",
  "client_id",
  "redirect_uri",
  "code_challenge",
  "code_challenge_method",
  "resource",
  "state",
] as const satisfies readonly (keyof AuthorizeParams)[];

/** Reads the request from the query string or, once submitted, the form. */
export function readParams(source: URLSearchParams | FormData): AuthorizeParams {
  const out = {} as AuthorizeParams;
  for (const k of KEYS) {
    const v = source.get(k);
    // A repeated or oversized parameter is as good as missing.
    out[k] = typeof v === "string" && v.length <= 2048 ? v : "";
  }
  return out;
}

/** The hidden fields that carry the request through the password form. */
export function hiddenFields(p: AuthorizeParams): [string, string][] {
  return KEYS.map((k) => [k, p[k]]);
}

/**
 * Where to send the browser afterwards: the client's redirect URI with the
 * code, or an error, plus state and the issuer (RFC 9207) so the client can
 * tell which server answered. Only call it with a redirect URI the API has
 * accepted.
 */
export function redirectBack(
  redirectUri: string,
  answer: { code: string } | { error: string; error_description?: string },
  state: string,
  issuer?: string,
): string {
  const u = new URL(redirectUri);
  if ("code" in answer) u.searchParams.set("code", answer.code);
  else {
    u.searchParams.set("error", answer.error);
    if (answer.error_description) u.searchParams.set("error_description", answer.error_description);
  }
  if (state) u.searchParams.set("state", state);
  if (issuer) u.searchParams.set("iss", issuer);
  return u.toString();
}

/** Says where the code will go, in words: the one thing the admin should check. */
export function destination(redirectUri: string): string {
  const u = new URL(redirectUri);
  if (u.protocol === "http:" && ["localhost", "127.0.0.1", "[::1]"].includes(u.hostname)) {
    return "an app on this computer";
  }
  return u.hostname;
}
