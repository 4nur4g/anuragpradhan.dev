// Who may open the beta (alchemy.run.ts, stage beta): BETA_EMAILS in
// infra/.env, comma separated. Each becomes an exact-email rule on the
// Cloudflare Access policy. The repo is public, so the list lives only in
// infra/.env (gitignored) and Alchemy's state, never in code.

// Deliberately plain: one @, no spaces or commas, a dot in the domain.
// Access matches the address exactly, so the point is catching typos, not
// accepting every address RFC 5322 allows.
const EMAIL = /^[^\s@,]+@[^\s@,]+\.[^\s@,]+$/;

/**
 * The distinct addresses in a comma-separated list, lowercased, in the order
 * given. Blank entries are skipped. Throws on anything that isn't an email,
 * naming its position but not echoing it.
 */
export function parseBetaEmails(raw: string | undefined): string[] {
  const out: string[] = [];
  const parts = (raw ?? "").split(",");
  parts.forEach((part, i) => {
    const email = part.trim().toLowerCase();
    if (email === "") return;
    if (!EMAIL.test(email)) {
      throw new Error(`BETA_EMAILS: entry ${i + 1} of ${parts.length} isn't an email address.`);
    }
    if (!out.includes(email)) out.push(email);
  });
  return out;
}
