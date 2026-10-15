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

| | `staging` | `prod` |
|---|---|---|
| R2 bucket | `anuragpradhan-dev-staging` | `anuragpradhan-dev-production` |
| R2 keys | one read-write key → `backend/.env.r2` | API: **read-only** key → Railway variable. Publisher: read-write key → `backend/.env.r2.production` |
| CDN | — | `cdn.anuragpradhan.dev` on the bucket |
| Web Analytics | — | token from `infra/.env` → `web` service (the site itself is added in the dashboard, below) |
| Postgres | — | database + role `anuragpradhan_dev` on the shared server |
| Railway | — | in the shared `apps` project: `anuragpradhan-api` (private), `anuragpradhan-web` (public) |
| Domain | — | `anuragpradhan.dev` on `anuragpradhan-web`, CNAME in Cloudflare DNS |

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

Staging is local development: there's no deployed staging stack, only a bucket for the local API
and publisher to use.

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
pnpm deploy:prod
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
   Railway can issue the certificate. Leaving it proxied causes a certificate loop.

The same deploy also creates Railway's verification TXT record (`_railway-verify`), from values
Alchemy does report, so that one needs no copying. Any existing A or CNAME record on the apex
(a registrar's parking page, say) must be deleted first, or Cloudflare rejects the CNAME.

## Web Analytics: one manual step

Cloudflare's Web Analytics API refuses API tokens, even ones with Account Settings Edit (Cloudflare
returns "Authentication error"), so Alchemy can't create the site. Add it once by hand:

1. Cloudflare dashboard → Analytics & Logs → Web Analytics → **Add a site** → `anuragpradhan.dev`.
   Choose the JavaScript snippet, not automatic setup: the domain is DNS-only, so Cloudflare
   can't inject it.
2. Copy the `token` value from the snippet (`data-cf-beacon='{"token": "…"}'`) into `infra/.env`:
   ```
   CF_BEACON_TOKEN=…
   ```
3. `pnpm deploy:prod`. Until it's set, the site runs without the beacon.

The token isn't a secret: it ends up in every page's HTML.

## Local env files

The Go API and publisher read `backend/.env` (your own: `DATABASE_URL` for local Postgres, etc.)
and then `backend/.env.r2` (generated). Running the publisher against production uses
`backend/.env.r2.production`, which holds this site's database URL (the same role `api` uses) and
the publisher key.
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
- Railway's private DNS name is read from the `api` service output and passed to `web`, never
  hardcoded. Alchemy's own Railway test suite has a known issue with custom private-network
  names, and this avoids depending on one.
- `api` must listen on `[::]` and `web` on `HOST=::`. Railway's private network is IPv6
  (dual-stack in new environments).
