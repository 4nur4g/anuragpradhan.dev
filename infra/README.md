# Infrastructure

All cloud resources are declared in two Alchemy stacks and deployed with
[Alchemy](https://alchemy.run):

- [`shared.run.ts`](./shared.run.ts) (`Shared`): the one Railway project, `apps`, and the
  Postgres server in it. Every site, this one and future ones, deploys its services into `apps`.
- [`alchemy.run.ts`](./alchemy.run.ts) (`AnuragPradhanDev`): everything specific to this site. There are no dashboard click-through steps beyond
the one-time prerequisites below.

> **Alchemy is alpha** (`2.0.0-beta.80`, "expect breaking changes"). It's pinned to an exact
> version along with `effect@4.0.1`. Bump on purpose, run `pnpm plan:*` first, and read the
> diff before deploying.

## What gets created

| | `staging` | `prod` | `beta` |
|---|---|---|---|
| R2 bucket | `anuragpradhan-dev-staging` | `anuragpradhan-dev-production` | none |
| R2 keys | one read-write key → `backend/.env.r2` | API: **read-write** key (`ApiWriteKey`) → Railway variable. Publisher: read-write key → `backend/.env.r2.production` | none |
| CDN | — | `cdn.anuragpradhan.dev` on the bucket, serving only `/images/*` (a WAF custom rule blocks every other path) | none (uses prod's) |
| Web Analytics | — | token from `infra/.env` → `web` service (the site itself is added in the dashboard, below) | none |
| Postgres | — | database + role `anuragpradhan_dev` on the shared server | none |
| Railway | — | in the shared `apps` project: `anuragpradhan-api` (private), `anuragpradhan-web` (public) | in the shared `apps` project: `anuragpradhan-web-beta` (no `*.up.railway.app` address), reading prod's `anuragpradhan-api` |
| Domain | — | `anuragpradhan.dev` on `anuragpradhan-web`, CNAME in Cloudflare DNS | `beta.anuragpradhan.dev` on `anuragpradhan-web-beta`, proxied CNAME and `_railway-verify.beta` TXT |
| Edge caching | — | SSL mode Full, a cache rule for the apex, Smart Tiered Cache, a purge-only key → `backend/.env.r2.production` (see [Edge caching](#edge-caching)) | none: the cache rule doesn't match the beta host |
| Access | none | only with the Mac Mini browser (below) | a Cloudflare Access application on `beta.anuragpradhan.dev`, allowing the addresses in `BETA_EMAILS` |
| Mac Mini browser | — | only with `BROWSER_TUNNEL=on` in `infra/.env`: a tunnel, `browser.anuragpradhan.dev` behind Cloudflare Access, the settings on `api`, and `backend/.env.browserd` for the Mac Mini (see [MAC-MINI.md](MAC-MINI.md)) | none |

Below, `api` and `web` are short for `anuragpradhan-api` and `anuragpradhan-web`. Service names
must be unique within a Railway project, so each site prefixes its own.

Every R2 key is a Cloudflare API token scoped to **one bucket**, turned into S3 credentials
(access key id = token id, secret = SHA-256 of the token value). Alchemy's built-in
`R2.S3Credentials` scopes to the whole account, which is why the stack mints its own.

The `Shared` stack (stage `prod` only) creates the Railway project `apps` with one Postgres 18
service. Both are retained: destroying the stack leaves them in place, because other sites'
services and data live there. The site stack reads `Shared`'s outputs with `Output.stackRef` and
adds its services to `apps`. It doesn't own the project, so destroying the site stack removes
only its own services.

At deploy time the site stack connects as the superuser and creates its own database and login
role ([`postgres-database.ts`](./postgres-database.ts)). The role can't connect to any other
database, and `api` only ever gets the role's URL, never the superuser's.

`api` reaches Postgres over Railway's private network (`postgres.railway.internal:5432`), which
never leaves the project and is already encrypted, so it doesn't use TLS on top. Postgres also
has a public TCP proxy, used only from your laptop: by the deploy (to create the database) and by
the publisher. That path uses TLS (`sslmode=require`); Railway's certificate is self-signed, so
it's encrypted but not verified.

The production API only ever *reads* from R2, so its key can't write. Writing to production is
only possible from your laptop with the publisher key.

Staging is local development: the `staging` stage deploys only a bucket for the local API and
publisher to use, never a copy of the site. The one deployed copy besides production is the
`beta` stage: a second `web` service, behind Cloudflare Access, for approving a design before it's
merged (see [Beta](#beta)).

## One-time prerequisites (you)

1. **Enable R2** in the Cloudflare dashboard → R2 Object Storage. This needs a payment method on
   file, even on the free tier. It's the one step with no API.
2. **Create a Cloudflare API token for Alchemy.** Don't use OAuth: Alchemy's OAuth scopes can't
   create API tokens, and the stack creates three of them (the bucket keys). In the dashboard,
   go to My Profile → API Tokens → Create Token → **Create Custom Token**, and name it
   `alchemy-anuragpradhan-dev`. Grant these permissions:

   | Scope | Permission | Level | Why |
   |---|---|---|---|
   | Account | Account API Tokens | Edit | mint the bucket-scoped keys |
   | Account | Workers R2 Storage | Edit | create buckets and attach `cdn.` |
   | Account | Workers Scripts | Edit | Alchemy's state-store Worker |
   | Account | Secrets Store | Edit | the state store's auth secret |
   | Zone | Zone | Read | find `anuragpradhan.dev` |
   | Zone | DNS | Edit | the apex CNAME and the `cdn.` record |
   | Zone | Zone Settings | Edit | SSL mode and Smart Tiered Cache |
   | Zone | Cache Rules | Edit | the cache rule for the apex |
   | Zone | Zone WAF | Edit | the rate limit, and the rule that keeps the CDN to images |
   | Account | Access: Apps and Policies | Edit | the beta's Access application (and the Mac Mini browser's) |

   Set Account Resources to your account and Zone Resources to **Specific zone →
   anuragpradhan.dev**. Copy the token; it's shown once.
3. **Connect Cloudflare to Alchemy** (it asks for the token and your Account ID):
   ```sh
   cd infra && pnpm exec alchemy profile edit --add Cloudflare
   ```
   Choose **API Token or API Key**, then **API Token**.
4. **Connect Railway** (before the first `shared` or prod deploy):
   ```sh
   pnpm exec alchemy profile edit --add Railway
   ```
   Use OAuth, or paste an **account** token from Railway → Account Settings → Tokens. A project
   token won't work.

Credentials are saved to `~/.alchemy/` on your machine, never in this repo.

## Deploying

```sh
cd infra
pnpm plan:staging     # preview; changes nothing
pnpm deploy:staging   # creates the bucket + key, writes backend/.env.r2

pnpm plan:shared      # once, before the first prod deploy
pnpm deploy:shared    # the shared Postgres

pnpm plan:prod
pnpm deploy:prod      # then purges cached pages (purge-after-deploy.sh)

pnpm plan:beta        # the private beta, from whatever is checked out (see Beta)
pnpm deploy:beta
pnpm destroy:beta     # takes the beta down; prod is untouched
```

Deploy `shared` first: the prod plan fails with "Reference to stack 'Shared' at stage 'prod' not
found" until it exists.

### Another project on the shared Postgres

In that project's Alchemy stack (same Cloudflare account, so the same state store), copy
`postgres-database.ts` and do what `alchemy.run.ts` does:

```ts
const shared = yield* Output.stackRef<SharedOutputs>("Shared", { stage: "prod" });
const password = yield* Alchemy.Random("DbPassword");
const db = yield* PostgresDatabase("Db", {
  adminUrl: shared.pipe(Output.map((s) => s.postgresAdminUrl)),
  privateHost: shared.pipe(Output.map((s) => s.postgresPrivateHost)),
  publicHost: shared.pipe(Output.map((s) => s.postgresPublicHost)),
  publicPort: shared.pipe(Output.map((s) => s.postgresPublicPort)),
  name: "other_project", // its own database and role
  password: password.text,
});
// The shared project, as a stub: the stack must not own it.
const project = {
  projectId: shared.pipe(Output.map((s) => s.projectId)),
  environmentId: shared.pipe(Output.map((s) => s.environmentId)),
} as unknown as Railway.Project;
// Services: { project, name: "other-project-api", env: { DATABASE_URL: db.privateUrl } }
```

Prefix its service names (`other-project-…`): they share one namespace with every other site.

The first deploy offers to **bootstrap the state store**, a small Worker in your Cloudflare
account that holds Alchemy's state. Accept it. Keeping state there rather than on disk means
losing this laptop doesn't orphan the infrastructure.

A prod deploy uploads two build contexts and Railway builds each Dockerfile: `backend/` for `api`,
and the **repo root** for `web`, because the pnpm lockfile lives there.
`frontend/Dockerfile.dockerignore` trims the root upload to about 300 KB, well under Railway's
32 MiB limit. Both images build and run together locally with `docker compose up --build`.
Deploys happen when you run `pnpm deploy:prod`, not on `git push`. Alchemy ships a GitHub Action
for CI if that's ever wanted.

## The apex domain: one manual read

Alchemy doesn't expose the CNAME target Railway assigns to a custom domain. After the first prod
deploy:

1. Railway dashboard → `apps` → `anuragpradhan-web` → Settings → Networking → `anuragpradhan.dev` → copy the CNAME
   target (`xxxx.up.railway.app`).
2. Add it to `infra/.env`:
   ```
   RAILWAY_CNAME_TARGET=xxxx.up.railway.app
   ```
3. `pnpm deploy:prod` again. Alchemy creates the record as **DNS only** (grey cloud), so
   Railway can issue the certificate. Proxying comes later, once the certificate exists:
   see [Edge caching](#edge-caching).

The same deploy also creates Railway's verification TXT record (`_railway-verify`), from values
Alchemy does report, so that one needs no copying. Any existing A or CNAME record on the apex
(a registrar's parking page, say) must be deleted first, or Cloudflare rejects the CNAME.

## The MCP server

With the editor on, the deploy also turns on the MCP server: `api` gets `MCP_PORT=8090`, and the
custom domain `mcp.anuragpradhan.dev` is attached to that port only (resource `Mcp`). Port 8080
stays private. As for the apex, the CNAME target is copied by hand once:

1. Railway dashboard → `apps` → `anuragpradhan-api` → Settings → Networking →
   `mcp.anuragpradhan.dev` → copy the CNAME target.
2. Add it to `infra/.env`:
   ```
   RAILWAY_MCP_CNAME_TARGET=xxxx.up.railway.app
   ```
3. `pnpm deploy:prod` again. That creates the CNAME (DNS only) and Railway's verification TXT
   record at `_railway-verify.mcp`. The deploy prints `mcpVerifyHost`. If it isn't
   `_railway-verify.mcp`, change the `McpVerify` record's name to match it.

Then check it, from anywhere:

```sh
curl -s https://mcp.anuragpradhan.dev/.well-known/oauth-protected-resource/mcp   # JSON
curl -s -o /dev/null -w "%{http_code}\n" -X POST https://mcp.anuragpradhan.dev/mcp            # 401
curl -s -o /dev/null -w "%{http_code}\n" https://mcp.anuragpradhan.dev/admin/api/posts        # 404
curl -s -o /dev/null -w "%{http_code}\n" https://mcp.anuragpradhan.dev/api/posts              # 404
```

The last two prove the private port isn't reachable through the MCP domain.

- **Revoke every Claude sign-in at once:** in the database, `DELETE FROM oauth_secrets WHERE kind
  IN ('access', 'refresh');`. Each app then asks to sign in again.
- **Turn it off:** unset `MCP_PORT` on `api` (remove it from `alchemy.run.ts`) and deploy.

## Web Analytics: one manual step

Cloudflare's Web Analytics API refuses API tokens, even ones with Account Settings Edit (Cloudflare
returns "Authentication error"), so Alchemy can't create the site. Add it once by hand:

1. Cloudflare dashboard → Analytics & Logs → Web Analytics → **Add a site** → `anuragpradhan.dev`.
   Choose the JavaScript snippet, not automatic setup. The site embeds the snippet itself, so
   automatic injection must stay off even once the apex is proxied, or every visit counts twice.
2. Copy the `token` value from the snippet (`data-cf-beacon='{"token": "…"}'`) into `infra/.env`:
   ```
   CF_BEACON_TOKEN=…
   ```
3. `pnpm deploy:prod`. Until it's set, the site runs without the beacon.

The token isn't a secret: it ends up in every page's HTML.

## Edge caching

With the apex proxied, Cloudflare keeps copies of pages near readers. Which responses it keeps is
decided by the site, not by Cloudflare: the cache rule says "follow the response's cache headers,
and don't cache anything without them", and only routes that call `cacheAtEdge()`
(`frontend/src/lib/cache.ts`) send them. Pages are kept at the edge for an hour and in browsers
for a minute. A publish (`backend/cmd/publish`) and `pnpm deploy:prod` purge every page by its
`html` cache tag, so changes show at once. Hashed CSS, JS and images are never purged: a changed
file gets a new name.

The one delay left: a post dated in the future goes live at midnight (`SITE_TIMEZONE`) with no
publish to purge, so it can take up to an hour to appear on `/`, in the feed and in the sitemap.

### Turning it on

The apex stays DNS-only until `APEX_PROXIED=true` is in `infra/.env`. Railway's certificate is
renewed through an HTTP challenge the proxy can get in the way of; this is why the SSL mode is
**Full, not Full (strict)**: under Full, Cloudflare tolerates the default `*.up.railway.app`
certificate Railway serves while it renews, instead of taking the site down
([Railway's SSL guide](https://docs.railway.com/networking/troubleshooting/ssl)).

1. `pnpm deploy:prod` with the apex still DNS-only. This creates the cache rule and the purge key;
   readers see no change.
2. Try it on a test subdomain first. In Railway, add `test.anuragpradhan.dev` as a custom domain
   on `anuragpradhan-web`, and in Cloudflare DNS add its CNAME, **proxied**. Railway may only
   issue its certificate with the record grey-clouded: if it waits on validation, grey-cloud the
   record until Railway shows the certificate as issued, then turn the proxy back on. The cache
   rule already covers this hostname. Then check:
   ```sh
   curl -s -o /dev/null -D - https://test.anuragpradhan.dev/ | grep -iE "cf-cache-status|cache-control"
   # first MISS, then HIT; UPDATING once a copy is over an hour old
   curl -s -o /dev/null -D - https://test.anuragpradhan.dev/healthz | grep -i cf-cache-status
   # BYPASS or DYNAMIC: never cached
   ```
3. Set `APEX_PROXIED=true` in `infra/.env` and `pnpm deploy:prod`. Repeat the checks on
   `anuragpradhan.dev`, then publish a small edit and confirm it shows at once.
4. In Web Analytics, confirm automatic setup is off for `anuragpradhan.dev` (see above).
5. Remove the test subdomain from Railway and Cloudflare DNS.

### When something goes wrong

- **Certificate stuck or expired on Railway's side:** set `APEX_PROXIED=false`, `pnpm deploy:prod`,
  wait until Railway shows the certificate as issued, then set it back to `true` and deploy.
  Readers won't notice an expired Railway certificate under Full, so check Railway's domain page
  now and then.
- **A page looks stale:** `pnpm infra:purge:prod` (from the repo root) purges every page.
- **Turning caching off entirely:** `APEX_PROXIED=false` and deploy. Readers go straight to
  Railway again; the cache rule does nothing for a DNS-only host.

## The editor

The in-browser editor (`/login`, `/admin`) is off until `infra/.env` has a username and a
password hash:

```sh
pnpm --filter anuragpradhan-web admin:hash-password   # asks twice, prints scrypt:…
```

```sh
# infra/.env
ADMIN_USERNAME=anurag
ADMIN_PASSWORD_HASH=scrypt:32768:8:1:…
```

Then `pnpm deploy:prod`. Alchemy generates the two other secrets once and keeps them in state:
`ADMIN_API_TOKEN`, which the site sends to the API, and `SESSION_SECRET`, which signs login
cookies. With admin on, the deploy also gives `api` the zone ID and purge key, so a save purges
cached pages. The same deploy creates the cache rule that skips the cache for signed-in requests
and the rate limit on `/login`, `/admin` and `/oauth` (the MCP sign-in page). Neither needs the
editor to be on.

`api` now has a **read-write** key for the production bucket (resource `ApiWriteKey`; the old
read-only `ApiReadKey` is deleted on the deploy that adds it).

- **Change the password:** hash a new one, replace `ADMIN_PASSWORD_HASH`, deploy.
- **Sign out every device** (a lost laptop, a leaked cookie): replace the `SessionSecret` resource,
  e.g. rename it in `alchemy.run.ts`, and deploy. Every existing cookie stops verifying.
- **Locked out:** after 10 wrong passwords in 15 minutes logins are refused for 15 minutes,
  site-wide. Wait, or redeploy `web` to reset the count. The CLI keeps working meanwhile.
- **Turn it off:** remove the two lines and deploy. `/login` and `/admin` then answer 404 and the
  API's admin routes don't exist.

Check after the first deploy with the editor on:

```sh
curl -s -o /dev/null -D - https://anuragpradhan.dev/admin | head -1           # 404 without a session
curl -s -o /dev/null -D - -H "Cookie: admin_session=x" https://anuragpradhan.dev/ | grep -i cf-cache-status
# DYNAMIC (or BYPASS), never HIT: a request with the cookie never touches the cache
```

Sign in, open a page and check it says `cache-control: private, no-store` and carries no
`cache-tag`. Then sign out and reload: no admin bar anywhere.

`web` still has its `*.up.railway.app` address (`webUrl` in the outputs), which reaches the site
without Cloudflare and so without the rate limit. The site's own lockout covers logins there, but
consider removing that domain in Railway once the apex works.

## Beta

A private copy of the site at `https://beta.anuragpradhan.dev`, for approving a design before it's
merged and deployed to production.

### What it is

- One Railway service, `anuragpradhan-web-beta`, in the shared `apps` project. It's built from
  the same `frontend/Dockerfile` as `web`, from **whatever is checked out on the laptop that
  deploys it**, uncommitted changes included.
- It reads production's API over Railway's private network, so it shows production's posts,
  resume, tags and series with the checked-out design. `API_URL` is a Railway reference variable,
  `${{anuragpradhan-api.RAILWAY_PRIVATE_DOMAIN}}`, which Railway fills in from the api service
  each time beta deploys. Nothing of prod's is read from Alchemy state or changed.
- It has no secrets at all: no admin username, password hash, session secret or API token, and no
  beacon token. `/login`, `/admin` and `/oauth/authorize` answer 404, and the API's admin routes
  refuse every request from it, so beta can't write anything. The API's public routes are all
  read-only.
- It runs with `NON_PRODUCTION=true`: every page says `X-Robots-Tag: noindex, nofollow` and
  `robots.txt` disallows everything.
- Cloudflare Access sits in front: only the addresses in `BETA_EMAILS` get in, by exact match.
  They sign in with a one-time PIN sent to that address, or with a Cloudflare account. A sign-in
  lasts a month. The app isn't shown in the Access app launcher.
- The site itself checks that Access let each request in, so going around Cloudflare gets a 403
  (see [Requests that skip Cloudflare](#requests-that-skip-cloudflare)).
- The DNS record is always proxied, since Access only guards traffic through Cloudflare. Beta isn't
  edge cached: the cache rules name the apex and the test host only.

It owns only what it declares: the service, its Railway domain, the Access application and two DNS
records. The zone is prod's; beta looks its id up by name and never declares it, and it declares
none of the zone's settings, rulesets or tiered cache, nor the apex. Alchemy keeps each stage's
state apart and destroys only what a stage's own state holds, so destroying beta leaves prod as it
was.

### What it can't test

- The editor, the MCP sign-in, or anything else that needs the admin variables.
- Backend or API changes, and database migrations: beta always talks to production's API.
- Edge caching and purges.
- Web Analytics.
- Share cards and link previews from other sites: their fetchers can't get past Access.
- The resume PDF: `/resume.pdf` serves production's, printed from production's page.

### Requests that skip Cloudflare

Railway's edge routes by hostname, so a request can reach `anuragpradhan-web-beta` without going
through Cloudflare, by sending `Host: beta.anuragpradhan.dev` straight to Railway. The site
refuses those itself. Beta's web service gets `CF_ACCESS_TEAM_DOMAIN` (the account's Zero Trust
team domain, a constant in `alchemy.run.ts`) and `CF_ACCESS_AUD` (the Access application's
audience tag, from the application's own output). With both set, the middleware
(`frontend/src/lib/access.ts`) checks the `Cf-Access-Jwt-Assertion` header Access adds to every
request it lets through. It checks an RS256 signature by one of the team's keys at
`/cdn-cgi/access/certs`, the audience, the issuer, and expiry, and answers anything else with a
bare `403 Forbidden`. The keys are cached for an hour and refetched when a token names a key it
hasn't seen, at most once every 30 seconds. If the keys can't be fetched, or only one of the two
variables is set, every request is refused. Production and local runs set neither, and nothing
changes for them.

Without a token, only these still answer, because Astro serves them before the middleware runs:

- `/healthz`, Railway's health check, which answers `ok`. Only a path that arrives as exactly
  `/healthz` gets through. Node and Astro collapse `//`, decode `%68` and resolve `/./` first,
  so `//healthz` is the health check too, while `/healthz/`, `/HEALTHZ` and `/healthz/../resume`
  are refused.
- The files in `frontend/public/`: the favicon, the touch icon, `resume-fallback.pdf`, the logos,
  the profile images, and the Excalidraw fonts the build copies in. All of them are public on
  production too.
- Hashed build files under `/_astro/`: CSS, JavaScript, fonts and images. These are the only part
  of an unreleased design that is reachable, and only by someone who already has the hashed file
  names, which only the pages (behind the check) list.
- The redirects in `astro.config.mjs` (`/work`, `/journey`): a 301 carrying only the `Location`.
- Astro's own refusal of a cross-site form POST: a 403 with a one-line message.

### First-time setup

In this order:

1. **Token.** Give the Alchemy token **Account → Access: Apps and Policies → Edit** (see the
   table in [One-time prerequisites](#one-time-prerequisites-you)), if it doesn't have it yet.
2. **One-time PIN.** Cloudflare dashboard → Zero Trust → Integrations → Identity providers. If
   One-time PIN isn't listed, Add → One-time PIN. (If Zero Trust has never been opened, it first
   asks for a team name and the Free plan.) It's account-wide and shared by every Access app, so
   it's left out of Alchemy on purpose: a stage that owned it could delete it on destroy, and
   declaring one where it already exists would fail or take it over.
3. **Who may open it.** In `infra/.env`:
   ```
   BETA_EMAILS=first@example.com,second@example.com
   ```
   With this empty, `pnpm deploy:beta` stops with an error; beta is never deployed without Access.
4. **First deploy.** `cd infra && pnpm plan:beta`, read it, then `pnpm deploy:beta`. This creates
   the service, its Railway domain and the Access application. There's no DNS record yet, so
   nothing answers at the address.
5. **The CNAME target.** Railway dashboard → `apps` → `anuragpradhan-web-beta` → Settings →
   Networking → `beta.anuragpradhan.dev` → copy the CNAME target into `infra/.env`:
   ```
   RAILWAY_BETA_CNAME_TARGET=xxxx.up.railway.app
   ```
6. **Second deploy.** `pnpm deploy:beta` again. That creates the proxied CNAME, which names the
   Access application in its comment, so it can only be created once the application exists, and
   Railway's verification record at `_railway-verify.beta`. The deploy prints `verifyHost`. If it
   isn't `_railway-verify.beta`, change the `Verify` record's name in `alchemy.run.ts` to match.
7. **The certificate.** Railway may show its certificate for the domain as pending for a long
   time, or never issue it, since its HTTP check meets Access. That's fine: the zone's SSL mode
   is Full (prod's `SslMode`), so Cloudflare accepts the default certificate Railway serves
   meanwhile. **Never turn the proxy off to help it along**: that serves beta with no Access in
   front. If prod ever moves the zone to Full (strict), beta stops working until Railway has its
   own certificate.
8. **Check.**
   ```sh
   curl -s -o /dev/null -D - https://beta.anuragpradhan.dev/ | grep -iE "^HTTP|^location"
   # 302 to <team>.cloudflareaccess.com: Access is in front
   ```
   Then open it in a browser, choose One-time PIN, enter a listed address and the code it gets.
   The page's response headers include `x-robots-tag: noindex, nofollow`.

### Day to day

Check out the branch to review and deploy it:

```sh
git switch some-branch
cd infra && pnpm deploy:beta
```

Railway rebuilds `anuragpradhan-web-beta` only. There's one beta: the last deploy wins. Changes
published to production show on beta straight away, since it reads the same API and nothing is
cached at the edge.

### Adding or removing a person

Edit `BETA_EMAILS` in `infra/.env` and `pnpm deploy:beta`. The Access policy is updated in place.
Someone removed keeps a session they already have until it runs out (up to a month); to end it at
once, revoke it in Zero Trust (Access → Applications, `anuragpradhan.dev beta`).

### Taking it down

```sh
cd infra && pnpm destroy:beta
```

This deletes the service, its domain, the Access application and the two records, and nothing
else: not the zone or its settings, not prod's services, not the One-time PIN login. It works with
`BETA_EMAILS` empty (the script sets `BETA_TEARDOWN=1`, which only matters when the list is
empty). If you bring beta back later, Railway may assign a new CNAME target: copy it again.

## Local env files

The Go API and publisher read `backend/.env` (your own: `DATABASE_URL` for local Postgres, etc.)
and then `backend/.env.r2` (generated). Running the publisher against production uses
`backend/.env.r2.production`, which holds this site's database URL (the same role `api` uses),
the publisher key, and the zone ID and purge-only key it uses to clear cached pages.
Every one of these files is gitignored and written `0600`.

## Checking it worked

```sh
cd infra && pnpm exec alchemy state ls -r AnuragPradhanDev/staging   # what Alchemy thinks exists
npx wrangler r2 bucket list                              # what Cloudflare thinks exists

# Round-trip with the generated staging key (needs: brew install awscli)
set -a; source ../backend/.env.r2; set +a
AWS_ACCESS_KEY_ID=$R2_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY=$R2_SECRET_ACCESS_KEY AWS_DEFAULT_REGION=auto \
  aws s3 ls "s3://$R2_BUCKET" --endpoint-url "$R2_ENDPOINT"
```

Wrangler is only for ad-hoc inspection. Never create or change resources with it, or with the
dashboard: Alchemy owns them and would see the change as drift. If something does change behind
its back, `pnpm exec alchemy drift --stage prod` shows what's different.

## Known rough edges (beta.80)

- **CNAME target** isn't exposed (above).
- **Web Analytics** sites can't be created with an API token (above).
- The test subdomain in [Edge caching](#edge-caching) is set up by hand: it exists for one check
  and is removed after.
- Railway's private DNS name is read from the `api` service output and passed to `web`, never
  hardcoded. Alchemy's own Railway test suite has a known issue with custom private-network
  names, and this avoids depending on one. Beta, a different stage, can't read that output, so it
  asks Railway for the same name with a reference variable instead.
- `api` must listen on `[::]` and `web` on `HOST=::`. Railway's private network is IPv6
  (dual-stack in new environments).
