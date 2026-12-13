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
| `mermaid` | 12.3.0 — editor only: draws diagrams in the author's browser (§4, Diagrams); readers never load it |
| `@excalidraw/excalidraw` (+ `react`, `react-dom`) | 0.18.1, 19.2.9 — only on `/draw-excalidraw`, the page the API's browser draws MCP's Excalidraw drawings on; readers never load it |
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
| `golang.org/x/image` | v0.46.0 | publisher only — draws OpenGraph cards (Newsreader SemiBold opsz 72, Inter and Geist Mono embedded from `internal/og/fonts`, all OFL), reads WebP sizes |
| `github.com/air-verse/air` | v1.67.4 | **dev only** — live reload |

### Dependencies — deliberately few

**Frontend:** the three Astro packages above, and `mermaid`, which only the editor loads. No UI library, no CSS framework — the design spec is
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
posts is ever wanted, that's the moment to add `bluemonday` — not before.) The one `<iframe>` the
renderer emits, a video player, is written by the renderer itself from an allowlist (§4, Videos),
not passed through from a post. The other is a diagram's inline SVG, which is drawn in the
author's browser (or a browser the API sends) and rebuilt by `render.CleanSVG` from an allowlist before it's stored (§4,
Diagrams). If a page-wide Content-Security-Policy is ever added, it needs
`frame-src` for `watchclueso.com`, `www.youtube-nocookie.com` and `player.vimeo.com`.

## 2. Repository layout

```
anuragpradhan/
├── frontend/          Astro site
│   ├── design/        DESIGN.md, boat.dev notes, HTML mockups (the visual source of truth)
│   ├── src/pages/     index.astro, blog/[slug].astro, series/, tags/, rss.xml.ts
│   ├── src/layouts/   Base.astro (theme script, meta tags, header, footer)
│   ├── src/lib/api.ts typed fetch wrapper for the Go API
│   ├── src/lib/resume.gen.ts  generated from schema/ (pnpm gen:types)
│   └── src/styles/    global.css  ← port of design/mockups/style.css
├── backend/           one Go module, two entry points
│   ├── cmd/api/       main.go — the HTTP API
│   ├── cmd/publish/   main.go — the publisher CLI
│   ├── internal/      api, publishing, editing, curation, store (pgx), storage (R2), render (goldmark), frontmatter,
│   │                  browser + drawqueue (draw diagrams for saves made with no editor open),
│   │                  browserd (cmd/browserd: the browser service on the Mac Mini),
│   │                  mcpserver + oauth + safefetch (the MCP server and its sign-in),
│   │                  resume (checks and publishes the resume; resume_gen.go is generated)
│   └── migrations/    0001_init.up.sql, …
├── schema/            JSON Schemas for types both sides share; the Go and TS types are generated
├── posts/             markdown files; every post is backed up to a private repo (§4)
├── infra/             alchemy.run.ts — every cloud resource, as code; README is the runbook;
│                      mac-mini/ installs browserd and runs the weekly post backup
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
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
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

`0005` adds the MCP server's sign-in state: `oauth_secrets` (codes, access and refresh tokens,
image upload links, stored only as SHA-256 hashes) and `oauth_clients` (apps that registered
themselves). See [MCP server](#mcp-server).

`0007` adds `diagram_jobs`, the queue of posts whose mermaid diagrams a browser still has to
draw: one row per post, with its state, tries, lease and what didn't draw (§4, Diagrams).

`0008` adds curation: `tags` (the managed tag list), `series` and `series_posts` (ordered groups
of posts, one series per post), `start_here` (the homepage's reading list) and `list_revisions`
(the revisions of the lists that aren't rows of their own). `posts.tags` stays an array of slugs.
See [Curation](#curation).

`revision` is an optimistic lock. Every save sends the revision it loaded and the `UPDATE` matches
on it (`WHERE slug = $1 AND revision = $2`), so of two saves made from the same starting point
only the first lands; the second gets a conflict instead of silently overwriting it.

### The resume

`0006` moves the resume out of the frontend's code and into two tables:

```sql
CREATE TABLE resume_draft (            -- exactly one row
    data               JSONB NOT NULL,
    revision           INT,            -- optimistic lock, as posts.revision
    published_revision INT,            -- revision > published_revision: unpublished changes
    updated_at, edited_via             -- 'seed' | 'web' | 'mcp'
);
CREATE TABLE resume_versions (         -- every published version, never rewritten
    version          INT PRIMARY KEY,  -- 1, 2, 3, …
    data             JSONB NOT NULL,
    published_at, published_via,
    pdf_key, pdf_status, pdf_error, pdf_pages, pdf_generated_at  -- this version's PDF
);
```

Readers see the newest version. Saving changes only the draft; publishing copies it into a new
version (refused if nothing changed since the last one). Restoring an old version publishes it
again as the newest and makes it the draft, so history is only ever appended to. Publishing locks
the draft row, so two publishes can't take the same version number. The migration seeds both
tables with the resume as it was in `resume.ts`.

The resume is JSONB rather than columns because it is one document, always read and written
whole, whose shape will grow (new sections). Its shape is **`schema/resume.schema.json`**, the one
definition both sides share. `pnpm gen:types` (repository root) generates the Go types with
[go-jsonschema](https://github.com/omissis/go-jsonschema) (a `tool` in `go.mod`) and the
TypeScript ones with json-schema-to-typescript. The generated Go `UnmarshalJSON` checks what the
schema says (required fields, lengths, patterns, enums); `internal/resume.Parse` adds what
go-jsonschema can't express, such as each section being placed once. Every write goes through
`Parse`, so the database only holds resumes that fit. Both `go test` and `pnpm test` fail when a
generated file is stale. The schema avoids `oneOf`, `anyOf` and `const`, which go-jsonschema
doesn't support.

**resume.pdf** is printed, not committed. Each publish (and restore) prints the new version in the
background: the printer loads `SITE_URL/resume?print=<version>.<hmac>`, the site checks the
HMAC (under `ADMIN_API_TOKEN`, which both sides hold) and renders exactly that version without
draft roles, and the PDF goes to the bucket as `resume/resume.<hash>.pdf`, its key, page count and
outcome written to the version's row. `/resume.pdf` relays the newest version that has one, so a
failed or slow print leaves the previous PDF serving; the editor shows the failure, or a PDF that
runs past one page, and can print again. In production the printer is
[Cloudflare Browser Rendering](https://developers.cloudflare.com/browser-rendering/) (REST
`/pdf?cacheTTL=0`, so a quick second publish isn't handed the first one's PDF, the page's own
`@page` size); locally it's a headless Chrome. With the Mac Mini's browser set up, it prints
there first and falls back to Cloudflare. A print takes seconds, inside the free plan's
10 minutes a day, which diagrams drawn for MCP saves share, along with its rate limit: a print
that's refused with a 429 waits and tries again, up to four times. At startup the API prints the newest version if it has never been printed, which
is how version 1 gets its PDF after migration `0006`. Until a first print succeeds, `/resume.pdf`
redirects to `public/resume-fallback.pdf`, the last PDF printed by hand. `?print=` responses are never cached.

Layout is data too: `layout.main` and `layout.side` are the PDF's two columns, `layout.screen` the
single column on screen, each a list of section keys. A new kind of section is a value in
`SectionKey`, a property, and a component in `frontend/src/components/resume/`. `schema_version`
is for changes that break stored resumes: `Parse` upgrades an older shape before checking it, so
old versions still open and the API only ever serves the current one. Version 2 made a bullet one
string with inline markdown; version 1 had `{lead, text}`, the lead shown bold.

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

A post is written in one of two places, and both save through the same code
(`backend/internal/publishing`):

- **in the browser**, in the editor at `/admin` (§5, Admin), or **through MCP** (§5, MCP server).
  The stored copy (R2 and Postgres) is the source of truth, and git is a backup: a weekly job on
  the Mac Mini (`infra/mac-mini/backup-posts.sh`) runs `publish --pull-all` and commits every
  post, drafts included, to the `backup/posts` branch of a separate private repo
  (`anuragpradhan.dev-posts`). The public code repo holds only `main`: the script fetches code
  from it and never pushes to it, so drafts never reach it. `publish --pull <slug>` brings one
  post into a checkout by hand.
- **as a file**, with the publisher CLI. Posts are markdown files with YAML frontmatter, committed
  to git:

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

The CLI parses frontmatter, uploads any referenced local images to `images/<slug>/`, puts the body
at `posts/<slug>/<hash>.md` in the target bucket, and saves the row by `slug`.

### Bodies are versioned by content

Each save writes the body to a key of its own, named by a hash of its content, and only then
points the row at it. The row is the switch: a save that loses a revision conflict leaves an
unreferenced object behind, never a live post paired with someone else's body. It also means every
earlier version of a post is still in the bucket under `posts/<slug>/`. Posts first published
before this keep their old `posts/<slug>.md` key until their next save.

### Files and the browser, together

The CLI overwrites a post it last saved itself without asking: the file is the source. A post last
saved in the browser or through MCP is only overwritten by a file that was pulled after that save, which
`--pull` marks with `revision:` in the frontmatter. Otherwise the CLI refuses and says to pull
first (or pass `--force`).

`--pull` writes `posts/<slug>.md` and the post's images into `posts/images/`, turning
`diagram.3f2a9c1d.png?w=…&h=…` back into `./images/diagram.png`. Republishing the pulled file then
hashes to the same keys, so nothing is uploaded twice. If `posts/images/diagram.png` already
belongs to another post, the pulled image keeps its hashed name instead.

`--pull-all` does the same for every post, drafts included, in slug order, and carries on past a
post that fails (exiting non-zero at the end). An unchanged post is written byte for byte the
same, so a rerun leaves git with nothing to commit.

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

### Diagrams

**Mermaid** diagrams are fenced blocks. Text after `mermaid` on the fence line is the caption:

````markdown
```mermaid How a patch is applied
flowchart LR
  A[Editor] -->|patch| B{Valid?}
```
````

Readers download no diagram code. The official mermaid.js draws each diagram in the editor, in
the author's browser, once for the light theme and once for the dark. The API stores both
drawings as `diagrams/<slug>/<hash>.json`, where the hash is of the block's source plus
`render.DiagramStyle`. When the post is rendered, each block with a stored drawing becomes a
`<figure class="diagram">` holding both drawings inline, and CSS shows the one for the theme.
They're inline, not `<img>`, so labels are set in the page's own font, the one they were measured
in. A block with no drawing stays a code block, so a page never breaks for want of one.

- **When diagrams get drawn.** After each save in the editor, and when a post is opened in it,
  the editor asks the API which blocks have no drawing, then draws and stores those.
- **Saves with no editor open** (MCP, the CLI). The API sends a browser to the site's
  `/draw-diagrams?token=<slug>.<expiry>.<hmac>` (`publishing.Drawing`, through
  `internal/browser`): Cloudflare Browser Rendering's REST `/content` in production, the same
  service and key as the resume's printer, or a local Chrome's `--dump-dom`. When the Mac
  Mini's browser is set up (`BROWSER_URL`, [infra/MAC-MINI.md](infra/MAC-MINI.md)), it's tried
  first, and Cloudflare only when it can't be reached or fails. The site checks the
  token (an HMAC under `ADMIN_API_TOKEN`, good for five minutes), asks the API which of the post's
  blocks have no drawing, and draws them with the editor's own code. It leaves the results on
  `#diagrams-done` as base64 JSON; the API waits for that element, reads them, and stores each
  through the same check as the editor's. One page load per post, however many diagrams, and
  none when every diagram already has a drawing. The page is never cached.
- **The draw queue** (`internal/drawqueue`, table `diagram_jobs`). Cloudflare's free plan loads
  about one page every ten seconds, and several saves at once used to be refused. So a save
  queues its post, one row per post, and then draws it itself if the browser is free; if not, it
  answers at once that the diagrams are queued, and a worker in the API draws them. The queue is
  in Postgres, so it survives a deploy and holds with more than one API instance: a job is
  claimed under an advisory lock, one at a time across instances, on a lease that returns it if
  the instance dies. A browser that says it's rate-limited (429) is left alone for as long as it
  asks, or ten seconds, and that try isn't counted. Any other failure is retried after 10 s,
  30 s, 2 min and 5 min, then given up on, with the error kept. A post saved again while it
  draws keeps its place for the newer save. Diagrams that don't parse stay on the row with
  mermaid's error, until the post is next saved. Nothing here fails a save: the MCP tool's
  `warning` says what was queued or what didn't draw, `get_post` and `list_posts` carry a
  `diagrams` field while anything is undrawn, and the admin post list marks those posts. A save
  from the editor drops the post's job, since the editor draws from there. The CLI only queues:
  the API has the browser. Until a queued diagram is drawn, it shows as code.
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
  and is redrawn when its post is next opened in the editor or saved over MCP.
- **On a phone.** A drawing scales down to fit the column, but no narrower than 34rem (or its own
  width). A wider one scrolls in its frame, so its text stays readable.

**Excalidraw** drawings are images. Export an SVG from Excalidraw with *Embed scene* on: that one
file is both the picture and the source, since Excalidraw can open it again. A drawing is named
`name.excalidraw.svg`, as the Obsidian Excalidraw plugin names its exports. An upload with Excalidraw's
marker inside gets the `.excalidraw` part added whatever it was called. The renderer gives these
images `class="excalidraw"`, and on a dark page CSS applies the filter Excalidraw's own dark mode
uses, `invert(93%) hue-rotate(180deg)`. They stay `<img>`, so nothing in them can run.

**Excalidraw over MCP.** Claude can draw too: `draw_excalidraw` takes Excalidraw elements in its
"skeleton" format (shapes with labels, arrows that bind to shapes by id, frames) and makes the
drawing in a browser, as with the mermaid diagrams: the Mac Mini's, else Cloudflare's. The API
stores the elements under their hash and sends the browser to the site's
`/draw-excalidraw?token=<slug>.<name>.<hash>.<expiry>.<hmac>`; the page reads them back, expands
them with Excalidraw's own library (`@excalidraw/excalidraw`, loaded on that page only), and
exports an SVG with the scene embedded and a PNG preview. Excalidraw's fonts are copied into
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
diagrams/serving-markdown/9c1e5a7b3d2f4e60.json   ← a mermaid diagram, drawn light and dark
scenes/serving-markdown/site-map.json              ← an Excalidraw drawing made over MCP: elements + image
scenes/serving-markdown/site-map.4b1e…c0.json      ← those elements, as the drawing page read them
```

**Re-publishing is the same command**, and saving in the editor is the same operation, so there's
no separate "edit" path — fix a typo, run it again.

**Unpublishing** is `status: draft` in the frontmatter plus a republish, or **unpublish** in the editor. The listing query filters
on `status = 'published'`, so the post disappears from the site while the object stays in the
bucket. Hard deletion is a manual `aws s3 rm` plus a `DELETE` — rare enough not to automate.

**Slugs don't change.** The editor fixes a post's slug at its first save. Changing `slug` in a
file makes the next publish *insert a new row*; the old row survives, so the old URL keeps serving
the old content. Treat a rename as unpublish-then-republish by hand — fine at this volume.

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
or an editor save purges them (§8, Caching).

## 5. API

| Endpoint | Returns |
|---|---|
| `GET /api/posts` | Published posts, newest first: slug, title, description, tags, dates, reading time. No body. |
| `GET /api/posts/:slug` | The above plus `content_html`, its `headings: [{level, id, text}]` (h2 and h3, §4 Headings) and `words`, and `series: {slug, title, part, of, prev, next}` when it's in one. 404 if missing, draft, or future-dated. |
| `GET /api/home` | Start here (posts on the site, in order) and the series that have any, with their counts. |
| `GET /api/series/:slug` | A series and its parts on the site, numbered from 1 without gaps. 404 if none is live. |
| `GET /api/tags`, `GET /api/tags/:slug` | Tags on the list that are on a post on the site, with labels, descriptions and counts; one tag adds its posts. |
| `GET /api/resume` | The newest published resume version, with roles marked `draft` left out. |
| `GET /api/resume.pdf` | The newest printed PDF, streamed from the bucket. 404 until the first print. |
| `GET /healthz` | Liveness — checks DB connectivity. Used by Railway. |

The API is internal: on Railway it is **not** publicly exposed. Its public routes are read-only.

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
| `PUT /admin/api/posts/:slug/diagrams` | Store one diagram `{source, light, dark}` the editor drew. 422 if a drawing fails `render.CleanSVG`. Purges the edge if the post is live. |
| `GET /admin/api/posts/:slug/excalidraw/:name/:hash` | The elements of a drawing being made over MCP, for `/draw-excalidraw` |
| `POST /admin/api/preview` | Render `{slug, markdown}` exactly as the post page would; writes nothing |
| `GET /admin/api/resume` | The resume draft, with `revision` and `published_revision` |
| `PUT /admin/api/resume` | Save `{resume, revision}` as the draft. 422 if it doesn't fit the schema, 409 on a stale revision. Readers see nothing yet. |
| `POST /admin/api/resume/publish` | Publish the draft `{revision}` as a new version; purges the edge. 409 if stale or unchanged. |
| `GET /admin/api/resume/versions` | Every published version, newest first, without content |
| `GET /admin/api/resume/versions/:n` | One version with content and draft roles; `latest` is the one readers see |
| `POST /admin/api/resume/versions/:n/restore` | Publish version `n` again as the newest, and make it the draft `{revision}` |
| `POST /admin/api/resume/versions/:n/pdf` | Print version `n` to PDF again, in the background (202) |

The curation routes (tags, series, Start here) are listed under [Curation](#curation).

Every request needs `X-Admin-Token`, compared in constant time; without it they answer 404. Only
the site calls them, server-side. The token matters even on a private network, because the
Railway project is shared with other sites.

**Sign-in** lives in the site (`frontend/src/lib/auth.ts`). There is one account. Its password is
stored only as an scrypt hash (`ADMIN_PASSWORD_HASH`). A correct login sets `admin_session`, a
cookie holding an expiry and an HMAC of it under `SESSION_SECRET`: the site trusts the cookie
without storing sessions anywhere, and rotating the secret signs out every device. The cookie is
`HttpOnly`, `Secure` and `SameSite=Strict`. Astro's origin check rejects cross-site form posts.
After 10 failed logins in 15 minutes, logins are refused for 15 minutes. This is counted
site-wide rather than per IP, because an IP read from a header can be forged whenever the site
isn't behind Cloudflare. Log out is a POST, because every link on the site is prefetched on
hover.

`/login` isn't linked anywhere. `/admin/*` answers 404 to anyone without a session. The admin bar,
draft labels, edit links and admin styles are rendered only for a session, so readers download
none of it. The editor's script is bundled only into the editor pages, and fetches its
CodeMirror chunk from there, and mermaid.js only when there's a diagram to draw. Without JavaScript the editor is still a plain form that saves: the
settings drawer and publish panel are native popovers, and the text is a textarea. The admin UI
is built from a few shared pieces, styled once in `frontend/src/styles/admin.css` with their markup
in `frontend/src/components/admin/` (`Field`, `Notice`, `Panel`, `StatusTag`, and for the curation pages `CurationNav` and `PostPicker`) and toasts in
`frontend/src/lib/toast.ts`.

**The resume editor** is `/admin/resume`. Its form isn't written by hand, and isn't a form
library's either: `frontend/src/lib/resume-fields.ts` builds it from the schema, so a field or
section added to `schema/resume.schema.json` appears in the form with nothing else to change.
`frontend/src/lib/resume-form.ts` holds only how it looks, as data: labels, which fields share a
row, how a collapsed entry is titled. (A first version used `@json-editor/json-editor`; its
generated markup couldn't be made calm, and one text box per bolded phrase was the wrong way to
write a bullet.) The page is a row of jump links, "Basics", and a section per list. Roles,
projects and education are entries that collapse to a title and open to edit; links and skills
are one line each. Entries reorder by dragging or with arrow buttons. An entry's bullets are one
text box, a `- ` line each, with the inline markdown `frontend/src/lib/inline.ts` renders:
`**bold**`, `*italic*`, `[text](https://link)`. The form checks itself against the schema
(`validate` in `resume-form.ts`) and says what's wrong beside the field, once the cursor has left
it or a save was refused. Edits save to the draft 1.5 s after the last change, once the form is
valid; the preview beside it is `/resume?draft=embed` (an admin-only view of the draft, without
the site's header) reloaded after each save. Publish and restore go through the same draft
revision lock. Without JavaScript the page is the draft's JSON in a textarea, and its buttons
still save, publish and restore.

### MCP server

Claude can write and publish posts as the admin through an MCP server
(`backend/internal/mcpserver`), from Claude Code, claude.ai or the Claude apps. It is a thin
layer over the same code as the editor: `internal/editing` saves for both, so a post saved
through either is stored, checked and purged identically, and `edited_via` says which.

It runs inside `api`, on a **second port** (`MCP_PORT`, 8090) that is the service's only public
one, at `https://mcp.anuragpradhan.dev/mcp`. Port 8080, with the admin routes, stays private: the
MCP port serves only what's listed here and answers 404 to anything else. Claude calls it
directly; nothing goes through `web`.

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
mermaid's error for any that didn't parse; `get_post` and `list_posts` show a `diagrams` field
until every diagram is drawn. The server's instructions tell Claude the diagram syntax and how
to export Excalidraw drawings.

**Sign-in** is standard MCP authorization: OAuth 2.1 with PKCE (S256), the MCP server as the
resource server, discovery through `/.well-known/oauth-protected-resource/mcp` and
`/.well-known/oauth-authorization-server`. The authorization server is our own
(`backend/internal/oauth`), split across the two services:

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
  `store.UnknownTags`, checked in `publishing.Publisher.Save`, so the editor, MCP and the
  publisher CLI all refuse an unknown tag the same way, naming the valid ones, before anything is
  uploaded.
- **Series** are ordered groups of posts (`series`, `series_posts`). A post is in at most one
  (a `UNIQUE` on the post); saving a series that takes a post from another is refused unless
  it's asked to move it.
- **Start here** is the homepage's 1 to 6 posts for a new reader (4 or 5 read best).

`backend/internal/curation` is the one place they change, for the admin API and MCP alike (and,
later, a restore from backup), as `internal/editing` is for saving posts: it holds the rules,
checks revisions, and purges the edge after every change. Each change is one transaction in
`internal/store` (`curation.go`). Every list has a revision, like a post: the tag list and Start
here in `list_revisions`, each series on its row. A change made from a stale revision is
refused with a 409 rather than overwriting the other tab's. Merging a tag, or retagging posts in
bulk, saves each post it changes as a new revision, so an editor open on one can't save the old
tag back. Deleting a post (by hand) drops it from its series and Start here.

Readers only ever see posts on the site: drafts and scheduled posts keep their place in a series
or Start here but are left out of every public answer, and a series is renumbered around them.

Readers meet them on the homepage (Start here, then the series, then every post by year, then
"Browse by tag"), on `/series`, `/series/<slug>`, `/tags` and `/tags/<slug>`, and on a post page
(the series line above the title, the series box and related posts at the end, tags as links).
Every section hides itself when it has nothing, so with nothing curated the homepage is the
intro and the list. From 1180px the homepage alone is wider, in full-width rows: the intro
beside a Latest panel (the newest post and the most used topics, `latestPost` and `topTopics`
in `reader.ts`), Start here as a lead and a list or in columns (`startHereLayout`, by how many
picks there are), the series three across, and the months in two
columns (`splitMonths`); every other page keeps the 640px reading column. Related posts are worked out by the site (`frontend/src/lib/reader.ts`):
the three sharing the most tags, newest first among equals, leaving out the post's own series.
The feed carries each post's full HTML (`content:encoded`, with absolute links) and tag labels.
See `frontend/design/DESIGN.md`.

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
- **Start here:** the list as the homepage shows it, title and description, with up, down and
  remove, and a picker. These pages keep it to 5 posts; the API allows 6.
- **The editor's settings drawer:** tags are chips from the list, with the post's unlisted ones
  shown dashed until unticked (a text box while the list is empty); a series select and part
  number, saved at once on their own through `/admin/post-series/[slug]` against the series'
  revision, not the post's; and whether the post is in Start here.

**Webapp first, MCP in the same phase.** Every curation route has an MCP tool calling the same
service: `list_tags`, `save_tag`, `merge_tag`, `delete_tag`, `set_post_tags`, `list_series`,
`get_series`, `save_series`, `delete_series`, `set_post_series`, `get_start_here`,
`set_start_here`; `get_post` and `list_posts` show a post's `series`. A new curation feature lands
in the admin API with its tests first, and its MCP tool in the same change, never later. The
server's instructions give Claude a short guide to the three, and the rule that no customer
names, logos, data or screenshots of customer projects go in a post.

## 6. Environments

Every value in the production column is set by `infra/alchemy.run.ts`; none is typed into a
dashboard. See [`infra/README.md`](./infra/README.md).

Staging and production differ **only by environment variables** — there is no code branching and
no build flag.

| Variable | Local / staging | Production |
|---|---|---|
| `DATABASE_URL` | docker-compose's Postgres, `localhost:5433` | this site's role on the shared Postgres: private network for `api`, public TCP proxy for the laptop publisher |
| `R2_BUCKET` | `blog` in S3Mock (docker-compose); `anuragpradhan-dev-staging` for the owner's staging bucket | `anuragpradhan-dev-production` |
| `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_ENDPOINT` | S3Mock at `http://localhost:9090`, any key (`backend/.env.example`); or the staging read-write key, generated into `backend/.env.r2` | `api`: read-write key (the editor saves through it). Publisher: read-write key in `backend/.env.r2.production` |
| `API_URL` (frontend) | `http://localhost:8080` | `http://<api dnsName>:8080`, wired from the `api` service output |
| `SITE_URL` (frontend) | `http://localhost:4321` | `https://anuragpradhan.dev` |
| `CF_BEACON_TOKEN` (frontend) | unset | Web Analytics site token, added in the Cloudflare dashboard and passed in through `infra/.env` |
| `SITE_TIMEZONE` (api) | `Asia/Kolkata` | `Asia/Kolkata` |
| `ASSET_BASE` (api) | `/assets` (the site relays images from the private bucket via the API; browsers never call the API) | `https://cdn.anuragpradhan.dev` |
| `CF_ZONE_ID`, `CF_PURGE_TOKEN` (publisher, api) | unset: staging is never purged | the zone and a key that can only purge its cache, in `backend/.env.r2.production` and on `api` |
| `BROWSER_URL`, `BROWSER_TOKEN`, `CF_ACCESS_CLIENT_ID`, `CF_ACCESS_CLIENT_SECRET` (api) | unset; or a browserd you run yourself, e.g. `http://127.0.0.1:9223` | `https://browser.anuragpradhan.dev` and its tokens, set by the deploy when `BROWSER_TUNNEL=on` in `infra/.env` ([infra/MAC-MINI.md](infra/MAC-MINI.md)) |
| `CF_ACCOUNT_ID`, `CF_BROWSER_TOKEN` (api) | unset: prints the resume and draws MCP saves' diagrams with a local Chrome (`CHROME_PATH` to choose one), or not at all | a key that can only use Browser Rendering, on `api` |
| `ADMIN_API_TOKEN` (api, frontend) | any 32+ characters; unset turns the editor off | generated by Alchemy, kept in state |
| `ADMIN_USERNAME`, `ADMIN_PASSWORD_HASH` (frontend) | `admin` / `local-admin-password` in `frontend/.env.example` and docker-compose, or your own | from `infra/.env`; the hash from `pnpm --filter anuragpradhan-web admin:hash-password`. Unset turns the editor off |
| `SESSION_SECRET` (frontend) | any 32+ characters | generated by Alchemy, kept in state |
| `MCP_PORT` (api) | `8090`, or unset to turn the MCP server off | `8090`, whenever the editor is on. Needs `ADMIN_API_TOKEN`, `MCP_URL` and `SITE_URL` |
| `MCP_URL` (api) | `http://localhost:8090` | `https://mcp.anuragpradhan.dev` |
| `SITE_URL` (api) | `http://localhost:4321`: the sign-in page, and links to posts | `https://anuragpradhan.dev` |

Frontend variables are declared with `astro:env` as server secrets, so they're **read when the
server starts** rather than baked in at build time. That matters on Railway, where they only exist
at runtime.

**Local development runs offline** against docker-compose's Postgres and S3Mock, with every
local-only value in the `.env.example` files. There is no deployed staging stack: the owner's
staging bucket is an option for testing against real R2, and it exists so that experimenting with
uploads never touches production content.

## 7. Local development

```bash
docker compose up -d db r2               # Postgres on :5433, S3Mock on :9090
cp backend/.env.example backend/.env
cp frontend/.env.example frontend/.env
cd backend  && air                       # :8080, live reload, migrates on boot
cd frontend && pnpm dev                  # :4321, HMR
pnpm seed                                # sample content (seed/README.md)
```

Each service reads its own `.env` (gitignored; `.env.example` committed, with working local-only
values). The backend then loads `backend/.env.r2` if it exists, which `pnpm deploy:staging` in
`infra/` generates with the staging R2 key; `.env` wins over it, so using the staging bucket means
deleting the R2 lines from `.env`. Astro fetches the API server-side, so no CORS configuration is
needed. [`CONTRIBUTING.md`](./CONTRIBUTING.md) has the full walk-through.

**Seed data.** `seed/` holds sample posts (MIT, unlike `posts/`) and the tags, series and Start
here that go with them. `pnpm seed` publishes the posts with `go run ./cmd/publish --env local`,
which reads no env files and refuses a database or bucket that isn't on this machine, and skips a
post already stored as its file has it; then it applies the curation through the local admin API,
reading each list's revision just before changing it. A second run changes nothing.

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
   final stage is `gcr.io/distroless/static`. Its API port is not publicly exposed; reachable at
   `anuragpradhan-api.railway.internal:8080`. Its second port, 8090, is the MCP server, public
   only through the custom domain `mcp.anuragpradhan.dev`, whose target port is 8090. The service
   has no generated `*.up.railway.app` domain. Must listen on `[::]:8080` — Railway private networking resolves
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
| Cloudflare edge | pages, RSS, sitemap (tag `html`); link previews (tag `preview`) | 1 h; previews 1 day | publish, editor saves (except draft to draft) and `pnpm deploy:prod` purge tag `html` |
| `api` memory | rendered post HTML (not while a diagram is undrawn) | until `updated_at` changes | republishing, saving, or storing a diagram |

Hashed files (`/_astro/*`, post images) are `immutable` for a year everywhere: a changed file gets a
new URL, so they're never purged.

Caching is **opt-in**. A route opts in with `cacheAtEdge()` (`frontend/src/lib/cache.ts`), which
sets `Cache-Control` for browsers, `Cloudflare-CDN-Cache-Control` for the edge, and `Cache-Tag`.
`frontend/src/middleware.ts` marks every other response, and every 5xx, `no-store`, and the
Cloudflare cache rule bypasses the cache for any response without cache headers, so forgetting to
opt in costs a round trip, never a stale or shared page. The edge only caches while the apex is
proxied (`APEX_PROXIED` in `infra/.env`); see [`infra/README.md`](./infra/README.md#edge-caching).

**Admin pages are never cached**, by two independent guards. Cloudflare's cache rules skip the
cache for any request carrying the `admin_session` cookie. And the site's middleware marks every
response to a signed-in admin `private, no-store` and removes the edge headers, even on routes
that opted in. So an admin sees drafts and edit controls fresh, from the origin, and those pages
can't land in a cache that serves readers. Login lands on `/admin`, which is never cached; another
page the browser fetched in the last minute may show its public copy until that expires (not
`Clear-Site-Data`, which can stall Chrome's redirect while it empties the cache). A Cloudflare rate limit (50 requests per
10 s per IP) covers `/login`, `/admin` and the MCP sign-in page under `/oauth`, which is also
never cached.

A post dated in the future goes live at midnight `SITE_TIMEZONE` with no publish to purge the
edge, so it can take up to the edge TTL (an hour) to appear on `/`, in the feed and the sitemap.

**Backups:** enable Railway's Postgres backups. Post bodies and their earlier versions live in R2,
and every post's current version, frontmatter (title, dates, tags, status) and images is
committed weekly to the `backup/posts` branch of the private `anuragpradhan.dev-posts` repo by
`infra/mac-mini/backup-posts.sh` (README, "Backing up posts to git"). So a post edited since the last weekly run has its newest title,
dates and tags only in the database. Restoring is an ordinary publish of the files on that
branch.

## 9. Deliberate non-goals

No user accounts beyond the one admin login. No comments. No search — at this post count, the homepage
still lists every title, and tags and series group them; Cmd+F there is sufficient. No client-side state or SPA framework — navigation is smooth via `<ClientRouter />`, but every URL is still a server-rendered page. No analytics beyond Cloudflare's cookieless
beacon. (A post that embeds a video does load that provider's player, and whatever it measures,
once the player nears the viewport; YouTube's no-cookie domain holds off cookies until play.) Each of these is easy to add later and none of them earns its complexity today.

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
| 7b | In-browser editor (`/login`, `/admin`) | done — Go, auth and browser tests; end to end via `docker-compose.yml` |
| 7c | MCP server (`mcp.anuragpradhan.dev`) | done locally — Go and Postgres tests; sign-in and every tool end to end via `docker-compose.yml` |
| 8 | `pnpm infra:deploy:staging` | **needs your Cloudflare login** (`infra/README.md`) |
| 9 | `pnpm infra:deploy:prod`, then the apex CNAME | **needs Cloudflare + Railway logins** |

Nothing has been deployed. Everything up to step 7 runs locally.
