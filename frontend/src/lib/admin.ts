// The admin login bound to this server's environment. See auth.ts for how
// it works; without all four variables, admin mode is off and its routes 404.
import { ADMIN_API_TOKEN, ADMIN_PASSWORD_HASH, ADMIN_USERNAME, SESSION_SECRET, SITE_URL } from "astro:env/server";
import { clearedSessionCookie, issueSession, Lockout, sameString, sessionCookie, verifyPassword, verifySession } from "./auth";

export const adminEnabled = Boolean(ADMIN_USERNAME && ADMIN_PASSWORD_HASH && SESSION_SECRET && ADMIN_API_TOKEN);

// Secure cookies need https; local development is plain http.
const secure = SITE_URL.startsWith("https:");

const lockout = new Lockout();

export type LoginResult = { ok: true; cookie: string } | { ok: false; error: string };

export async function login(username: string, password: string): Promise<LoginResult> {
  if (!adminEnabled) return { ok: false, error: "Wrong username or password." };
  const wait = lockout.lockedFor();
  if (wait > 0) {
    return { ok: false, error: `Too many failed attempts. Try again in ${Math.ceil(wait / 60_000)} min.` };
  }
  // Counted as a failure before the (slow) password check, so a burst of
  // parallel attempts can't all slip past the limit while they're hashing.
  lockout.fail();
  // Both checks always run, so timing doesn't reveal which one failed.
  const userOk = sameString(username, ADMIN_USERNAME!);
  const passOk = await verifyPassword(password, ADMIN_PASSWORD_HASH!);
  if (!userOk || !passOk) return { ok: false, error: "Wrong username or password." };
  lockout.reset();
  return { ok: true, cookie: sessionCookie(issueSession(SESSION_SECRET!), secure) };
}

export const isAdmin = (cookie: string | undefined) => adminEnabled && verifySession(cookie, SESSION_SECRET!);

export const logoutCookie = () => clearedSessionCookie(secure);
