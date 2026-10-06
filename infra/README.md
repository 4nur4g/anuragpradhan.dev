# Infrastructure

All cloud resources are declared in [`alchemy.run.ts`](./alchemy.run.ts) and
deployed with [Alchemy](https://alchemy.run). There are no dashboard click-through steps beyond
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
| Web Analytics | — | RUM site for `anuragpradhan.dev`; token → `web` |
| Railway | — | project `anuragpradhan-dev`: Postgres 18, `api` (private), `web` (public) |
| Domain | — | `anuragpradhan.dev` on `web`, CNAME in Cloudflare DNS |

Every R2 key is a Cloudflare API token scoped to **one bucket**, turned into S3 credentials
(access key id = token id, secret = SHA-256 of the token value). Alchemy's built-in
`R2.S3Credentials` scopes to the whole account, which is why the stack mints its own.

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
   | Account | Account Settings | Edit | the Web Analytics site |
   | Zone | Zone | Read | find `anuragpradhan.dev` |
   | Zone | DNS | Edit | the apex CNAME and the `cdn.` record |

   Set Account Resources to your account and Zone Resources to **Specific zone →
   anuragpradhan.dev**. Copy the token; it's shown once.
3. **Connect Cloudflare to Alchemy** (it asks for the token and your Account ID):
   ```sh
   cd infra && pnpm exec alchemy profile edit --add Cloudflare
   ```
   Choose **API Token or API Key**, then **API Token**.
4. **Connect Railway** (before the first prod deploy only):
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

pnpm plan:prod
pnpm deploy:prod
```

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

1. Railway dashboard → `web` → Settings → Networking → `anuragpradhan.dev` → copy the CNAME
   target (`xxxx.up.railway.app`).
2. Add it to `infra/.env`:
   ```
   RAILWAY_CNAME_TARGET=xxxx.up.railway.app
   ```
3. `pnpm deploy:prod` again. Alchemy creates the record as **DNS only** (grey cloud), so
   Railway can issue the certificate. Leaving it proxied causes a certificate loop.

## Local env files

The Go API and publisher read `backend/.env` (your own: `DATABASE_URL` for local Postgres, etc.)
and then `backend/.env.r2` (generated). Running the publisher against production uses
`backend/.env.r2.production`, which holds the Railway Postgres public URL and the publisher key.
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
- Railway's private DNS name is read from the `api` service output and passed to `web`, never
  hardcoded. Alchemy's own Railway test suite has a known issue with custom private-network
  names, and this avoids depending on one.
- `api` must listen on `[::]` and `web` on `HOST=::`. Railway's private network is IPv6
  (dual-stack in new environments).
