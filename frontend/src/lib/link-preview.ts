// Title and description of an external page, for the hover preview.
//
// This makes the server fetch a URL a visitor chose, so it's fenced in:
// https only, public addresses only (checked at connect time, so a DNS answer
// can't swap in a private address between check and fetch), every redirect
// re-checked, a few seconds and a few hundred KB at most, and only text comes
// back. On Railway the private network (*.railway.internal) is exactly what
// this must never reach.
import { lookup as dnsLookup, type LookupAddress } from "node:dns";
import https from "node:https";
import { BlockList, isIP } from "node:net";

export interface Preview {
  url: string;
  site: string;
  title: string;
  description: string;
}

const TIMEOUT_MS = 4000;
const MAX_BYTES = 512 * 1024; // <head> is near the top; stop reading after this
const MAX_REDIRECTS = 3;

const blocked = new BlockList();
for (const [net, prefix] of [
  ["0.0.0.0", 8], ["10.0.0.0", 8], ["100.64.0.0", 10], ["127.0.0.0", 8],
  ["169.254.0.0", 16], ["172.16.0.0", 12], ["192.0.0.0", 24], ["192.168.0.0", 16],
  ["198.18.0.0", 15], ["224.0.0.0", 4], ["240.0.0.0", 4],
] as const) blocked.addSubnet(net, prefix, "ipv4");
for (const [net, prefix] of [
  ["::", 128], ["::1", 128], ["fc00::", 7], ["fe80::", 10], ["ff00::", 8], ["64:ff9b::", 96],
] as const) blocked.addSubnet(net, prefix, "ipv6");

function isPublic(address: string): boolean {
  const family = isIP(address);
  if (family === 0) return false;
  // IPv4-mapped IPv6 (::ffff:10.0.0.1) is checked as the IPv4 it is.
  const mapped = family === 6 && address.toLowerCase().startsWith("::ffff:") ? address.slice(7) : undefined;
  if (mapped && isIP(mapped) === 4) return !blocked.check(mapped, "ipv4");
  return !blocked.check(address, family === 4 ? "ipv4" : "ipv6");
}

// Used as the socket's DNS lookup, so the address checked is the one dialled.
const publicLookup: typeof dnsLookup = ((host: string, options: unknown, callback: unknown) => {
  const cb = (typeof options === "function" ? options : callback) as (
    err: NodeJS.ErrnoException | null, address: string | LookupAddress[], family?: number,
  ) => void;
  const opts = typeof options === "object" && options ? (options as { all?: boolean }) : {};
  dnsLookup(host, { all: true }, (err, addresses) => {
    if (err) return cb(err, "");
    const ok = addresses.filter((a) => isPublic(a.address));
    if (ok.length === 0 || ok.length !== addresses.length) {
      return cb(Object.assign(new Error(`refusing non-public address for ${host}`), { code: "EBLOCKED" }), "");
    }
    if (opts.all) cb(null, ok);
    else cb(null, ok[0].address, ok[0].family);
  });
}) as typeof dnsLookup;

function allowedUrl(raw: string): URL | undefined {
  let url: URL;
  try { url = new URL(raw); } catch { return undefined; }
  if (url.protocol !== "https:" || url.username || url.password) return undefined;
  if (url.port && url.port !== "443") return undefined;
  const host = url.hostname.toLowerCase();
  if (host === "localhost" || /\.(internal|local|localhost|lan|home\.arpa)$/.test(host)) return undefined;
  // IP literals skip DNS, so check them here too.
  const bare = host.replace(/^\[|\]$/g, "");
  if (isIP(bare) && !isPublic(bare)) return undefined;
  return url;
}

function get(url: URL): Promise<{ status: number; location?: string; type: string; body: string }> {
  return new Promise((resolve, reject) => {
    const req = https.get(url, {
      lookup: publicLookup,
      timeout: TIMEOUT_MS,
      headers: {
        "user-agent": "Mozilla/5.0 (compatible; anuragpradhan.dev link preview)",
        accept: "text/html,application/xhtml+xml",
        "accept-language": "en",
      },
    }, (res) => {
      const status = res.statusCode ?? 0;
      const type = String(res.headers["content-type"] ?? "");
      if (status >= 300 && status < 400) {
        res.resume();
        return resolve({ status, location: res.headers.location, type, body: "" });
      }
      if (status !== 200 || !/html/i.test(type)) {
        res.resume();
        return resolve({ status, type, body: "" });
      }
      let size = 0;
      const chunks: Buffer[] = [];
      res.on("data", (chunk: Buffer) => {
        size += chunk.length;
        chunks.push(chunk);
        // Enough to have seen </head>; drop the rest of the page.
        if (size >= MAX_BYTES) res.destroy();
      });
      const done = () => resolve({ status, type, body: Buffer.concat(chunks).toString("utf8") });
      res.on("end", done);
      res.on("close", done);
      res.on("error", reject);
    });
    req.on("timeout", () => req.destroy(new Error("timeout")));
    req.on("error", reject);
  });
}

const ENTITIES: Record<string, string> = { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'", nbsp: " " };
function decode(s: string): string {
  return s
    .replace(/&#x([0-9a-f]+);/gi, (_, h) => String.fromCodePoint(parseInt(h, 16)))
    .replace(/&#(\d+);/g, (_, d) => String.fromCodePoint(Number(d)))
    .replace(/&([a-z]+);/gi, (m, n) => ENTITIES[n.toLowerCase()] ?? m)
    .replace(/\s+/g, " ")
    .trim();
}

function meta(head: string, ...keys: string[]): string {
  for (const key of keys) {
    // Attribute order varies: <meta property=… content=…> or content first.
    const k = key.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const re = new RegExp(
      `<meta[^>]+(?:property|name)=["']${k}["'][^>]*content=["']([^"']*)["']` +
      `|<meta[^>]+content=["']([^"']*)["'][^>]*(?:property|name)=["']${k}["']`, "i");
    const m = head.match(re);
    const value = m && decode(m[1] ?? m[2] ?? "");
    if (value) return value;
  }
  return "";
}

const clip = (s: string, n: number) => (s.length > n ? `${s.slice(0, n - 1).trimEnd()}…` : s);

export async function fetchPreview(raw: string): Promise<Preview | undefined> {
  let url = allowedUrl(raw);
  for (let hop = 0; url && hop <= MAX_REDIRECTS; hop++) {
    const res = await get(url);
    if (res.location) {
      url = allowedUrl(new URL(res.location, url).href);
      continue;
    }
    if (!res.body) return undefined;
    const head = res.body.split(/<\/head>/i)[0];
    const title = meta(head, "og:title", "twitter:title") || decode(head.match(/<title[^>]*>([^<]*)/i)?.[1] ?? "");
    if (!title) return undefined;
    return {
      url: url.href,
      site: clip(meta(head, "og:site_name") || url.hostname.replace(/^www\./, ""), 60),
      title: clip(title, 140),
      description: clip(meta(head, "og:description", "twitter:description", "description"), 240),
    };
  }
  return undefined;
}
