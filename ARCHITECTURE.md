# anuragpradhan.dev — architecture

The system design for the implementation phase. Nothing here is built yet; this is the contract
that phase starts from.

**Design constraint:** one author, a few posts a month, and a hard preference for the reader
downloading as little as possible. Every choice below follows from that.

---

## 1. Stack

| Layer | Choice | Why this and not something else |
|---|---|---|
| Frontend | **Astro** (SSR, `@astrojs/node`) | Server-renders every page and ships no framework runtime; the only JS is the theme script and the small `<ClientRouter />` for reload-free navigation. React islands remain available if interactivity is ever needed — none is today. |
| API | **Go + Gin** | Small, fast, single static binary. Gin because it's the conventional choice and the routing needs are trivial. |
| Database | **Postgres** (Railway) | Post metadata only. One server in the shared Railway project, which future projects also deploy into; this site has its own database and role on it. |
| Object storage | **Cloudflare R2** | S3-compatible, no egress fees. Staging and production buckets. |
| Hosting | **Railway** | Three services from one repo, managed Postgres, TLS handled. |

### Versions

Checked 2026-10-05. Pin these in `go.mod` / `package.json` and bump deliberately.

| Runtime | Version | Note |
|---|---|---|
| Go | **1.27.1** | current stable |
| Node | **24 LTS** (`node:24-alpine`) | Astro 7 needs ≥22.12. Node 26 becomes LTS on 2026-10-28 — bump then, not before. |
| Postgres | **18** (`postgres:18-alpine`) | supported until 2030 |

| Frontend | Version |
|---|---|
| `astro` | 7.3.5 |
| `@astrojs/node` | 11.1.6 |
| `@astrojs/rss` | 4.0.19 |
| `typescript` (dev) | 6.0.3 — `astro check` doesn't support TypeScript 7 yet; `infra/` uses 7.0.2 |

| Backend | Version | Role |
|---|---|---|
| `github.com/gin-gonic/gin` | v1.12.0 | HTTP router |
| `github.com/jackc/pgx/v5` | v5.11.0 | Postgres driver + pool |
| `github.com/golang-migrate/migrate/v4` | v4.20.1 | schema migrations |
| `github.com/aws/aws-sdk-go-v2` | v1.47.1 | AWS SDK core |
| `github.com/aws/aws-sdk-go-v2/service/s3` | v1.114.0 | R2 client (R2 speaks S3) |
| `go.yaml.in/yaml/v3` | v3.0.5 | frontmatter (the maintained successor to `gopkg.in/yaml.v3`) |
| `github.com/yuin/goldmark` | v1.8.6 | markdown → HTML |
| `github.com/alecthomas/chroma/v2` | v2.27.0 | syntax highlighting |
| `golang.org/x/image` | v0.46.0 | publisher only — draws OpenGraph cards (fonts embedded in `internal/og/fonts`, OFL), reads WebP sizes |
| `github.com/air-verse/air` | v1.67.4 | **dev only** — live reload |

### Dependencies — deliberately few

**Frontend:** the three Astro packages above. No UI library, no CSS framework — the design spec is
small enough to hand-write, and Tailwind would ship more config than CSS. `@astrojs/sitemap` was
dropped: it only sees static routes, so on a server-rendered site it would miss every post.
`sitemap.xml` is a 20-line endpoint instead.

**Backend:** exactly the list above. Two candidates were left out on purpose:
`goldmark-highlighting` (last released 2023, pins an old chroma — the ~40-line hook in
`internal/render` uses chroma directly) and `godotenv` (the `.env` loader in `internal/config` is
30 lines).

No ORM. No dependency-injection framework. No logging library — `log/slog` is in the standard
library. No HTML sanitiser: goldmark does not render raw HTML unless you explicitly pass
`html.WithUnsafe()`, and we don't, so there is no injection surface to sanitise. (If raw HTML in
posts is ever wanted, that's the moment to add `bluemonday` — not before.)

## 2. Repository layout

```
anuragpradhan/
├── frontend/          Astro site
│   ├── design/        DESIGN.md, boat.dev notes, HTML mockups (the visual source of truth)
│   ├── src/pages/     index.astro, blog/[slug].astro, rss.xml.ts
│   ├── src/layouts/   Base.astro (theme script, meta tags, header, footer)
│   ├── src/lib/api.ts typed fetch wrapper for the Go API
│   └── src/styles/    global.css  ← port of design/mockups/style.css
├── backend/           one Go module, two entry points
│   ├── cmd/api/       main.go — the HTTP API
│   ├── cmd/publish/   main.go — the publisher CLI
│   ├── internal/      handlers, store (pgx), storage (R2), render (goldmark), frontmatter
│   └── migrations/    0001_init.up.sql, …
├── posts/             markdown sources, committed to git
├── infra/             alchemy.run.ts — every cloud resource, as code; README is the runbook
├── ARCHITECTURE.md    this file
└── pnpm-workspace.yaml   frontend + infra share one lockfile; backend is a Go module
```

One git repository holds everything. A change that touches the API contract and the page that
consumes it lands in one commit.

The publisher is `cmd/publish` inside the backend module, not a separate top-level project. It
needs an R2 client and a Postgres connection — exactly what `internal/storage` and
`internal/store` already provide — so a second module would mean a second copy of both.

## 3. Data model

```sql
CREATE TABLE posts (
    id           BIGSERIAL PRIMARY KEY,
    slug         TEXT UNIQUE NOT NULL,
    title        TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    tags         TEXT[] NOT NULL DEFAULT '{}',
    r2_key       TEXT NOT NULL,
    reading_time INT  NOT NULL DEFAULT 0,
    status       TEXT NOT NULL DEFAULT 'draft'
                 CHECK (status IN ('draft', 'published')),
    published_at TIMESTAMPTZ,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX posts_published_idx
    ON posts (published_at DESC)
    WHERE status = 'published';
```

The post *body* is never in Postgres — only the pointer to it.

### Why Postgres and not a document store

At ~50 rows and two queries, any database works — this is not a performance decision. It's about
which one catches a mistake.

Every post has an identical shape, so there is no document-shaped variance for MongoDB's
flexibility to exploit; you'd take on the flexibility without ever using it. The concrete cost:
a publisher bug that writes `titel` instead of `title` silently inserts a new field in Mongo,
and is an immediate error against this schema. `slug TEXT UNIQUE` and the `status` CHECK
constraint are declared once, in a migration, version-controlled next to the code that depends
on them. Mongo can do both — unique indexes and JSON Schema validators are real features — but
they're configured imperatively and are easy to leave out.

The argument that *would* favour a document store — keep post bodies in the database instead of
object storage — isn't actually Mongo-specific: a Postgres `TEXT` column holds a blog post just
as happily. Bodies live in R2 because of how publishing should work, not because of a database
limitation.

Railway's managed Postgres is also first-class, where Mongo would be a community template.

### On the ORM question: there isn't one

`pgx` is a **driver**, not an ORM. Queries are hand-written SQL:

```go
rows, err := pool.Query(ctx,
    `SELECT slug, title, description, tags, published_at
       FROM posts
      WHERE status = 'published' AND published_at <= now()
      ORDER BY published_at DESC`)
```

There are four queries in the whole system. An ORM would add a dependency, a mapping layer, and a
class of surprising generated SQL, in exchange for saving perhaps thirty lines. If hand-written
SQL starts to chafe, the right next step is **`sqlc`** (generates type-safe Go from `.sql` files —
still not an ORM, no runtime), not GORM.

### On migrations: a separate concern, and automatic

Migrations and data access are orthogonal — ORMs often bundle them, which is why they feel
coupled. `golang-migrate` is just the migration half, used here as a **Go library, not a CLI**:

```go
//go:embed migrations/*.sql
var migrationFS embed.FS
// on startup: build an iofs source from migrationFS, then m.Up()
```

Consequences worth knowing:

- Migrations are **compiled into the binary** and run automatically when the API boots. No
  separate tool installed in production, no manual step on deploy, nothing to forget.
- `golang-migrate` takes a Postgres **advisory lock** before running, so two instances starting
  at once can't both migrate. Safe even if Railway overlaps deploys.
- A `schema_migrations` table tracks which versions have been applied; already-applied migrations
  are skipped, so startup is a no-op in the normal case.
- Files are plain SQL pairs — `0001_init.up.sql` / `0001_init.down.sql`. You can write them by
  hand in an editor. The `migrate` CLI (`brew install golang-migrate`) is optional and only
  useful locally for scaffolding a correctly-numbered pair and for `force`-ing a version if a
  migration ever fails halfway.

So: no manual running, and the only config is the embed directive above.

## 4. Content flow

Posts are markdown files with YAML frontmatter, committed to git:

```markdown
---
slug: serving-markdown-from-object-storage
title: Serving markdown from object storage without regretting it
description: A small Go service, R2, and the caching layer that made it boring.
tags: [go, infra]
published_at: 2026-09-12
status: published
---

Body starts here.
```

Publishing is one command:

```bash
publish --env staging    posts/serving-markdown.md   # → staging bucket + local DB
publish --env production posts/serving-markdown.md   # → prod bucket + Railway DB
```

The CLI parses frontmatter, `PutObject`s the body to `posts/<slug>.md` in the target bucket,
uploads any referenced local images to `images/<slug>/`, and upserts the row by `slug`.

### Dates and time zones

`published_at: 2026-10-06` is a date on **your** calendar. It's stored as midnight UTC, so it
displays as "Oct 6" to every reader, and the post goes live at midnight on Oct 6 in
`SITE_TIMEZONE` (default `Asia/Kolkata`). Comparing against UTC instead would hide every post
dated "today" until 05:30 IST. Covered by `internal/store` tests at UTC+14 and UTC−11.

### Images

An image referenced as `./images/diagram.png` is uploaded as
`images/<slug>/diagram.<8-hex content hash>.png`, and the stored markdown is rewritten to match.
Editing an image therefore changes its URL, so browser and CDN caches can't serve the old one.
An unchanged image keeps its URL across republishes.

### Publish semantics

**Incremental, never a sync.** R2 is a flat key–value store: `posts/foo.md` is one key that
happens to contain a slash, not a file in a folder. A publish is a `PutObject` against exactly
one key plus one `INSERT … ON CONFLICT (slug) DO UPDATE`. Posts you didn't name are untouched,
and nothing is ever deleted implicitly. The bucket ends up as:

```
posts/connection-pools.md
posts/serving-markdown.md
images/serving-markdown/diagram.png
```

**Re-publishing is the same command.** `PutObject` creates or overwrites identically, and the
Postgres write is an upsert, so there's no separate "edit" path — fix a typo, run it again.

**Unpublishing** is `status: draft` in the frontmatter plus a republish. The listing query filters
on `status = 'published'`, so the post disappears from the site while the object stays in the
bucket. Hard deletion is a manual `aws s3 rm` plus a `DELETE` — rare enough not to automate.

**Slug renames leave orphans.** Changing `slug` in the frontmatter makes the next publish write a
*new* key and *insert a new row*; the old object and row survive, so the old URL keeps serving
the old content. Decide once, at implementation time, between:

- making the CLI detect it (keep an immutable `id` in frontmatter, look up the previous slug,
  delete the old key and row, and write a redirect) — correct, more code; or
- treating a rename as unpublish-then-republish by hand — fine at this volume.

**`publish ../posts/*.md`** — the shell glob — publishes everything, for seeding a fresh
environment. It's still N independent upserts, not a destructive sync: it never removes anything
from the bucket. Every file is parsed and validated before the first write, so one bad file
can't leave a half-published batch.

Note that R2 stores **raw markdown**, not rendered HTML. Rendering happens at read time in the
API, so changing the renderer, the syntax theme, or the HTML structure needs no republishing at
all — just a redeploy.

Read path: **Astro page → Go API → Postgres (metadata) + R2 (body) → goldmark → HTML**.

The API renders markdown to sanitised, syntax-highlighted HTML server-side and caches the result
in memory keyed by `slug + updated_at`, so a cold request hits R2 once and every later one is a
map lookup. Astro receives finished HTML and injects it — no markdown parser reaches the browser.

In production, Cloudflare's edge keeps the finished pages in front of all of this, and a publish
purges them (§8, Caching).

## 5. API

| Endpoint | Returns |
|---|---|
| `GET /api/posts` | Published posts, newest first: slug, title, description, tags, dates, reading time. No body. |
| `GET /api/posts/:slug` | The above plus `content_html`. 404 if missing, draft, or future-dated. |
| `GET /healthz` | Liveness — checks DB connectivity. Used by Railway. |

The API is read-only and internal: on Railway it is **not** publicly exposed. All writes happen
through the CLI.

## 6. Environments

Every value in the production column is set by `infra/alchemy.run.ts`; none is typed into a
dashboard. See [`infra/README.md`](./infra/README.md).

Staging and production differ **only by environment variables** — there is no code branching and
no build flag.

| Variable | Local / staging | Production |
|---|---|---|
| `DATABASE_URL` | local Postgres | this site's role on the shared Postgres: private network for `api`, public TCP proxy for the laptop publisher |
| `R2_BUCKET` | `anuragpradhan-dev-staging` | `anuragpradhan-dev-production` |
| `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_ENDPOINT` | read-write key, generated into `backend/.env.r2` | `api`: read-only key. Publisher: read-write key in `backend/.env.r2.production` |
| `API_URL` (frontend) | `http://localhost:8080` | `http://<api dnsName>:8080`, wired from the `api` service output |
| `SITE_URL` (frontend) | `http://localhost:4321` | `https://anuragpradhan.dev` |
| `CF_BEACON_TOKEN` (frontend) | unset | Web Analytics site token, added in the Cloudflare dashboard and passed in through `infra/.env` |
| `SITE_TIMEZONE` (api) | `Asia/Kolkata` | `Asia/Kolkata` |
| `ASSET_BASE` (api) | `/assets` (the site relays images from the private bucket via the API; browsers never call the API) | `https://cdn.anuragpradhan.dev` |
| `CF_ZONE_ID`, `CF_PURGE_TOKEN` (publisher) | unset: staging is never purged | the zone and a key that can only purge its cache, in `backend/.env.r2.production` |

Frontend variables are declared with `astro:env` as server secrets, so they're **read when the
server starts** rather than baked in at build time. That matters on Railway, where they only exist
at runtime.

**Staging is the local development environment** — there is no deployed staging stack. The
staging bucket exists so that experimenting with uploads never touches production content.

## 7. Local development

```bash
# once
docker run -d --name blog-pg -p 5432:5432 \
  -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=blog postgres:18-alpine

cd backend  && air                       # :8080, live reload, migrates on boot
cd frontend && npm run dev               # :4321, HMR
```

Each service reads its own `.env` (gitignored; `.env.example` committed). The backend also loads
`backend/.env.r2`, which `pnpm deploy:staging` in `infra/` generates with the staging R2 key. Astro fetches the API
server-side, so no CORS configuration is needed.

### Live reload with Air

Yes — `air` for the Go side, so both halves of the stack reload on save. Astro's dev server
already does HMR; without Air you'd be manually restarting `go run` every time you touch a
handler, which gets old within an hour.

Install (note the module moved from `cosmtrek/air` to **`air-verse/air`** — most tutorials are
still out of date):

```bash
go install github.com/air-verse/air@latest
```

`backend/.air.toml`:

```toml
root = "."
tmp_dir = "tmp"

[build]
  cmd = "go build -o ./tmp/api ./cmd/api"
  bin = "./tmp/api"
  include_ext = ["go", "sql"]      # rebuild on migration edits too
  exclude_dir = ["tmp", "migrations/testdata"]
  delay = 200
  stop_on_error = true

[misc]
  clean_on_exit = true
```

Air is a **development dependency only**. It never enters a Dockerfile, and because it's
installed with `go install` rather than imported, it doesn't appear in `go.mod` either. Add
`backend/tmp/` to `.gitignore`.

The publisher CLI doesn't need Air — it's a one-shot command, so `go run ./cmd/publish` is right.

## 8. Production on Railway

Declared in `infra/shared.run.ts` (`pnpm deploy:shared`) and `infra/alchemy.run.ts`
(`pnpm deploy:prod`). Full runbook in [`infra/README.md`](./infra/README.md). One Railway
project, `apps`, shared by every site: the shared stack owns it and Postgres, and this site's
stack adds two services, named `anuragpradhan-web` and `anuragpradhan-api` because service names
are unique per project (`web` and `api` below):

1. **`web`** — `frontend/Dockerfile`, built from the **repo root** (the pnpm lockfile lives
   there; `frontend/Dockerfile.dockerignore` keeps the upload to ~300 KB). At build time only,
   `vite.ssr.noExternal` bundles every server dependency into `dist/`, so the runtime image is `node:24-alpine` plus
   `dist/` — no `node_modules` (240 MB, of which ~235 MB is the Node base image). The only public service; custom
   domain `anuragpradhan.dev`. Must bind `HOST=::` and honour Railway's injected `PORT`.
2. **`api`** — Dockerfile in `backend/`. Multi-stage: `golang:1.27-alpine` builds a static binary,
   final stage is `gcr.io/distroless/static`. Not publicly exposed; reachable at
   `anuragpradhan-api.railway.internal:8080`. Must listen on `[::]:8080` — Railway private networking resolves
   to IPv6 (new environments are dual-stack, legacy ones IPv6-only), and a server bound to
   `0.0.0.0` will be unreachable.
3. **Postgres 18**, owned by the shared stack so future projects can use the same server.
   Railway's `postgres-ssl:18` image. This site gets its own database and login role
   (`anuragpradhan_dev`), created by the site stack at deploy time; the role can't connect to
   other projects' databases. `api` connects over the private network
   (`postgres.railway.internal`). A public TCP proxy (`sslmode=require`) exists only for the
   laptop: the deploy that creates the database, and the publisher.

Alchemy uploads `backend/` and the repo root, and Railway builds each Dockerfile, so **a deploy is
`pnpm deploy:prod`, not a `git push`**. Alchemy's GitHub Action can take this over later. Railway
terminates TLS, so there is no reverse proxy in the stack. A `docker-compose.yml` mirroring these three services is kept for local prod-parity testing
only — it is not the deployment mechanism.

**Caching:** three layers, none of which needs a rebuild when a post changes.

| Layer | What | How long | Cleared by |
|---|---|---|---|
| Browser | pages | 60 s | expiry only |
| Cloudflare edge | pages, RSS, sitemap (tag `html`); link previews (tag `preview`) | 1 h; previews 1 day | publish and `pnpm deploy:prod` purge tag `html` |
| `api` memory | rendered post HTML | until `updated_at` changes | republishing |

Hashed files (`/_astro/*`, post images) are `immutable` for a year everywhere: a changed file gets a
new URL, so they're never purged.

Caching is **opt-in**. A route opts in with `cacheAtEdge()` (`frontend/src/lib/cache.ts`), which
sets `Cache-Control` for browsers, `Cloudflare-CDN-Cache-Control` for the edge, and `Cache-Tag`.
`frontend/src/middleware.ts` marks every other response, and every 5xx, `no-store`, and the
Cloudflare cache rule bypasses the cache for any response without cache headers, so forgetting to
opt in costs a round trip, never a stale or shared page. The edge only caches while the apex is
proxied (`APEX_PROXIED` in `infra/.env`); see [`infra/README.md`](./infra/README.md#edge-caching).

A post dated in the future goes live at midnight `SITE_TIMEZONE` with no publish to purge the
edge, so it can take up to the edge TTL (an hour) to appear on `/`, in the feed and the sitemap.

**Backups:** enable Railway's Postgres backups. The exposure is low — post bodies live in git and
R2, so the database holds only reconstructible metadata.

## 9. Deliberate non-goals

No admin UI or authentication (the CLI is the editor). No comments. No search — at this post count,
Cmd+F on the homepage is sufficient. No client-side state or SPA framework — navigation is smooth via `<ClientRouter />`, but every URL is still a server-rendered page. No analytics beyond Cloudflare's cookieless
beacon. Each of these is easy to add later and none of them earns its complexity today.

## 10. Build order

| | Step | Status |
|---|---|---|
| 1 | Port the mockup CSS into Astro | done — `frontend/src/styles/global.css` |
| 2 | Postgres schema + migrations | done — `backend/migrations/` |
| 3 | Go API, markdown rendering | done — unit + handler tests |
| 4 | Wire Astro to the API | done |
| 5 | Publisher CLI | done — tested end to end against Postgres + an S3 stand-in |
| 6 | Dockerfiles | done — both images built and run together via `docker-compose.yml` |
| 7 | RSS, sitemap, robots, OG tags, analytics beacon | done |
| 8 | `pnpm infra:deploy:staging` | **needs your Cloudflare login** (`infra/README.md`) |
| 9 | `pnpm infra:deploy:prod`, then the apex CNAME | **needs Cloudflare + Railway logins** |

Nothing has been deployed. Everything up to step 7 runs locally.
