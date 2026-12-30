# anuragpradhan.dev — architecture

How the site is built, and why. It is live at [anuragpradhan.dev](https://anuragpradhan.dev):
an Astro site and a Go API on Railway, Postgres for metadata, Cloudflare R2 for post bodies and
images, Cloudflare in front, and a Mac Mini at home that draws diagrams and backs posts up to git.
Posts are written in a browser editor, through an MCP server, or as markdown files.

**Design constraint:** one author, a few posts a month, and a hard preference for the reader
downloading as little as possible. Every choice below follows from that.

This file is the *why* and the shape of the system. The how-to lives elsewhere, and this file
links to it rather than repeating it:

- [`README.md`](./README.md): running it locally, writing in the browser, with Claude, or as files.
- [`CONTRIBUTING.md`](./CONTRIBUTING.md): the two local routes in detail, ports, the checks.
- [`frontend/design/DESIGN.md`](./frontend/design/DESIGN.md): the visual design.
- [`infra/README.md`](./infra/README.md): the deploy runbook. [`infra/MAC-MINI.md`](./infra/MAC-MINI.md):
  the Mac Mini's browser and the post backup.

## The system at a glance

```mermaid
flowchart LR
  reader(["Reader's browser"])
  author(["Author's browser<br/>/login, /admin"])
  claude(["MCP clients<br/>Claude Code, claude.ai"])

  subgraph cf["Cloudflare"]
    edge["anuragpradhan.dev<br/>DNS, edge cache, rate limit"]
    cdn["cdn.anuragpradhan.dev<br/>R2 domain, /images/ only"]
    r2[("R2 bucket<br/>bodies, images, drawings, PDFs")]
    cfbr["Browser Rendering<br/>(fallback)"]
    purgeapi["Cache purge API"]
  end

  subgraph rw["Railway: shared project 'apps'"]
    web["anuragpradhan-web<br/>Astro SSR :4321"]
    api["anuragpradhan-api<br/>Go: API :8080 (private)<br/>MCP :8090"]
    pg[("Postgres 18<br/>database anuragpradhan_dev")]
  end

  subgraph mini["Mac Mini at home"]
    browserd["browserd + Chrome<br/>via Cloudflare Tunnel<br/>browser.anuragpradhan.dev"]
    backup["weekly post backup<br/>backup-posts.sh"]
  end

  gh[("Private GitHub repo<br/>anuragpradhan.dev-posts")]

  reader --> edge
  reader -->|images| cdn
  author --> edge
  edge --> web
  cdn --- r2
  web -->|private network| api
  claude -->|"mcp.anuragpradhan.dev<br/>(DNS only)"| api
  api --> pg
  api --> r2
  api -->|"draw / print: first"| browserd
  api -->|"then"| cfbr
  browserd -.->|loads site pages| edge
  cfbr -.->|loads site pages| edge
  api --> purgeapi
  backup -->|"publish --pull-all<br/>(TCP proxy)"| pg
  backup --> r2
  backup -->|git push| gh
```

Readers only ever talk to Cloudflare: pages come from `web` through the edge, images from the
bucket's own domain. `api` has no public address except the MCP port's custom domain. The
browsers that draw diagrams and print the resume load the site's own pages, like any reader.

---

## 1. Stack

| Layer | Choice | Why this and not something else |
|---|---|---|
| Frontend | **Astro** (SSR, `@astrojs/node`) | Server-renders every page and ships no framework runtime. Readers get small scripts only: the theme and site-UI scripts and the contents rail in `frontend/src/layouts/Base.astro`, the homepage's hero banner, view switch and shelf, the covers' drawings, the command menu (⌘K), the figure viewer on a post with a diagram or image (§4), and `<ClientRouter />` for reload-free navigation with hover prefetch (`astro.config.mjs`). React is a dependency only for the one page that draws Excalidraw drawings (§4); no reader page uses it. |
| API | **Go + Gin** | Small, fast, single static binary. Gin because it's the conventional choice and the routing needs are trivial. The MCP server runs in the same binary on a second port. |
| Database | **Postgres** (Railway) | Post metadata, curation, the resume, the MCP server's sign-in state and the diagram queue. One server in a Railway project shared with future projects; this site has its own database and role on it. |
| Object storage | **Cloudflare R2** | S3-compatible, no egress fees. Post bodies, images, diagram drawings, resume PDFs. A production bucket, and a staging bucket for the owner's local testing. |
| Hosting | **Railway** | Two services from this repo (`web`, `api`) in a shared project with its Postgres; TLS handled. |
| Edge | **Cloudflare** | DNS, page caching, the CDN domain on the bucket, a rate limit, Browser Rendering, and the tunnel to the Mac Mini. |
| Infra as code | **[Alchemy](https://alchemy.run)** | Every cloud resource is declared in `infra/`; nothing is typed into a dashboard beyond one-time prerequisites. |

### Versions

Pinned in `backend/go.mod`, `frontend/package.json` and the Dockerfiles; bump deliberately.

| Runtime | Version | Note |
|---|---|---|
| Go | **1.27.1** | `go.mod`; `golang:1.27-alpine` builds the API image |
| Node | **24 LTS** (`node:24-alpine`) | Astro 7 needs ≥22.12. Node 26 became LTS on 2026-10-28; moving to it is a deliberate bump not yet made. |
| Postgres | **18** | `postgres:18-alpine` locally, Railway's `postgres-ssl:18` in production |

| Frontend | Version |
|---|---|
| `astro` | 7.3.5 |
| `@astrojs/node` | 11.1.6 |
| `@astrojs/rss` | 4.0.19 |
| `@codemirror/*`, `@lezer/highlight` | 6.x, 1.2.5 — the editor's text area only; readers never load them |
| `mermaid` | 12.3.0 — editor only: draws diagrams in the author's browser (§4, Diagrams); readers never load it |
| `@excalidraw/excalidraw` (+ `react`, `react-dom`) | 0.18.1, 19.2.9 — only on `/draw-excalidraw`, the page a browser draws MCP's Excalidraw drawings on; readers never load it |
| `typescript` (dev) | 6.0.3 — `astro check` doesn't support TypeScript 7 yet; `infra/` uses 7.0.2 |

| Backend | Version | Role |
|---|---|---|
| `github.com/gin-gonic/gin` | v1.12.0 | HTTP router |
| `github.com/jackc/pgx/v5` | v5.11.0 | Postgres driver + pool |
| `github.com/golang-migrate/migrate/v4` | v4.20.1 | schema migrations |
| `github.com/aws/aws-sdk-go-v2` (+ `credentials`, `service/s3`) | v1.47.1, v1.20.6, v1.114.0 | R2 client (R2 speaks S3) |
| `github.com/modelcontextprotocol/go-sdk` | v1.8.0 | the MCP server and its bearer-token check |
| `github.com/chromedp/chromedp` (+ `cdproto`) | v0.24.0, v0.160.1 | browserd only: drives the Mac Mini's Chrome |
| `go.yaml.in/yaml/v3` | v3.0.5 | frontmatter (the maintained successor to `gopkg.in/yaml.v3`) |
| `github.com/yuin/goldmark` | v1.8.6 | markdown → HTML |
| `github.com/alecthomas/chroma/v2` | v2.27.0 | syntax highlighting |
| `golang.org/x/image` | v0.46.0 | draws OpenGraph cards (Newsreader SemiBold opsz 72, Inter and Geist Mono embedded from `internal/og/fonts`, all OFL), reads WebP sizes |
| `github.com/atombender/go-jsonschema` | v0.24.1 | a `tool` in `go.mod`: generates the resume's Go types (`pnpm gen:types`) |
| `github.com/air-verse/air` | v1.67.4 | **dev only** — live reload; installed with `go install`, not in `go.mod` |

### Dependencies — deliberately few

**Frontend:** the three Astro packages above. Everything else is loaded only on admin or
drawing pages: CodeMirror and mermaid by the editor, Excalidraw and React by `/draw-excalidraw`.
No UI library, no CSS framework — the design spec is small enough to hand-write, and Tailwind
would ship more config than CSS. `@astrojs/sitemap` was dropped: it only sees static routes, so
on a server-rendered site it would miss every post. `sitemap.xml` is a short endpoint instead
(`frontend/src/pages/sitemap.xml.ts`).

**Backend:** the list above. Two candidates were left out on purpose: `goldmark-highlighting`
(last released 2023, pins an old chroma — a short hook in `internal/render` uses chroma
directly) and `godotenv` (the `.env` loader in `internal/config` is about 50 lines).

No ORM. No dependency-injection framework. No logging library — `log/slog` is in the standard
library. No HTML sanitiser: goldmark does not render raw HTML unless you explicitly pass
`html.WithUnsafe()`, and we don't, so there is no injection surface to sanitise. (If raw HTML in
posts is ever wanted, that's the moment to add `bluemonday` — not before.) Two things do reach
the page past goldmark, and neither comes from a post's text: a video player's `<iframe>`, which
the renderer writes itself from an allowlist (§4, Videos), and a diagram's inline SVG, which a
browser draws and `render.CleanSVG` rebuilds from an allowlist before it's stored (§4,
Diagrams). If a page-wide Content-Security-Policy is ever added, it needs `frame-src` for
`watchclueso.com`, `www.youtube-nocookie.com` and `player.vimeo.com`.

## 2. Repository layout

```
anuragpradhan/
├── frontend/              Astro site
│   ├── design/            DESIGN.md, boat.dev notes, HTML mockups (the visual source of truth)
│   ├── src/pages/         reader pages (index, blog/[slug], series/, topics/, tags/ (redirects), about, resume, rss.xml,
│   │                      sitemap.xml, robots.txt, link-preview), login/logout, admin/, oauth/authorize,
│   │                      draw-diagrams, draw-excalidraw, assets/[...key] (local image relay), healthz
│   ├── src/layouts/       Base.astro (theme script, meta tags, header, footer)
│   ├── src/components/    page pieces; admin/ (the admin UI's shared pieces), resume/
│   ├── src/lib/           api.ts (typed fetch wrapper for the API), auth.ts, cache.ts, reader.ts, editor,
│   │                      curation and resume form code; resume.gen.ts is generated from schema/
│   ├── src/styles/        global.css (port of design/mockups/style.css), admin.css, code.css
│   └── scripts/           copy-excalidraw-fonts, gen-types, hash-password
├── backend/               one Go module, several entry points
│   ├── cmd/api/           the HTTP API, and the MCP server on its second port
│   ├── cmd/publish/       the publisher CLI
│   ├── cmd/browserd/      the browser service on the Mac Mini
│   ├── cmd/ogdefault/     draws frontend/src/assets/og-default.png
│   ├── cmd/chromacss/     writes the syntax-highlighting CSS
│   ├── internal/          api, publishing, editing, curation, store (pgx), storage (R2), render (goldmark),
│   │                      frontmatter, og (share cards), imagesize, purge (Cloudflare cache), config,
│   │                      browser + drawqueue + pdf (draw diagrams and print the resume in a browser),
│   │                      browserd, mcpserver + oauth + safefetch (the MCP server and its sign-in),
│   │                      resume (checks and publishes the resume; resume_gen.go is generated)
│   └── migrations/        0001_init.up.sql … 0008_curation.up.sql, embedded into the binary
├── schema/                JSON Schemas for types both sides share; the Go and TS types are generated
├── seed/                  made-up sample posts and curation for local development (MIT); pnpm seed
├── posts/                 the owner's markdown posts (all rights reserved, CONTENT-LICENSE.md)
├── infra/                 alchemy.run.ts and shared.run.ts — every cloud resource, as code;
│                          README is the runbook; mac-mini/ installs browserd and runs the post backup
├── docker-compose.yml     the whole stack offline: Postgres, S3Mock, and the real Dockerfiles
└── pnpm-workspace.yaml    frontend + infra share one lockfile; backend is a Go module
```

One git repository holds everything. A change that touches the API contract and the page that
consumes it lands in one commit.

The publisher is `cmd/publish` inside the backend module, not a separate top-level project. It
needs an R2 client and a Postgres connection — exactly what `internal/storage` and
`internal/store` already provide — so a second module would mean a second copy of both.

## 3. Data model

```mermaid
erDiagram
  posts {
    bigint id PK
    text slug UK
    text title
    text_array tags "tag slugs"
    text r2_key "body in R2"
    text og_key "share card in R2"
    text status "draft | published"
    timestamptz published_at
    int revision "optimistic lock"
    text edited_via "cli | web | mcp"
  }
  tags {
    text slug PK
    text label
    text description
  }
  series {
    bigint id PK
    text slug UK
    text title
    int position "homepage order"
    int revision
  }
  series_posts {
    bigint series_id PK, FK
    int position PK "part number"
    bigint post_id FK, UK "one series per post"
  }
  start_here {
    bigint post_id PK, FK
    int position UK
  }
  list_revisions {
    text name PK "tags | start_here"
    int revision
  }
  diagram_jobs {
    text slug PK "a post's slug"
    text state "queued | running | done | failed"
    int attempts
    timestamptz locked_until "lease"
    jsonb failures
  }
  resume_draft {
    int id PK "always 1"
    jsonb data
    int revision
    int published_revision
  }
  resume_versions {
    int version PK
    jsonb data
    text pdf_key
    text pdf_status
  }
  oauth_clients {
    text client_id PK
    text_array redirect_uris
  }
  oauth_secrets {
    bytea hash PK "SHA-256 only"
    text kind "code | access | refresh | upload"
    text family
    text client_id
  }

  series ||--o{ series_posts : "has parts"
  posts ||--o| series_posts : "is a part"
  posts ||--o| start_here : "is listed"
  tags |o..o{ posts : "by slug, no FK"
  posts ||..o| diagram_jobs : "by slug, no FK"
  oauth_clients |o..o{ oauth_secrets : "by client_id, no FK"
```

Solid lines are foreign keys (`ON DELETE CASCADE`); dotted ones are matched by value. The
`posts` table, as `0001`–`0004` leave it:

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
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status = 'draft' OR published_at IS NOT NULL),
    og_key       TEXT NOT NULL DEFAULT '',                -- 0002: the share card
    revision     INT  NOT NULL DEFAULT 1,                 -- 0003: counts saves
    edited_via   TEXT NOT NULL DEFAULT 'cli'              -- 0003: who saved last
                 CHECK (edited_via IN ('cli', 'web', 'mcp'))  -- 0004: mcp
);

CREATE INDEX posts_published_idx
    ON posts (published_at DESC)
    WHERE status = 'published';
```

The post *body* is never in Postgres — only the pointer to it.

`revision` is an optimistic lock. Every save sends the revision it loaded and the `UPDATE` matches
on it (`WHERE slug = $1 AND revision = $2`), so of two saves made from the same starting point
only the first lands; the second gets a conflict instead of silently overwriting it. Series, the
tag list and Start here use the same lock (`series.revision`, `list_revisions`).

The other migrations, each described where it's used:

| Migration | Adds | See |
|---|---|---|
| `0005_oauth` | `oauth_clients` (apps that registered themselves) and `oauth_secrets` (codes, access and refresh tokens, image upload links, stored only as SHA-256 hashes) | [MCP server](#mcp-server) |
| `0006_resume` | `resume_draft` and `resume_versions`, seeded with the resume as it was in code | [The resume](#the-resume) |
| `0007_diagram_jobs` | the queue of posts whose mermaid diagrams a browser still has to draw | §4, Diagrams |
| `0008_curation` | `tags`, `series`, `series_posts`, `start_here`, `list_revisions`. `posts.tags` stays an array of slugs. | [Curation](#curation) |

### The resume

Two tables hold the resume (`0006`): `resume_draft`, exactly one row with the working copy, and
`resume_versions`, every published version, never rewritten, each with its PDF's key and status.

Readers see the newest version. Saving changes only the draft; publishing copies it into a new
version (refused if nothing changed since the last one). Restoring an old version publishes it
again as the newest and makes it the draft, so history is only ever appended to. Publishing locks
the draft row, so two publishes can't take the same version number.

The resume is JSONB rather than columns because it is one document, always read and written
whole, whose shape will grow (new sections). Its shape is **`schema/resume.schema.json`**, the one
definition both sides share. `pnpm gen:types` (repository root) generates the Go types with
[go-jsonschema](https://github.com/omissis/go-jsonschema) and the TypeScript ones with
json-schema-to-typescript. The generated Go `UnmarshalJSON` checks what the schema says
(required fields, lengths, patterns, enums); `internal/resume.Parse` adds what go-jsonschema
can't express, such as each section being placed once. Every write goes through `Parse`, so the
database only holds resumes that fit. Both `go test` and `pnpm test` fail when a generated file
is stale. The schema avoids `oneOf`, `anyOf` and `const`, which go-jsonschema doesn't support.

**resume.pdf** is printed, not committed. Each publish (and restore) prints the new version in the
background: the printer loads `SITE_URL/resume?print=<version>.<hmac>`, the site checks the
HMAC (under `ADMIN_API_TOKEN`, which both sides hold) and renders exactly that version without
draft roles, and the PDF goes to the bucket as `resume/resume.<hash>.pdf`, its key, page count and
outcome written to the version's row. `/resume.pdf` relays the newest version that has one, so a
failed or slow print leaves the previous PDF serving; the editor shows the failure, or a PDF that
runs past one page, and can print again. The printer is one of the API's browsers (§4, The
browsers); on Cloudflare it's REST `/pdf?cacheTTL=0`, so a quick second publish isn't handed the
first one's PDF, and a 429 waits and resends, up to four sends in all (`internal/pdf`). The page
sets its own `@page` size. 30 seconds after startup the API prints the newest version if it has
never been printed, which is how version 1 got its PDF after `0006`. Until a first print succeeds,
`/resume.pdf` redirects to `public/resume-fallback.pdf`, the last PDF printed by hand. `?print=`
responses are never cached.

An education entry may name its school's `logo`: a file bundled under `frontend/public/logos/`,
which the schema's pattern (`^/logos/…\.(svg|png|webp)$`) holds to, so the page never loads a
third party's image. It shows beside the entry in the narrow screen column (40px) and in the PDF (32px, on the
light page as drawn, never the dark theme's white disc); an entry without one prints as a plain
block.

From 860px the page is the PDF's page itself: one A4 sheet, white in the print inks in either
theme, laid out by the very rules that lay out the print (one `print, screen and (min-width:
860px)` block in `global.css`), so its line breaks are the PDF's. Narrower, it's one reading
column.

Layout is data too: `layout.main` and `layout.side` are the PDF's two columns, `layout.screen` the
single column on a narrow screen, each a list of section keys. A new kind of section is a value in
`SectionKey`, a property, and a component in `frontend/src/components/resume/`. `schema_version`
is for changes that break stored resumes: `Parse` upgrades an older shape before checking it, so
old versions still open and the API only ever serves the current one. Version 2 made a bullet one
string with inline markdown; version 1 had `{lead, text}`, the lead shown bold.

### Why Postgres and not a document store

At this size any database works — this is not a performance decision. It's about which one
catches a mistake.

Every post has an identical shape, so there is no document-shaped variance for MongoDB's
flexibility to exploit; you'd take on the flexibility without ever using it. The concrete cost:
a publisher bug that writes `titel` instead of `title` silently inserts a new field in Mongo,
and is an immediate error against this schema. `slug TEXT UNIQUE` and the `status` CHECK
constraint are declared once, in a migration, version-controlled next to the code that depends
on them. Mongo can do both — unique indexes and JSON Schema validators are real features — but
they're configured imperatively and are easy to leave out. The one document-shaped thing, the
resume, is a JSONB column checked against a schema on every write.

The argument that *would* favour a document store — keep post bodies in the database instead of
object storage — isn't actually Mongo-specific: a Postgres `TEXT` column holds a blog post just
as happily. Bodies live in R2 because of how publishing should work, not because of a database
limitation.

Railway's managed Postgres is also first-class, where Mongo would be a community template.

### On the ORM question: there isn't one

`pgx` is a **driver**, not an ORM. Queries are hand-written SQL in `internal/store`, such as the
one definition of "on the site" (`store.go`), which compares dates on the author's wall clock
(§4, Dates and time zones):

```go
const visible = `status = 'published' AND published_at <= (now() AT TIME ZONE $1) AT TIME ZONE 'UTC'`
```

Each query is written once, next to the transaction it belongs to (curation changes, the queue's
claim, the resume's publish). An ORM would add a dependency, a mapping layer, and a class of
surprising generated SQL, in exchange for saving little. If hand-written SQL starts to chafe, the
right next step is **`sqlc`** (generates type-safe Go from `.sql` files — still not an ORM, no
runtime), not GORM.

### On migrations: a separate concern, and automatic

Migrations and data access are orthogonal — ORMs often bundle them, which is why they feel
coupled. `golang-migrate` is just the migration half, used here as a **Go library, not a CLI**:
`backend/migrations/migrations.go` embeds the `.sql` files, and the API runs them on boot
(`store.Migrate`).

- Migrations are **compiled into the binary** and run automatically when the API boots. No
  separate tool installed in production, no manual step on deploy, nothing to forget.
- `golang-migrate` takes a Postgres **advisory lock** before running, so two instances starting
  at once can't both migrate. Safe even if Railway overlaps deploys.
- A `schema_migrations` table tracks which versions have been applied; already-applied migrations
  are skipped, so startup is a no-op in the normal case.
- Files are plain SQL pairs — `0001_init.up.sql` / `0001_init.down.sql`. The `migrate` CLI
  (`brew install golang-migrate`) is optional and only useful locally for scaffolding a
  correctly-numbered pair and for `force`-ing a version if a migration ever fails halfway.

## 4. Content flow

```mermaid
flowchart TB
  subgraph writers["Three ways to write"]
    editor["Editor in the browser<br/>/admin on web"]
    mcp["MCP client<br/>tools on api :8090"]
    cli["Publisher CLI<br/>cmd/publish, on a laptop<br/>or the Mac Mini"]
  end

  editor -->|"X-Admin-Token<br/>/admin/api"| editing["internal/editing"]
  mcp --> editing
  editing --> save["publishing.Publisher.Save<br/>check tags, images, revision"]
  cli -->|"no API: own DB and R2 keys"| save

  save -->|"body, images, share card<br/>content-hashed keys"| r2[("R2")]
  save -->|"row, revision + 1"| pg[("Postgres")]

  editing -->|"live post"| purge["Cloudflare purge<br/>tag html"]
  cli -->|"production"| purge

  editor -.->|"draws missing diagrams itself<br/>(mermaid.js), PUT …/diagrams"| store["Store each drawing<br/>render.CleanSVG"]
  editing -.->|"MCP saves: queue"| jobs[("diagram_jobs")]
  cli -.->|queue| jobs
  jobs --> worker["drawqueue in api"]
  worker -->|"/draw-diagrams?token=…"| browsers["Browser: Mac Mini,<br/>else Cloudflare,<br/>else local Chrome"]
  browsers --> store
  store -->|"diagrams/slug/hash.json"| r2
  store -->|"live post"| purge
```

A post is written in one of three places, and all of them save through the same code,
`publishing.Publisher.Save`:

- **in the browser**, in the editor at `/admin` (§5, Admin). The site calls the API's admin
  routes server-side.
- **through MCP** (§5, MCP server), from Claude. The MCP server runs inside `api`.
- **as a file**, with the publisher CLI. It doesn't go through the API at all: it reads its own
  credentials (`backend/.env.r2.production` for production) and writes to Postgres and R2 itself.

The editor and MCP share `internal/editing` on top of that, which also purges the edge for a
live post and queues or drops diagram jobs. The CLI purges after a production publish itself.

The stored copy (R2 and Postgres) is the source of truth, since most posts are written in the
browser or through MCP. Git is the backup (§8, Backups).

### Posts as files

Posts are markdown files with YAML frontmatter:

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

Publishing is one command; `--env` picks which env files it reads, and those files override the
shell, so a `DATABASE_URL` left exported can't send a production publish to the wrong database
(`cmd/publish/main.go`, `envFiles`):

```bash
publish --env local      posts/x.md   # reads no files: docker-compose's stack only; refuses anything not on this machine
publish --env staging    posts/x.md   # the default: backend/.env, then backend/.env.r2 (the owner's staging bucket) over it
publish --env production posts/x.md   # backend/.env.r2.production: Railway's Postgres and the production bucket
```

The CLI parses frontmatter, uploads any referenced local images to `images/<slug>/`, puts the body
at `posts/<slug>/<hash>.md` in the target bucket, and saves the row by `slug`. Every file is
parsed and validated before the first write, so one bad file can't leave a half-published batch.

### Bodies are versioned by content

Each save writes the body to a key of its own, named by a hash of its content, and only then
points the row at it. The row is the switch: a save that loses a revision conflict leaves an
unreferenced object behind, never a live post paired with someone else's body. It also means every
earlier version of a post is still in the bucket under `posts/<slug>/`. Posts first published
before this keep their old `posts/<slug>.md` key until their next save.

### Files and the browser, together

The CLI overwrites a post it last saved itself without asking: the file is the source. A post last
saved in the browser or through MCP is only overwritten by a file that was pulled after that save,
which `--pull` marks with `revision:` in the frontmatter. Otherwise the CLI refuses and says to pull
first (or pass `--force`).

`--pull` writes `posts/<slug>.md` and the post's images into `posts/images/`, turning
`diagram.3f2a9c1d.png?w=…&h=…` back into `./images/diagram.png`. Republishing the pulled file then
hashes to the same keys, so nothing is uploaded twice. If `posts/images/diagram.png` already
belongs to another post, the pulled image keeps its hashed name instead.

`--pull-all` does the same for every post, drafts included, in slug order, and carries on past a
post that fails (exiting non-zero at the end). An unchanged post is written byte for byte the
same, so a rerun leaves git with nothing to commit. Neither replaces a file that has changes git
doesn't have, unless given `--force`.

### Share cards

Every save also draws the post's 1200×630 share card (`internal/og`: title and footer, no
description; see `frontend/design/DESIGN.md` §6) and uploads it content-hashed beside the images,
as `og_key`. Changing the card's design doesn't touch posts already saved; `--redraw-cards`
redraws every post's card from its stored row, points `og_key` at it without bumping the
revision, and purges cached pages. Pages that aren't posts use `frontend/src/assets/og-default.png`,
drawn by `cmd/ogdefault` and imported, so its URL is hashed too.

### Dates and time zones

`published_at: 2026-10-06` is a date on **your** calendar. It's stored as midnight UTC, so it
displays as "Oct 6" to every reader, and the post goes live at midnight on Oct 6 in
`SITE_TIMEZONE` (default `Asia/Kolkata`). Comparing against UTC instead would hide every post
dated "today" until 05:30 IST. Covered by `internal/store` tests at UTC+14 and UTC−11.

### Images

An image referenced as `./images/diagram.png` is uploaded as
`images/<slug>/diagram.<8-hex content hash>.png`, and the stored markdown is rewritten to match.
Editing an image therefore changes its URL, so browser and CDN caches can't serve the old one.
An unchanged image keeps its URL across republishes. Images uploaded in the editor are named the
same way, from their filename (or `image-<timestamp>` when pasted), and the editor inserts the
same `name.hash.png?w=…&h=…` reference the CLI writes. A save checks that every image the body
refers to exists in the bucket.

Rendered posts link images under `ASSET_BASE`: `https://cdn.anuragpradhan.dev` in production,
`/assets` locally, where the site's `/assets/[...key]` route relays them from the API's
`GET /assets/*key` (browsers never call the API).

Only `images/` is public. The bucket's domain, `cdn.anuragpradhan.dev`, would serve every object
in it: post bodies (drafts and every earlier version), Excalidraw scenes, diagram drawings and
the resume PDF. A Cloudflare WAF custom rule (`CdnFirewall` in `infra/alchemy.run.ts`) blocks
every path on that host outside `/images/`. Nothing a reader loads needs more: pages link only
`ImageKey`s (share cards included), and the API reads everything else with the bucket's own keys.

### Headings

The renderer shifts every heading by the same amount, so a post's shallowest heading is an h2
(the page's h1 is the title; most posts are written with `###` only). The h2s and h3s get `#`
anchors, and the same render pass lists them, which `GET /api/posts/:slug` returns as
`headings` for the post page's Contents, beside `words` (counted as reading time counts them).

### Videos

A video is embedded with image syntax, and only that way:

```markdown
![What the video shows](https://youtu.be/dQw4w9WgXcQ "Optional caption")
```

If the source is a video on Clueso (`watchclueso.com/embed/<id>`), YouTube (`watch?v=`,
`youtu.be`, `shorts/`, `embed/`) or Vimeo (`vimeo.com/<id>`, `player.vimeo.com/video/<id>`), and
it stands alone in its paragraph, it renders as a player: an `<iframe>` in a `<figure>`, the alt
text as the frame's accessible title, the quoted title as its caption. YouTube plays from
`youtube-nocookie.com`, and Shorts get a tall frame. Bare and inline links to videos stay links.
A video image mid-sentence becomes a link to it, since a player can't sit inside a line of text,
and one inside a link keeps only its alt text. A malformed ID, an unsupported URL form or any
other host leaves the markdown as it would be without this (an image, or a link).

The providers are a table in `internal/render/embed.go`. Only the video ID comes from the post,
checked against the provider's pattern; the player URL and every attribute (`allow`,
`referrerpolicy`, lazy loading) are fixed there. Adding a provider is an entry and a test case.
Not yet supported: Clueso share-page links, unlisted Vimeo links (`vimeo.com/<id>/<hash>`), and
start times. The editor's preview swaps in only the blocks that changed, so a player doesn't
reload each time typing pauses.

### The browsers

Three jobs need a real browser loading one of the site's own pages: drawing mermaid diagrams for
saves made with no editor open, drawing Excalidraw drawings for MCP, and printing the resume.
The API picks its browser at startup (`printing` and `drawing` in `backend/cmd/api/main.go`):

1. **The Mac Mini's browserd**, when `BROWSER_URL` is set: a small Go service around one
   headless Chrome (`cmd/browserd`, `internal/browserd`), reached at `browser.anuragpradhan.dev`
   through a Cloudflare Tunnel behind Cloudflare Access. It takes two pages at once, and loads
   only this site: a proxy inside browserd refuses every other host, at the network. Set up and
   secured as [infra/MAC-MINI.md](infra/MAC-MINI.md) describes.
2. **Cloudflare Browser Rendering**, when `CF_ACCOUNT_ID` and `CF_BROWSER_TOKEN` are set: the
   fallback when browserd can't be reached or fails, and the only browser without one. A drawing
   that browserd refuses as busy, or that fails because of the page itself, isn't sent to
   Cloudflare: the queue waits and tries browserd again (`browser.ShouldFallBack`). A print isn't
   queued, so it falls back on any failure (`pdf.Remote`). REST
   `/content` and `/pdf`, with `cacheTTL=0`. The free plan takes about one page every ten seconds
   and 10 minutes of browser time a day, which all three jobs share.
3. **A local Chrome**, run headless from the command line (`--dump-dom`, `--print-to-pdf`;
   `CHROME_PATH` to choose one), in place of Cloudflare when
   its keys aren't set: how Develop draws diagrams after `pnpm seed`. The production-build
   containers (distroless) have none, so there nothing draws until the post is opened in the
   editor.

With none of these, the queue doesn't run and the resume isn't printed. And whatever the API
has, **the editor's own browser** draws a post's missing diagrams whenever it's opened or saved
in the editor, with the same code.

### Diagrams

**Mermaid** diagrams are fenced blocks. Text after `mermaid` on the fence line is the caption:

````markdown
```mermaid How a patch is applied
flowchart LR
  A[Editor] -->|patch| B{Valid?}
```
````

Readers download no diagram code. The official mermaid.js draws each diagram once for the light
theme and once for the dark. The API stores both drawings as `diagrams/<slug>/<hash>.json`, where
the hash is of the block's source plus `render.DiagramStyle`. When the post is rendered, each block
with a stored drawing becomes a `<figure class="diagram">` holding both drawings inline, and CSS
shows the one for the theme. They're inline, not `<img>`, so labels are set in the page's own
font, the one they were measured in. A block with no drawing stays a code block, so a page never
breaks for want of one.

- **In the editor.** After each save, and when a post is opened, the editor asks the API which
  blocks have no drawing (`POST /admin/api/posts/:slug/diagrams/missing`), then draws and stores
  those (`PUT …/diagrams`).
- **Saves with no editor open** (MCP, the CLI). The API sends a browser (§4, The browsers) to the
  site's `/draw-diagrams?token=<slug>.<expiry>.<hmac>` (`publishing.Drawing`). The site checks the
  token (an HMAC under `ADMIN_API_TOKEN`, good for five minutes), asks the API which of the post's
  blocks have no drawing, and draws them with the editor's own code. It leaves the results on
  `#diagrams-done` as base64 JSON; the API waits for that element, reads them, and stores each
  through the same check as the editor's. One page load per post, however many diagrams, and
  none when every diagram already has a drawing. The page is never cached.
- **The draw queue** (`internal/drawqueue`, table `diagram_jobs`). Cloudflare's free plan loads
  about one page every ten seconds, and several saves at once used to be refused. So a save
  queues its post, one row per post, and then draws it itself if the browser is free; if not, it
  answers at once that the diagrams are queued, and a worker in the API draws them. The queue is
  in Postgres, so it survives a deploy and holds with more than one API instance: jobs are
  claimed under an advisory lock, at most two running at once across instances with browserd
  (even while it's falling back to Cloudflare) and one with only Cloudflare, each on a lease that returns it if the instance dies. A browser that
  says it's busy or rate-limited (429) is left alone for as long as it asks, or ten seconds, and
  that try isn't counted. Any other failure is retried after 10 s, 30 s, 2 min and 5 min, then
  given up on, with the error kept. A post saved again while it draws keeps its place for the
  newer save. Diagrams that don't parse stay on the row with mermaid's error, until the post is
  next saved. Nothing here fails a save: the MCP tool's `warning` says what was queued or what
  didn't draw, `get_post` and `list_posts` carry a `diagrams` field while anything is undrawn,
  and the admin post list marks those posts. A save from the editor drops the post's job, since
  the editor draws from there. The CLI only queues: the API has the browser. Until a queued
  diagram is drawn, it shows as code.
- **Preview.** The preview draws any block that has no stored drawing yet in place. A diagram
  that doesn't parse shows mermaid's error above its code, there and in a toast after saving.
- **Checking drawings.** A drawing arrives from a browser and goes into the page past goldmark's
  raw-HTML guard, so `render.CleanSVG` parses it and writes it out again from what it parsed.
  That allows SVG elements from a fixed list, no event handlers, links only to `#fragments` (or
  the web, from an `<a>`), and CSS that can't fetch anything. Anything else refuses the whole
  drawing. It also rounds coordinates to three decimal places, which roughly halves a flowchart.
- **Caching.** A render missing a drawing isn't cached in the API's memory. Storing a drawing
  drops the post's cached HTML, and purges the edge if the post is live.
- **Restyling.** The colours are in `frontend/src/lib/diagram.ts`. After changing them, bump
  `DiagramStyle` in `backend/internal/render/diagram.go`: every diagram then counts as undrawn,
  and is redrawn when its post is next opened or saved in the editor, saved over MCP, or
  published with `cmd/publish` (to production it always republishes, so it queues). Nothing
  redraws on deploy, and until then every page shows its diagrams as code, so after deploying a
  bump, open each post with a diagram in the editor (or republish them with the CLI).
- **On a phone.** A drawing scales down to fit the column, but no narrower than 34rem (or its own
  width). A wider one scrolls in its frame, so its text stays readable.

**Excalidraw** drawings are images. Export an SVG from Excalidraw with *Embed scene* on: that one
file is both the picture and the source, since Excalidraw can open it again. A drawing is named
`name.excalidraw.svg`, as the Obsidian Excalidraw plugin names its exports. An upload with
Excalidraw's marker inside gets the `.excalidraw` part added whatever it was called. The renderer
gives these images `class="excalidraw"`, and on a dark page CSS applies the filter Excalidraw's own
dark mode uses, `invert(93%) hue-rotate(180deg)`. They stay `<img>`, so nothing in them can run.

**Full screen.** Both kinds open in a full-screen viewer with zoom and pan, added in the browser
by `frontend/src/lib/figure-viewer.ts` (its arithmetic in `zoom.ts`, tested). The stored HTML,
the feed and RSS don't change: the post page carries a few hundred bytes of loader that fetches
the viewer only when the post has a diagram or an image. Pictures get the same expand button as
drawings, except in a link, decorative (`alt=""`) or icon-sized. A Mermaid diagram's two drawings are
moved into the viewer and back rather than copied, since a copy would repeat the ids their
styles and arrowheads point at; the page's own CSS then picks the drawing for the theme, as it
does in the column. What readers see is in DESIGN.md §4, Figures.

**Excalidraw over MCP.** Claude can draw too: `draw_excalidraw` takes Excalidraw elements in its
"skeleton" format (shapes with labels, arrows that bind to shapes by id, frames) and makes the
drawing in one of the API's browsers. The API stores the elements under their hash and sends the
browser to the site's `/draw-excalidraw?token=<slug>.<name>.<hash>.<expiry>.<hmac>`; the page
reads them back (`GET /admin/api/posts/:slug/excalidraw/:name/:hash`), expands them with
Excalidraw's own library (`@excalidraw/excalidraw`, loaded on that page only), and exports an SVG
with the scene embedded and a PNG preview. Excalidraw's fonts are copied into
`public/excalidraw/` at build (`scripts/copy-excalidraw-fonts.mjs`), so the page fetches nothing
from elsewhere and the SVG carries them inline. The SVG becomes an ordinary
`name.excalidraw.<hash>.svg` image, as an upload would; the tool returns its markdown snippet and
the PNG, so Claude sees what it drew before putting it in the post. The elements and the image
they made are kept as the drawing's latest version (`get_excalidraw`), for redrawing under the
same name. Elements are checked first: known types only (no images or embeds), at most 500, ids
that arrows and frames refer to must exist, since Excalidraw skips what it doesn't understand
without a word.

### Publish semantics

**Incremental, never a sync.** R2 is a flat key–value store: `posts/foo/1a2b3c4d.md` is one key
that happens to contain slashes, not a file in a folder. A publish writes new keys for one post
plus one row. Posts you didn't name are untouched, and nothing is ever deleted implicitly. The
bucket ends up as:

```
posts/connection-pools/9f8e7d6c.md
posts/serving-markdown/1a2b3c4d.md
posts/serving-markdown/5e6f7a8b.md      ← an earlier version
images/serving-markdown/diagram.3f2a9c1d.png
images/serving-markdown/og.7c4d2e1f.png ← the share card
diagrams/serving-markdown/9c1e5a7b3d2f4e60.json   ← a mermaid diagram, drawn light and dark
scenes/serving-markdown/site-map.json              ← an Excalidraw drawing made over MCP: elements + image
scenes/serving-markdown/site-map.4b1e…c0.json      ← those elements, as the drawing page read them
resume/resume.<hash>.pdf
```

**Re-publishing is the same command**, and saving in the editor is the same operation, so there's
no separate "edit" path — fix a typo, run it again.

**Unpublishing** is `status: draft` in the frontmatter plus a republish, or **unpublish** in the
editor or over MCP. The listing query filters on `status = 'published'`, so the post disappears
from the site while the object stays in the bucket. There's no delete in the editor or over MCP;
hard deletion is a manual `aws s3 rm` plus a `DELETE` — rare enough not to automate.

**Slugs don't change.** The editor fixes a post's slug at its first save or first image. Changing
`slug` in a file makes the next publish *insert a new row*; the old row survives, so the old URL
keeps serving the old content. Treat a rename as unpublish-then-republish by hand — fine at this
volume.

**`publish ../posts/*.md`** — the shell glob — publishes everything, for seeding a fresh
environment. It's still N independent upserts, not a destructive sync: it never removes anything
from the bucket.

### The read path

R2 stores **raw markdown**, not rendered HTML. Rendering happens at read time in the API, so
changing the renderer, the syntax theme, or the HTML structure needs no republishing at all — just
a redeploy.

Read path: **Astro page → Go API → Postgres (metadata) + R2 (body) → goldmark → HTML**.

The API renders markdown to syntax-highlighted HTML server-side and caches the result in memory
keyed by `slug + updated_at` (`htmlCache` in `internal/api/api.go`), so a cold request hits R2 once
and every later one is a map lookup. Astro receives finished HTML and injects it — no markdown
parser reaches the browser. In production, Cloudflare's edge keeps the finished pages in front of
all of this, and a publish or an editor save purges them (§8, Caching).

## 5. API

The API (`backend/internal/api`) listens on 8080, reachable only on Railway's private network.
Its public routes are read-only:

| Endpoint | Returns |
|---|---|
| `GET /api/posts` | Published posts, newest first: slug, title, description, tags, dates, reading time, share card. No body. |
| `GET /api/posts/:slug` | The above plus `content_html`, its `headings: [{level, id, text}]` (h2 and h3, §4 Headings) and `words`, and `series: {slug, title, part, of, prev, next}` when it's in one. 404 if missing, draft, or future-dated. |
| `GET /api/home` | Start here (posts on the site, in order; not shown on the public site today) and the series that have any, with their counts. |
| `GET /api/series/:slug` | A series and its parts on the site, numbered from 1 without gaps. 404 if none is live. |
| `GET /api/tags`, `GET /api/tags/:slug` | Tags on the list that are on a post on the site, with labels, descriptions and counts; one tag adds its posts. |
| `GET /api/resume` | The newest published resume version, with roles marked `draft` left out. |
| `GET /api/resume.pdf` | The newest printed PDF, streamed from the bucket. 404 until the first print. |
| `GET /assets/*key` | An image from the bucket, for the site's local `/assets` relay. Production pages link the CDN instead. |
| `GET /healthz` | Liveness — checks DB connectivity. Used by Railway. |

### Admin

The editor writes through admin routes on the same API, which exist only when `ADMIN_API_TOKEN`
is set:

| Endpoint | Does |
|---|---|
| `GET /admin/api/posts` | Every post, drafts and scheduled ones too, with `status`, `revision`, `edited_via` |
| `GET /admin/api/posts/:slug` | One post with its `markdown`; `?html=1` adds `content_html` (for viewing drafts) |
| `PUT /admin/api/posts/:slug` | Save `{title, description, tags, status, published_at, markdown, revision}`. 409 on a stale revision or a taken slug, 422 with a readable message for anything invalid. Purges the edge. |
| `POST /admin/api/posts/:slug/images` | Upload one image (≤ 10 MB, must parse as PNG/JPEG/GIF/WebP/SVG); returns the reference to insert |
| `POST /admin/api/posts/:slug/diagrams/missing` | The mermaid blocks in `{markdown}` with no stored drawing, as `{missing: [source…]}` |
| `PUT /admin/api/posts/:slug/diagrams` | Store one diagram `{source, light, dark}` a browser drew. 422 if a drawing fails `render.CleanSVG`. Purges the edge if the post is live. |
| `GET /admin/api/posts/:slug/excalidraw/:name/:hash` | The elements of a drawing being made over MCP, for `/draw-excalidraw` |
| `POST /admin/api/preview` | Render `{slug, markdown}` exactly as the post page would; writes nothing |
| `POST /admin/api/oauth/authorize` | The MCP sign-in's checks and code, for the site's `/oauth/authorize` (§5, MCP server). 404 unless the MCP server is on. |
| `GET /admin/api/resume` | The resume draft, with `revision` and `published_revision` |
| `PUT /admin/api/resume` | Save `{resume, revision}` as the draft. 422 if it doesn't fit the schema, 409 on a stale revision. Readers see nothing yet. |
| `POST /admin/api/resume/publish` | Publish the draft `{revision}` as a new version; purges the edge. 409 if stale or unchanged. |
| `GET /admin/api/resume/versions` | Every published version, newest first, without content |
| `GET /admin/api/resume/versions/:n` | One version with content and draft roles; `latest` is the one readers see |
| `POST /admin/api/resume/versions/:n/restore` | Publish version `n` again as the newest, and make it the draft `{revision}` |
| `POST /admin/api/resume/versions/:n/pdf` | Print version `n` to PDF again, in the background (202) |

The curation routes (tags, series, Start here) are listed under [Curation](#curation).

Every request needs `X-Admin-Token`, compared in constant time; without it they answer 404, so
the routes don't advertise themselves. Only the site calls them, server-side. The token matters
even on a private network, because the Railway project is shared with other sites.

**Sign-in** lives in the site (`frontend/src/lib/auth.ts`). There is one account. Its password is
stored only as an scrypt hash (`ADMIN_PASSWORD_HASH`). A correct login sets `admin_session`, a
cookie holding an expiry and an HMAC of it under `SESSION_SECRET`: the site trusts the cookie
without storing sessions anywhere, and rotating the secret signs out every device. The cookie is
`HttpOnly` and `SameSite=Strict`, and `Secure` over https. Astro's origin check rejects cross-site
form posts. After 10 failed logins in 15 minutes, logins are refused until the oldest of them is 15 minutes old. This is
counted site-wide rather than per IP, because an IP read from a header can be forged whenever the
site isn't behind Cloudflare. Log out is a POST, because every link on the site is prefetched on
hover.

`/login` isn't linked anywhere. `/admin/*` answers 404 to anyone without a session. The admin bar,
draft labels, edit links and admin styles are rendered only for a session, so readers download
none of it. The editor's script is bundled only into the editor pages, and fetches its
CodeMirror chunk from there, and mermaid.js only when there's a diagram to draw. Without
JavaScript the editor is still a plain form that saves: the settings drawer and publish panel are
native popovers, and the text is a textarea. The admin UI is built from a few shared pieces,
styled once in `frontend/src/styles/admin.css` with their markup in
`frontend/src/components/admin/` (`Field`, `Notice`, `Panel`, `StatusTag`, and for the curation
pages `CurationNav` and `PostPicker`) and toasts in `frontend/src/lib/toast.ts`. What the editor
looks like to use is in the [README](./README.md#write-in-the-browser).

**The resume editor** is `/admin/resume`. Its form isn't written by hand, and isn't a form
library's either: `frontend/src/lib/resume-fields.ts` builds it from the schema, so a field or
section added to `schema/resume.schema.json` appears in the form with nothing else to change.
`frontend/src/lib/resume-form.ts` holds only how it looks, as data: labels, which fields share a
row, how a collapsed entry is titled. (A first version used `@json-editor/json-editor`; its
generated markup couldn't be made calm, and one text box per bolded phrase was the wrong way to
write a bullet.) Roles, projects and education are entries that collapse to a title and open to
edit; links and skills are one line each. Entries reorder by dragging or with arrow buttons. An
entry's bullets are one text box, a `- ` line each, with the inline markdown
`frontend/src/lib/inline.ts` renders: `**bold**`, `*italic*`, `[text](https://link)`. The form
checks itself against the schema (`validate` in `resume-form.ts`) and says what's wrong beside the
field. Edits save to the draft 1.5 s after the last change, once the form is valid; the preview
beside it is `/resume?draft=embed` (an admin-only view of the draft) reloaded after each save.
Publish and restore go through the same draft revision lock. Without JavaScript the page is the
draft's JSON in a textarea, and its buttons still save, publish and restore.

### MCP server

Claude can write and publish posts as the admin through an MCP server
(`backend/internal/mcpserver`, on the official Go SDK), from Claude Code, claude.ai or the Claude
apps. It is a thin layer over the same code as the editor: `internal/editing` saves for both, so a
post saved through either is stored, checked and purged identically, and `edited_via` says which.
How to connect is in the [README](./README.md#write-with-claude-mcp).

It runs inside `api`, on a **second port** (`MCP_PORT`, 8090) that is the service's only public
one, at `https://mcp.anuragpradhan.dev/mcp`. Port 8080, with the admin routes, stays private: the
MCP port serves only `/mcp`, the sign-in endpoints below and the image upload page
(`/upload/{token}`), and answers 404 to anything else. Claude calls it directly; nothing goes
through `web`. It's stateless streamable HTTP: every request stands alone, so a redeploy never
strands a client.

| Tool | Does |
|---|---|
| `list_posts`, `get_post` | Read posts, drafts included, with `revision` and the markdown |
| `save_post` | Create (revision 0, as a draft) or change a post; fields left out are kept. Keeps the status, so saving a live post updates the site at once |
| `edit_post` | Find-and-replace edits to the markdown, all or none |
| `publish_post`, `unpublish_post` | Change the status; publishing defaults the date to today in `SITE_TIMEZONE` |
| `add_image_from_url` | Copy an image from a public https URL (`internal/safefetch` refuses private addresses) |
| `request_image_upload`, `get_image_upload` | A one-time link (10 minutes) where the user uploads an image from their device, by browser or `curl -F file=@…` |
| `draw_excalidraw`, `get_excalidraw` | Make a drawing from Excalidraw elements: returns its markdown and a PNG of it (§4, Diagrams). Only when the API has a browser |
| `get_resume` | The resume draft with its revision and the live version number; with `version`, a published version |
| `update_resume` | Replace the draft with a whole resume; checked against the schema; readers see nothing yet |
| `publish_resume` | Publish the draft: purges the edge and prints `resume.pdf` |
| `list_resume_versions`, `restore_resume_version` | Every published version with its PDF's status; restoring publishes an old one again as the newest |
| `list_tags`, `save_tag`, `merge_tag`, `delete_tag`, `set_post_tags`, `list_series`, `get_series`, `save_series`, `delete_series`, `set_post_series`, `get_start_here`, `set_start_here` | Curation, one tool per admin route ([Curation](#curation)) |

The resume tools go through `internal/resume`, as `/admin/resume` does, so both check, lock,
publish and print identically, and `edited_via`/`published_via` record `mcp`.

There is no delete. Every change needs the revision last read, as in the editor.

Every tool that saves a post also sees to its new mermaid diagrams (§4, Diagrams): drawn before
answering if the browser is free, queued if not. The result's `warning` says which, with
mermaid's error for any that didn't parse. The server's instructions tell Claude the diagram
syntax, how to export Excalidraw drawings, a short guide to curation, and the rule that no
customer names, logos, data or screenshots of customer projects go in a post.

**Sign-in** is standard MCP authorization: OAuth 2.1 with PKCE (S256), the MCP server as the
resource server, discovery through `/.well-known/oauth-protected-resource/mcp` and
`/.well-known/oauth-authorization-server`, tokens at `/oauth/token` and dynamic registration at
`/oauth/register`. The authorization server is our own (`backend/internal/oauth`), split across
the two services:

1. A request to `/mcp` without a token gets a 401 pointing at the discovery documents.
2. Claude sends the browser to the site's `/oauth/authorize`
   (`frontend/src/pages/oauth/authorize.astro`). The site asks the API (privately, with
   `X-Admin-Token`) whether the app and its redirect are acceptable, then asks for the editor's
   username and password, through the same `login()` and lockout as `/login`. It always asks: an
   editor session isn't enough, and signing in here doesn't create one.
3. Once the password checks out, the API mints a one-time code (2 minutes), and the site sends
   the browser back to the app with it.
4. The app swaps the code for tokens at `mcp.anuragpradhan.dev/oauth/token`, proving with PKCE
   that it started the sign-in. Access tokens last an hour. Refresh tokens last 30 days and are
   replaced on every use. Replaying a used code or refresh token revokes everything issued from
   that sign-in.

Which apps may sign in is decided by **where a code may go**: Claude's own callback
(`https://claude.ai/api/mcp/auth_callback`, and the same on claude.com) or a loopback address on
the signing-in computer (Claude Code), any port. Apps identify themselves with a Client ID
Metadata Document (an https URL, fetched and checked), or by dynamic registration, which only
accepts those same redirects. A look-alike page that collected the password still couldn't get a
code sent anywhere else.

### Curation

Three things arrange posts for readers, beside the newest-first list:

- **Tags** come from a managed list (`tags`: slug, label, description). A post may only be given
  a tag on the list; one it already carries is accepted until it's retagged, so posts tagged
  before the list existed still save. While the list is empty nothing is enforced. The rule is
  `store.UnknownTags`, checked through `store.CheckTags` in `publishing.Publisher.Save`, so the
  editor, MCP and the publisher CLI all refuse an unknown tag the same way, naming the valid
  ones, before anything is uploaded.
- **Series** are ordered groups of posts (`series`, `series_posts`). A post is in at most one
  (a `UNIQUE` on the post); saving a series that takes a post from another is refused unless
  it's asked to move it.
- **Start here** is 1 to 6 posts for a new reader (4 or 5 read best). It is still curated
  and served by `/api/home`, but since the redesign (#15) no public page shows it.

`backend/internal/curation` is the one place they change, for the admin API and MCP alike, as
`internal/editing` is for saving posts: it holds the rules, checks revisions, and purges the edge
after every change. Each change is one transaction in `internal/store` (`curation.go`). Every list
has a revision, like a post: the tag list and Start here in `list_revisions`, each series on its
row. A change made from a stale revision is refused with a 409 rather than overwriting the other
tab's. Merging a tag, or retagging posts in bulk, saves each post it changes as a new revision, so
an editor open on one can't save the old tag back. Deleting a post (by hand) drops it from its
series and Start here.

Readers only ever see posts on the site: drafts and scheduled posts keep their place in a series
or Start here but are left out of every public answer, and a series is renumbered around them.

Readers meet them on the homepage (every post as a book on one shelf, with the same posts listed
under it, stood one of three ways: by topic at `/`, by series at `/?by=series`, or most recent first
at `/?by=recent`; `frontend/src/lib/shelf-views.ts`), on `/series`, `/series/<slug>`, `/topics` and `/topics/<slug>`, and on a post page (the
series chip and its menu above the title, the series pager and related posts at the end).
With no series, the homepage's Series view is the posts in no series alone. `/writings`
redirects to `/`. Readers never see the word "tag": topics were at `/tags` and `/tags/<slug>`,
which redirect permanently (301, query kept) to `/topics` and `/topics/<slug>`; a slug that is
no topic on the site gets its 404 at once, not a redirect to one. The API, admin, RSS categories
and `article:tag` keep the word. The Series view asks the API for each series' parts
(`GET /api/series/<slug>`, or the admin list with drafts for an admin); nothing on the API
changed for it. Related posts are worked out by the site (`frontend/src/lib/reader.ts`): the
three sharing the most tags, newest first among equals, leaving out the post's own series. The
feed carries each post's full HTML (`content:encoded`, with absolute links) and tag labels. How
all of it looks, including the wide homepage from 1180px, is in
[`frontend/design/DESIGN.md`](./frontend/design/DESIGN.md).

| Admin route (`/admin/api`) | Does |
|---|---|
| `GET /tags` | The list with post counts (all, and on the site), its `revision`, and `unlisted` tags posts still carry |
| `PUT /tags/:slug` | Add a tag, or change its label and description `{label, description, revision}` (the list's revision) |
| `POST /tags/:slug/merge` | Move every post to `{into, revision}`, then delete the tag. Returns each post's new revision |
| `DELETE /tags/:slug` | Delete `{revision}` a tag no post carries (422 otherwise) |
| `PUT /posts/tags` | Bulk retag `{changes: [{slug, revision, tags}]}`, all or none, one purge |
| `GET /series`, `GET /series/:slug` | Series in homepage order, with parts (drafts marked `status`, `live`) and `revision` |
| `PUT /series/:slug` | Create (`revision: 0`) or replace `{revision, title, description, position, posts: [slug], move}` |
| `DELETE /series/:slug` | Remove the grouping `{revision}`; the posts stay |
| `PUT /posts/:slug/series` | Put a post into `{series, part, revision}` (part left out: the end), move it, or `{series: null, revision}` to take it out. `revision` is the series changed: the one it goes into, or leaves |
| `GET /start-here`, `PUT /start-here` | The list and its revision; replace it `{revision, posts: [slug]}`, warning outside 4 to 5 |

All answer 409 (with the current `revision`) on a stale revision, 422 with a readable message for
a broken rule, and 404 for a missing tag, series or post. `GET /posts/:slug` adds the post's
`series` (with the series' revision, for the editor's drawer) and its `start_here` place.

**The admin pages** are where curation is done by hand: `/admin/tags`, `/admin/series` (and
`/admin/series/[slug]`) and `/admin/start-here`, reached from the admin bar's `curation`. Like
the rest of the admin, each is a plain form that posts to its own page, which calls the route
and redirects back with what happened, so all of it works without JavaScript; a small script
(`frontend/src/lib/curation-page.ts`) adds live counts to the tag grid, filters the post
pickers and puts focus back on the button pressed. The logic they share is in
`frontend/src/lib/curation.ts`, tested with `pnpm test`.

- **Tags:** the list (add; edit label and description; merge into another, after a
  confirmation that says how many posts move; delete one no post carries), then the tag grid:
  every post, drafts marked, against every tag, with tags carried from before the list as
  extra columns that can only be unticked. One save sends the posts whose ticks changed, each
  with the revision the page showed, as one bulk retag; a 409 or 422 is shown above the grid
  and the ticks are kept, over each post's latest version. Above it, what to look at: tags on
  fewer than 3 posts, posts with none, posts with more than 3.
- **Series:** in homepage order with up and down buttons (positions are renumbered 1, 2, 3…,
  saving each series whose number changed, so a refusal partway leaves the earlier moves
  made); a new series from a panel. One series: its parts with up, down and remove; a picker
  of posts in no series (those in another are listed, greyed out, with where they are); title
  and description; delete after a confirmation. Every change saves the whole series.
- **Start here:** the list in order (the homepage no longer shows it), with up, down and remove, and a picker.
  These pages keep it to 5 posts; the API allows 6.
- **The editor's settings drawer:** tags are chips from the list, with the post's unlisted ones
  shown dashed until unticked (a text box while the list is empty); a series select and part
  number, saved at once on their own through `/admin/post-series/[slug]` against the series'
  revision, not the post's; and whether the post is in Start here.

**Webapp first, MCP in the same change.** Every curation route has an MCP tool calling the same
service. A new curation feature lands in the admin API with its tests first, and its MCP tool in
the same change, never later.

## 6. Environments

```mermaid
flowchart LR
  subgraph dev["Local: Develop"]
    direction TB
    devweb["astro dev :4321"] --> devapi["air: cmd/api :8080, MCP :8090"]
    devapi --> devdb[("docker: Postgres :5433")]
    devapi --> devs3[("docker: S3Mock :9090")]
    devapi -.->|draws diagrams| chrome["local Chrome"]
  end

  subgraph build["Local: production build"]
    direction TB
    cweb["web container :4321"] --> capi["api container :8080, MCP :8090"]
    capi --> cdb[("db: Postgres :5433")]
    capi --> cs3[("r2: S3Mock :9090")]
  end

  subgraph staging["Owner only: staging bucket"]
    direction TB
    sapi["local API or publisher<br/>with backend/.env.r2"] --> sdb[("docker: Postgres :5433")]
    sapi --> sr2[("R2 anuragpradhan-dev-staging")]
  end

  subgraph prod["Production"]
    direction TB
    pweb["Railway web"] --> papi["Railway api"]
    papi --> ppg[("Railway Postgres")]
    papi --> pr2[("R2 anuragpradhan-dev-production")]
    papi -.-> pbr["Mac Mini browserd,<br/>Cloudflare Browser Rendering"]
    papi -.-> ppurge["Cloudflare purge"]
  end

  seed["pnpm seed<br/>publish --env local"] --> devdb
  seed --> build
  laptop["publisher on a laptop<br/>--env production"] --> ppg
  laptop --> pr2
```

There are three places the code runs: on a laptop, offline (two routes); on a laptop against the
owner's staging bucket; and in production. There is no deployed staging stack: the staging bucket
exists so that experimenting with real R2 uploads never touches production content, and its
database is still the local one.

- **Develop** ([README](./README.md#run-it-locally), [CONTRIBUTING](./CONTRIBUTING.md#getting-it-running)):
  Postgres and S3Mock in Docker, the API (under Air) and Astro's dev server on the machine, both
  reloading on save. A local Chrome, if there is one, draws diagrams for saves made with no
  editor open, and prints the resume.
- **Production build**: `docker compose up --build` runs the real Dockerfiles for `web` and `api`
  beside the same Postgres and S3Mock. It has no browser (the API image is distroless and has no
  Cloudflare keys), so diagrams are drawn only by the editor.
- **Staging bucket**: `pnpm infra:deploy:staging` (the owner's Cloudflare login) writes
  `backend/.env.r2`; with the `R2_*` lines removed from `backend/.env`, the local API reads the
  staging bucket, and so does `publish --env staging`.
- **Production**: declared in `infra/`, deployed by the owner (§8).

Every value in the production column is set by `infra/alchemy.run.ts`; none is typed into a
dashboard. Staging and production differ **only by environment variables** — there is no code
branching and no build flag.

| Variable | Local | Production |
|---|---|---|
| `DATABASE_URL` | docker-compose's Postgres, `localhost:5433` | this site's role on the shared Postgres: private network for `api`, public TCP proxy (`sslmode=require`) for the publisher |
| `R2_BUCKET` | `blog` in S3Mock; `anuragpradhan-dev-staging` for the owner's staging bucket | `anuragpradhan-dev-production` |
| `R2_ENDPOINT`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY` | S3Mock at `http://localhost:9090`, any key (`backend/.env.example`); or the staging read-write key in `backend/.env.r2` | `api`: a read-write key for this bucket only (the editor and MCP save through it). Publisher: its own read-write key in `backend/.env.r2.production` |
| `API_URL` (frontend) | `http://localhost:8080` (`http://api:8080` in compose) | `http://<api dnsName>:8080`, wired from the `api` service output |
| `SITE_URL` (frontend, api) | `http://localhost:4321`: the sign-in page, links to posts, the page the browsers load | `https://anuragpradhan.dev` |
| `CF_BEACON_TOKEN` (frontend) | unset | Web Analytics site token, added in the Cloudflare dashboard and passed in through `infra/.env` |
| `SITE_TIMEZONE` (api) | `Asia/Kolkata` (the default) | `Asia/Kolkata` |
| `ASSET_BASE` (api) | `/assets` (the default: the site relays images via the API) | `https://cdn.anuragpradhan.dev` |
| `CF_ZONE_ID`, `CF_PURGE_TOKEN` (publisher, api) | unset: nothing local is purged | the zone and a key that can only purge its cache, in `backend/.env.r2.production` and on `api` |
| `BROWSER_URL`, `BROWSER_TOKEN`, `CF_ACCESS_CLIENT_ID`, `CF_ACCESS_CLIENT_SECRET` (api) | unset; or a browserd you run yourself, e.g. `http://127.0.0.1:9223` | `https://browser.anuragpradhan.dev` and its tokens, set by the deploy when `BROWSER_TUNNEL=on` in `infra/.env` ([infra/MAC-MINI.md](infra/MAC-MINI.md)) |
| `CF_ACCOUNT_ID`, `CF_BROWSER_TOKEN` (api) | unset: a local Chrome draws and prints instead (`CHROME_PATH` to choose one), or nothing does | a key that can only use Browser Rendering, on `api` |
| `ADMIN_API_TOKEN` (api, frontend) | the local token in the `.env.example` files; unset turns the editor off | generated by Alchemy, kept in state |
| `ADMIN_USERNAME`, `ADMIN_PASSWORD_HASH` (frontend) | `admin` / `local-admin-password` in `frontend/.env.example` and docker-compose, or your own | from `infra/.env`; the hash from `pnpm --filter anuragpradhan-web admin:hash-password`. Unset turns the editor off |
| `SESSION_SECRET` (frontend) | any 32+ characters | generated by Alchemy, kept in state |
| `MCP_PORT` (api) | `8090`, or unset to turn the MCP server off | `8090`, whenever the editor is on. Needs `ADMIN_API_TOKEN`, `MCP_URL` and `SITE_URL` |
| `MCP_URL` (api) | `http://localhost:8090` | `https://mcp.anuragpradhan.dev` |

The deploy also writes `R2_ACCOUNT_ID` to `api` and the env files; nothing reads it (the endpoint
carries the account).

Frontend variables are declared with `astro:env` as server secrets, so they're **read when the
server starts** rather than baked in at build time. That matters on Railway, where they only exist
at runtime.

The API reads `backend/.env`, then `backend/.env.r2` if it exists, and a variable already set
wins, so `.env` beats `.env.r2` and Railway's variables beat both (`config.LoadEnvFiles`). The
publisher is the opposite: its `--env` files override the shell, and later files override earlier
ones (§4, Posts as files). Astro fetches the API server-side, so no CORS configuration is needed.

## 7. Local development

The commands are in the [README](./README.md#run-it-locally) and explained, with ports and how to
move them, in [CONTRIBUTING](./CONTRIBUTING.md). Both routes run offline, against docker-compose's
Postgres and [S3Mock](https://github.com/adobe/S3Mock) standing in for R2, with every local-only
value in `docker-compose.yml` and the `.env.example` files. Nothing local can reach the live site.

**Seed data.** `seed/` holds sample posts (MIT, unlike `posts/`) and the tags, series and Start
here that go with them ([`seed/README.md`](./seed/README.md)). `pnpm seed` (`seed/seed.mjs`)
publishes the posts with `go run ./cmd/publish --env local`, which reads no env files and refuses
a database or bucket that isn't on this machine, and skips a post already stored as its file has
it; then it applies the curation through the local admin API, reading each list's revision just
before changing it. A second run changes nothing.

**Live reload with Air.** `air` for the Go side, so both halves of the stack reload on save;
Astro's dev server already does HMR. Its config is `backend/.air.toml`: it rebuilds `cmd/api` on
`.go` and `.sql` changes (so editing a migration reruns it), and ignores tests. The module moved
from `cosmtrek/air` to **`air-verse/air`** — most tutorials are still out of date. Air is a
development tool only: installed with `go install`, it never enters a Dockerfile or `go.mod`. The
publisher doesn't need it — it's a one-shot command, so `go run ./cmd/publish` is right.

## 8. Production

Declared in `infra/shared.run.ts` (`pnpm infra:deploy:shared`) and `infra/alchemy.run.ts`
(`pnpm infra:deploy:prod`). Alchemy's state lives in Cloudflare, not on a laptop. The runbook,
including the one-time manual steps, is [`infra/README.md`](./infra/README.md);
[`infra/HOW-THE-DOMAIN-WORKS.md`](./infra/HOW-THE-DOMAIN-WORKS.md) explains the DNS and the proxy
from first principles.

### Railway

One Railway project, `apps`, shared by every site: the shared stack owns it and Postgres (both
retained if the stack is destroyed), and this site's stack adds two services, named
`anuragpradhan-web` and `anuragpradhan-api` because service names are unique per project (`web`
and `api` here):

1. **`web`** — `frontend/Dockerfile`, built from the **repo root** (the pnpm lockfile lives
   there; `frontend/Dockerfile.dockerignore` keeps the upload small). At build time only,
   `vite.ssr.noExternal` bundles every server dependency into `dist/`, so the runtime image is
   `node:24-alpine` plus `dist/` — no `node_modules`. Custom domain `anuragpradhan.dev`. Must bind
   `HOST=::` and honour Railway's injected `PORT`; health check `/healthz`.
2. **`api`** — `backend/Dockerfile`. Multi-stage: `golang:1.27-alpine` builds a static binary, the
   final stage is `gcr.io/distroless/static-debian12:nonroot`. Port 8080 is not publicly exposed;
   `web` reaches it over the private network at the service's internal DNS name. Its second
   port, 8090, is the MCP server, public only through the custom domain `mcp.anuragpradhan.dev`,
   whose target port is 8090. The service has no generated `*.up.railway.app` domain. Must listen
   on `[::]` — Railway private networking resolves to IPv6, and a server bound to `0.0.0.0` would
   be unreachable.
3. **Postgres 18**, owned by the shared stack so future projects can use the same server:
   Railway's `postgres-ssl:18` image. This site gets its own database and login role
   (`anuragpradhan_dev`), created by the site stack at deploy time
   ([`infra/postgres-database.ts`](./infra/postgres-database.ts)); the role can't connect to other
   projects' databases. `api` connects over the private network (`postgres.railway.internal`). A
   public TCP proxy (`sslmode=require`) exists only for the deploy that creates the database and
   for the publisher.

Alchemy uploads `backend/` and the repo root, and Railway builds each Dockerfile, so **a deploy is
`pnpm infra:deploy:prod`, not a `git push`**, and only the owner can run it. Railway terminates
TLS, so there is no reverse proxy in the stack. `docker-compose.yml` mirrors `web`, `api` and
Postgres (plus S3Mock for R2) for local testing only — it is not the deployment mechanism.

### Cloudflare

All in the `anuragpradhan.dev` zone, from `infra/alchemy.run.ts`:

- **R2**: the bucket `anuragpradhan-dev-production` with the custom domain `cdn.anuragpradhan.dev`,
  where a WAF custom rule (`CdnFirewall`) refuses everything outside `/images/` (§4, Images).
  Every R2 key is an API token scoped to one bucket, turned into S3 credentials.
- **DNS**: the apex CNAME to Railway, proxied when `APEX_PROXIED` is on in `infra/.env`, which is
  what turns edge caching on; `mcp` as a DNS-only CNAME to Railway (Claude calls from
  Anthropic's servers, and the sign-in page it needs is rate-limited on the apex); `browser` to
  the Mac Mini's tunnel, behind Cloudflare Access, when `BROWSER_TUNNEL=on`.
- **Caching**: SSL mode Full, the cache rules below, and Smart Tiered Cache, so a miss in one city
  asks one upper-tier location before Railway.
- **A rate limit**: 50 requests per 10 s per IP on `/login`, `/admin` and the MCP sign-in page
  under `/oauth`.
- **Narrow API tokens** for the purge key (`Cache Purge` on this zone only) and the browser key
  (`Browser Rendering Write`).

### Caching

Three layers, none of which needs a rebuild when a post changes.

| Layer | What | How long | Cleared by |
|---|---|---|---|
| Browser | pages; RSS and sitemap; link previews | 60 s; 10 min; 1 day | expiry only |
| Cloudflare edge | pages, RSS, sitemap (tag `html`); link previews (tag `preview`) | 1 h, then served stale for up to 10 min while it refreshes; previews 1 day | tag `html`: a publish, an editor or MCP save of a live post (not draft to draft), a stored diagram, a curation or resume change, and `pnpm infra:deploy:prod` |
| `api` memory | rendered post HTML (not while a diagram is undrawn) | until `updated_at` changes | republishing, saving, or storing a diagram |

Hashed files are never purged, since a changed file gets a new URL. `/_astro/*` is served
`immutable` for a year (by `@astrojs/node`), as are images through the local `/assets` relay. In
production, post images come straight from R2's domain, uploaded with no `Cache-Control`
(`storage.Put`), so their caching is Cloudflare's default for that host.

Caching is **opt-in**. A route opts in with `cacheAtEdge()` (`frontend/src/lib/cache.ts`), which
sets `Cache-Control` for browsers, `Cloudflare-CDN-Cache-Control` for the edge, and `Cache-Tag`.
`frontend/src/middleware.ts` marks every other response, and every 5xx, `no-store`, and the
Cloudflare cache rule bypasses the cache for any response without cache headers, so forgetting to
opt in costs a round trip, never a stale or shared page. See
[`infra/README.md`](./infra/README.md#edge-caching).

**A deploy purges twice.** `pnpm infra:deploy:prod` runs `infra/purge-after-deploy.sh` once Alchemy
returns: pages cached before the deploy link the old build's CSS and JS, which the new build no
longer serves. It purges as soon as Railway reports the new deployment live, then again 30 s
later, for pages the old instance cached again while it shut down.

**Admin pages are never cached**, by two independent guards. Cloudflare's cache rules skip the
cache for any request carrying the `admin_session` cookie. And the site's middleware marks every
response to a signed-in admin `private, no-store` and removes the edge headers, even on routes
that opted in. So an admin sees drafts and edit controls fresh, from the origin, and those pages
can't land in a cache that serves readers. Login lands on `/admin`, which is never cached; another
page the browser fetched in the last minute may show its public copy until that expires (not
`Clear-Site-Data`, which can stall Chrome's redirect while it empties the cache). The MCP sign-in
page under `/oauth` is never cached either.

A post dated in the future goes live at midnight `SITE_TIMEZONE` with no publish to purge the
edge, so it can take up to the edge TTL (an hour) to appear on `/`, in the feed and the sitemap.

### The Mac Mini

A Mac Mini at home runs two things for production, both described in
[`infra/MAC-MINI.md`](./infra/MAC-MINI.md):

- **browserd and its tunnel** (§4, The browsers), as launchd daemons that start at boot. No port
  is open on the router: the tunnel is a connection the Mac Mini makes out to Cloudflare. A
  request has to pass Cloudflare Access's service token and browserd's own token, and even then
  browserd loads only `https://anuragpradhan.dev`. If the Mac Mini is off, the API falls back to
  Cloudflare Browser Rendering.
- **The weekly post backup** (below).

### Backups

Postgres: enable Railway's backups. Post bodies and their earlier versions live in R2.

Every post's current version, frontmatter (title, dates, tags, status) and images is committed
weekly to the `backup/posts` branch of the **private** repo `4nur4g/anuragpradhan.dev-posts`, by
`infra/mac-mini/backup-posts.sh` (`pnpm posts:backup`), run by a scheduler on the Mac Mini that
lives outside this repo. It runs
`publish --env production --pull-all` in a clone of its own, never in a working checkout. Drafts
must never reach this public repo, so that clone has two remotes: the public repo, fetched for
`main` only and never pushed to, and the private one, fetched and pushed for `backup/posts` only;
it merges `main` in so the backup keeps the current code, and checks right before pushing that it
pushes to the private repo. It says nothing when no post changed, one line when it pushed, and
`Post backup FAILED: <step>` when something broke. A post edited since the last run has its newest
title, dates and tags only in the database. Restoring is an ordinary publish of the files on that
branch ([README](./README.md#write-in-the-browser), "Backing up posts to git").

## 9. Deliberate non-goals

No user accounts beyond the one admin login. No comments. No search — at this post count, the
homepage still lists every title, and tags and series group them; Cmd+F there is sufficient. No
client-side state or SPA framework — navigation is smooth via `<ClientRouter />`, but every URL is
still a server-rendered page. No analytics beyond Cloudflare's cookieless beacon. (A post that
embeds a video does load that provider's player, and whatever it measures, once the player nears
the viewport; YouTube's no-cookie domain holds off cookies until play.) No CI: the checks in
[CONTRIBUTING](./CONTRIBUTING.md#checks) are the gate, and deploys are run by hand. Each of these
is easy to add later and none of them earns its complexity today.

## 10. How it got here

This file began as the contract for building the site, before any of it existed, and was kept up
to date as each part landed. The order it was built in still explains some of its shape:

1. The design: mockups and `DESIGN.md`, then the CSS ported into Astro.
2. The core: Postgres schema, the Go API and its renderer, Astro wired to it, the publisher CLI,
   Dockerfiles, then RSS, sitemap, robots, share cards and the analytics beacon.
3. Production on Railway and Cloudflare, declared in Alchemy.
4. The browser editor (`/login`, `/admin`), then the MCP server, which made the stored copy the
   source of truth and git a backup.
5. The resume moved into the database, printed to PDF by a browser.
6. Mermaid and Excalidraw diagrams, the draw queue, and the Mac Mini's browser in front of
   Cloudflare's.
7. The weekly post backup to git, and curation: tags, series and Start here.
8. The drafting-sheet redesign, then open source: MIT code with the writing reserved, an offline
   local stack with seed data, and the post backup moved to a private repo.

All of it is deployed and running. New work follows the same rule as before: when behaviour
changes, the section here that describes it changes in the same PR.
