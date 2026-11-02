# How anuragpradhan.dev reaches readers

A beginner's guide to the DNS, Cloudflare and caching setup behind this site.
No prior networking knowledge is assumed.

---

## 1. The problem: names vs. addresses

Computers on the internet find each other by **IP address**, a number like
`104.21.32.1`. People don't remember numbers, they remember names like
`anuragpradhan.dev`.

So something has to turn the name into a number. That something is **DNS**
(Domain Name System).

> **Analogy:** DNS is your phone's contacts app. You tap "Mom", the phone
> looks up her number and dials it. You never see the number.

Every time someone opens the site, their browser first asks DNS
*"what's the address for anuragpradhan.dev?"*, then connects to that address.

---

## 2. DNS records: the entries in the contacts app

The answers DNS gives come from **records** that you, the domain owner, set
up. This domain's records live in Cloudflare (Cloudflare is the "contacts app"
for `anuragpradhan.dev`).

There are a few kinds of record. Two matter here:

| Record type | What it says | Contacts-app analogy |
|---|---|---|
| **CNAME** | "This name is another name for *that* name. Go look that up instead." | "Mom" → *see "Mom (work phone)"* |
| **TXT** | A piece of text. Not used for finding the site; used to prove things. | A note on the contact card |

(There's also an **A** record, which holds an IP address directly. We don't
write one ourselves.)

### Why a CNAME?

The site runs on **Railway**. Railway gives the web service its own name,
something like `abc123.up.railway.app`, and Railway can move it to
different machines (different IP addresses) whenever it likes.

If we wrote Railway's IP address into our DNS, it would break the day Railway
moved us. Instead we say:

```
anuragpradhan.dev  →  CNAME  →  abc123.up.railway.app
```

"Whatever Railway's address is today, use that." Railway keeps its own name
pointing at the right place, and we never have to touch it.

### What "apex" means

The **apex** is the bare domain: `anuragpradhan.dev` with nothing in front.
`www.anuragpradhan.dev` or `test.anuragpradhan.dev` are **subdomains**.

Strictly, the DNS rules don't allow a CNAME on the apex. Cloudflare has a
trick called **CNAME flattening**: it follows the CNAME itself and hands
browsers the final IP address, so the rule isn't broken. You don't need to do
anything for this; it's automatic.

---

## 3. So what is `ApexCname`?

Our infrastructure is written as code in `infra/alchemy.run.ts`, using a tool
called **Alchemy**. Instead of clicking around the Cloudflare and Railway
dashboards, we describe what should exist, and Alchemy creates or updates it.

Each thing Alchemy manages gets a **name** so it can keep track of it between
runs. `ApexCname` is simply the name we gave to:

> **The CNAME record on the apex domain** (`anuragpradhan.dev` → Railway).

```ts
yield* Cloudflare.DNS.Record("ApexCname", {   // ← Alchemy's name for it
  name: "anuragpradhan.dev",                   // the apex
  type: "CNAME",                               // "another name for…"
  content: RAILWAY_CNAME_TARGET,               // …Railway's name
  proxied: apexProxied,                        // the orange-cloud switch (section 5)
});
```

> **React analogy:** it's like the `key` prop on a list item. React uses the
> key to recognise "this is the same item as last render". Alchemy uses
> `"ApexCname"` to recognise "this is the same DNS record as last deploy, so
> update it rather than create a new one."

Its neighbour, **`ApexVerify`**, is a TXT record. Railway asks for it to prove
you own the domain before it will serve your site on it and give it an HTTPS
certificate. Think of it as Railway saying "write this secret code on your
contact card so I know the card is yours."

---

## 4. Before: readers talked to Railway directly

Until recently, the record was **not proxied** (a grey cloud in the
Cloudflare dashboard). The journey looked like this:

```
 Reader in India
      │  1. "Where is anuragpradhan.dev?"
      ▼
   DNS (Cloudflare)  ──►  "It's Railway, at 66.33.x.x"
      │
      │  2. Connect straight to Railway
      ▼
 Railway server in US West  ──►  builds the page  ──►  sends it back
```

Every single visit travelled halfway around the world to US West, and the
server rebuilt the page each time. That took roughly **0.4–0.8 seconds**.

---

## 5. After: Cloudflare stands in the middle

Cloudflare owns hundreds of data centres around the world (Mumbai, Chennai,
Singapore, Frankfurt, …). When a DNS record is **proxied** (an orange cloud),
DNS no longer gives out Railway's address. It gives out **Cloudflare's**
address instead, and the nearest Cloudflare data centre handles the visit.

```
 Reader in India
      │  1. "Where is anuragpradhan.dev?"
      ▼
   DNS (Cloudflare)  ──►  "It's Cloudflare, at 104.21.x.x"
      │
      │  2. Connect to the nearest Cloudflare data centre (e.g. Mumbai)
      ▼
 Cloudflare Mumbai
      │
      ├── Has a saved copy of this page?  ──►  YES: send it.  (~70 ms) ✅
      │
      └── No saved copy?  ──►  ask Railway in US West, send the page,
                               and keep a copy for the next reader.
```

> **Analogy:** a newspaper is printed in one city (Railway). Instead of every
> reader phoning the printing press, local newsstands (Cloudflare) keep a stack
> of today's copies. Most readers just grab one from the stand down the road.

The saved copy is the **cache**. Serving from it is a **HIT**; having to go
back to Railway is a **MISS**.

### The switch: `proxied`

That one line in `ApexCname`, `proxied: true` or `false`, is the entire
difference between section 4 and section 5.

| Setting | Dashboard icon | Who readers connect to | Caching |
|---|---|---|---|
| `proxied: false` | ☁️ grey | Railway directly | None |
| `proxied: true` | 🟠 orange | Nearest Cloudflare data centre | Yes |

We don't hard-code it. It's read from `APEX_PROXIED` in `infra/.env`, which
is now `true`. To switch it off, set it to `false` and deploy.

---

## 6. But won't readers see old pages?

A cached copy is a snapshot. If you publish a new post, the newsstands still
hold yesterday's paper. Three things handle that:

1. **Copies expire.** Cloudflare keeps a page for at most **1 hour**, then
   fetches a fresh one.
2. **Publishing clears them.** Every page is labelled with a **tag**, `html`.
   When you run the publish script, it tells Cloudflare "throw away everything
   tagged `html`" (a **purge**). The next reader gets a fresh page. Deploys do
   the same.
3. **Only what we choose is cached.** Caching is **opt-in**: a route has to
   call `cacheAtEdge()` (in `frontend/src/lib/cache.ts`) to be cached. Anything
   that doesn't, like `/healthz`, is never kept. You can't cache something by
   accident.

CSS and JavaScript files are a special case: their file names contain a
fingerprint of their contents (like `Base.a1b2c3.css`). Change the CSS and the
name changes, so the old cached copy is simply never asked for again.

---

## 7. What about HTTPS?

The padlock in the browser means the connection is encrypted. With the proxy
on, there are now **two** connections, and both are encrypted:

```
 Reader ──🔒──► Cloudflare ──🔒──► Railway
```

- **Reader → Cloudflare:** Cloudflare's certificate.
- **Cloudflare → Railway:** Railway's certificate.

The Cloudflare setting **SSL mode: Full** means "encrypt the second leg too,
but don't be fussy about Railway's certificate details." Railway's docs
recommend this mode for sites behind Cloudflare's proxy.

---

## 8. What `--include ApexCname` was about

A normal deploy (`pnpm infra:deploy:prod`) updates **everything** in
`alchemy.run.ts`: Railway services, the database, storage, DNS, cache rules…

When we turned the proxy on, Railway was having an outage that made its
builds very slow, so full deploys kept timing out. The only change needed was
the `proxied` switch, so we ran:

```sh
pnpm exec alchemy deploy --stage prod --include ApexCname
```

which means **"deploy only the `ApexCname` record and leave everything else
alone."** It's an escape hatch for emergencies, not the normal way to deploy:
if it were the default, nothing else would ever get updated.

---

## Cheat sheet

| Term | Plain meaning |
|---|---|
| **DNS** | The internet's contacts app: turns names into addresses |
| **DNS record** | One entry in it |
| **CNAME** | "This name is an alias for that name" |
| **TXT** | A text note, used here to prove ownership |
| **Apex** | The bare domain, `anuragpradhan.dev` |
| **`ApexCname`** | Alchemy's name for the apex CNAME record pointing at Railway |
| **`ApexVerify`** | Alchemy's name for the TXT record proving ownership to Railway |
| **Proxied (orange cloud)** | Readers go through Cloudflare, which can cache |
| **DNS only (grey cloud)** | Readers go straight to Railway |
| **Edge / CDN** | Cloudflare's data centres close to readers |
| **Cache HIT / MISS** | Served from Cloudflare's copy / fetched from Railway |
| **Purge** | Tell Cloudflare to throw copies away |
| **Cache tag** | A label on a cached page, so they can be purged in groups |
| **Alchemy** | The tool that turns `alchemy.run.ts` into real infrastructure |

### Common commands

```sh
pnpm infra:deploy:prod    # normal: deploy everything, then purge the cache
pnpm infra:purge:prod     # just clear cached pages

# Emergency: turn the proxy off (readers go straight to Railway)
#   1. set APEX_PROXIED=false in infra/.env
#   2. from infra/:
pnpm exec alchemy deploy --stage prod --include ApexCname
```
