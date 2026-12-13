# anuragpradhan.dev

A minimal personal site with a homepage and a blog, modelled on the visual language of
[boat.dev](https://boat.dev).

Live at [anuragpradhan.dev](https://anuragpradhan.dev). The code is MIT-licensed; the writing
isn't. See [License](#license).

## Layout

| Path | What it is |
|---|---|
| [`frontend/`](./frontend/) | Astro 7, server-rendered. Ships ~5.6 KB of gzipped JS (navigation + prefetch). |
| [`frontend/design/`](./frontend/design/) | [`DESIGN.md`](./frontend/design/DESIGN.md), the [boat.dev analysis](./frontend/design/boat-dev-design-notes.md), and the original HTML mockups. |
| [`backend/`](./backend/) | Go: the API, including the admin API and the MCP server (`cmd/api`), and the publisher CLI (`cmd/publish`). |
| [`posts/`](./posts/) | Markdown posts. Each one is published on its own. |
| [`seed/`](./seed/) | Made-up sample posts and curation for local development (MIT), loaded by `pnpm seed`. |
| [`infra/`](./infra/) | [`alchemy.run.ts`](./infra/alchemy.run.ts) declares every cloud resource; [`README`](./infra/README.md) is the runbook. |
| [`ARCHITECTURE.md`](./ARCHITECTURE.md) | Why it's built this way: stack, data model, content flow, environments. |

## Run it locally

Two routes, both offline, with [S3Mock](https://github.com/adobe/S3Mock) standing in for
Cloudflare R2. Prerequisites: Docker, Node 24, pnpm, Go; Air (`go install
github.com/air-verse/air@latest`) is optional. [`CONTRIBUTING.md`](./CONTRIBUTING.md) has the
rest: which route when, moving ports that are taken, the checks, and how to send a change.

**1. Develop:** the one to use for design and code work. Postgres and S3Mock run in Docker; the
API and the site run on your machine and reload as you edit.

```sh
pnpm install
docker compose up -d db r2           # Postgres on :5433, S3Mock on :9090
cp backend/.env.example backend/.env
cp frontend/.env.example frontend/.env
(cd backend && air)                  # API on :8080, reloads on save (or: go run ./cmd/api)
pnpm --filter anuragpradhan-web dev  # site on :4321, hot reload; in a second terminal
pnpm seed                            # sample content; in a third
```

**2. Run the production build:** to check a change the way production runs it: the site, API
and MCP server built from the real Dockerfiles, in containers. There's no live reload: after an
edit, run the first command again to rebuild. Stop the dev servers first; they use the same ports.

```sh
docker compose up --build -d         # site :4321, API :8080, MCP :8090, Postgres :5433, S3Mock :9090
pnpm seed                            # sample content, if this database doesn't have it yet
```

Either way, open <http://localhost:4321>; the editor is at `/login`, as `admin` /
`local-admin-password`. That login and every other value in `docker-compose.yml` and the
`.env.example` files are local-only. `pnpm seed` loads the made-up, MIT-licensed posts in
[`seed/`](./seed/), only ever into the stack on your machine; a second run changes nothing, and
`docker compose down -v` starts from nothing.

**3. Owner only: the Cloudflare staging bucket.** Develop against real R2 instead of S3Mock:
`pnpm infra:deploy:staging` (it needs the owner's Cloudflare login) writes `backend/.env.r2`;
delete the `R2_*` lines from `backend/.env`, which would otherwise win over it.

## Write in the browser

Visit `/login` (it isn't linked anywhere) and sign in. Admin mode adds a bar under the header
(**new post**, **all posts**, **log out**), shows drafts and scheduled posts on the homepage, and
puts an **edit** link on every post.

The editor is the page: the title and the text in the post's own type, in its column, with the
markdown marks shown but dimmed. Above it, a quiet bar:

- **save draft** and **publish…**. Drafts also save themselves a few seconds after you stop typing.
  **publish…** asks for the date: today publishes now, a later date schedules the post for
  midnight that day, an earlier one backdates it. Once a post is live, the bar has **update**
  instead, and nothing changes on the site until you press it (or Cmd+S).
- **settings** opens a drawer with the slug, description, tags (and, once live, the date and
  **unpublish**), with a preview of how the post shows in search results.
- **preview** (Cmd+Shift+P) renders through the real renderer, beside the writing on a wide
  screen and in place of it on a narrow one, and follows your typing.
- **image**, or paste or drop one into the text: it's uploaded and inserted at the cursor. The
  slug follows the title until the first save or the first image, then it's fixed.
- Every save you ask for says what happened: the button reads "publishing…" or "updating…" while
  it works, then a message at the bottom says "Published", "Scheduled", "Updated" or
  "Unpublished", with a link to the post, or why it couldn't. Autosaves only change the status
  line.
- The bar fades while you type. Cmd+. keeps it faded.
- Unsaved text is kept in the browser and offered back if you leave or reload.
- If the post was saved somewhere else since you opened it, saving is refused rather than
  overwriting, and autosave stops. Copy your text, reload, and reapply.

Saving a published post, publishing and unpublishing purge Cloudflare's cached pages, as a
publish does. Saving a draft doesn't: readers can't see it.

Locally, both routes have the editor on, with the username `admin` and the
password `local-admin-password`: docker-compose sets it, and so do the `.env.example` files (the
API's `ADMIN_API_TOKEN`, and the site's same token plus `ADMIN_USERNAME`, `ADMIN_PASSWORD_HASH` and
`SESSION_SECRET`; see [`ARCHITECTURE.md`](./ARCHITECTURE.md#6-environments)). For production, see
[`infra/README.md`](./infra/README.md#the-editor).

**Backing up posts to git.** Posts are written in the browser editor and through MCP, so the
stored copy (R2 and Postgres) is the source of truth, and git is the backup. Once a week a job on
the Mac Mini runs [`infra/mac-mini/backup-posts.sh`](./infra/mac-mini/backup-posts.sh): it pulls
every post, drafts included, with its images into `posts/`, and commits and pushes them to the
`backup/posts` branch of a **separate, private repository**, `4nur4g/anuragpradhan.dev-posts`.
Drafts never go to this public repository: the script fetches only `main` from here, merges it in
so the backup keeps the current code, and refuses to push anywhere but the private repo. It works
in a clone of its own, never in your checkout. It says nothing when no post changed, one line when it
pushed a backup, and `Post backup FAILED: <step>` with the step's output when something broke. Every
run is logged to `~/Library/Logs/anuragpradhan-backup.log`. Setup: [`infra/MAC-MINI.md`](./infra/MAC-MINI.md#backing-up-posts).

To run it by hand, on a machine with the GitHub CLI signed in and the production credentials:

```sh
pnpm posts:backup
```

The same pull works in any checkout, without committing anything:

```sh
cd backend
go run ./cmd/publish --env production --pull my-post   # one post → ../posts/my-post.md and its images
go run ./cmd/publish --env production --pull-all       # every post, drafts included
```

Neither replaces a file in `posts/` that has changes git doesn't have, since those may be
unpublished edits. Commit or move them first, or pass `--force`. An unchanged post comes out byte
for byte the same, so rerunning changes nothing in git.

To restore, fetch the backup from the private repository into your checkout (which has the
production credentials) and publish its files with the CLI, as any post file is published:

```sh
git fetch https://github.com/4nur4g/anuragpradhan.dev-posts.git backup/posts:backup/posts
git switch backup/posts
cd backend
go run ./cmd/publish --env production --dry-run ../posts/my-post.md   # check first
go run ./cmd/publish --env production ../posts/my-post.md             # or ../posts/*.md for all
```

A post saved in the browser or through MCP after the backup is refused unless you pass `--force`,
so a restore never silently drops newer edits.

## Write with Claude (MCP)

The blog has an MCP server, so Claude can read, write and publish posts for you: from Claude
Code, claude.ai, or the Claude apps on your phone. It has the editor's powers, minus delete, and
needs the editor's password once per device. How it works:
[`ARCHITECTURE.md`](./ARCHITECTURE.md#mcp-server).

Ask for things in plain words ("draft a post about…", "fix the typo in the second paragraph of
colors", "publish it"). Saving a post that's already live updates the site at once, as the
editor's **update** does. A new post starts as a draft until you ask Claude to publish it. For an
image on your phone or laptop, Claude gives you a one-time upload link.

**Locally**, on either route (`backend/.env.example` turns the MCP server on):

```sh
claude mcp add --transport http blog-local http://localhost:8090/mcp
```

Then `/mcp` in Claude Code → **blog-local** → authenticate. A browser opens on
`localhost:4321/oauth/authorize`; sign in as `admin` / `local-admin-password` and press
**allow**.

**In production**, the server is `https://mcp.anuragpradhan.dev/mcp`:

- Claude Code: `claude mcp add --transport http blog https://mcp.anuragpradhan.dev/mcp`
- claude.ai: Settings → Connectors → **Add custom connector** → that URL. Sign in when asked.
  The same connector is then available in the Claude apps.

To sign Claude out everywhere, change the editor's password and deploy: the next sign-in
needs the new one. (Tokens already issued keep working until they run out: an hour, or 30 days
for a refresh token that keeps being used. See [`infra/README.md`](./infra/README.md#the-mcp-server)
to revoke them at once.)

## Write and publish a post as a file

```sh
$EDITOR posts/my-post.md            # frontmatter: title, description, tags, status, published_at
cd backend
go run ./cmd/publish --dry-run ../posts/my-post.md         # check it parses
go run ./cmd/publish --env staging ../posts/my-post.md     # backend/.env: local; with .env.r2: staging
go run ./cmd/publish --env production ../posts/my-post.md  # live
```

Publishing writes one object per image, one for the body, and one database row. Posts you didn't
name are never touched. A production publish then purges Cloudflare's cached pages, so the change
shows at once; `go run ./cmd/publish --env production --purge-only` (or `pnpm infra:purge:prod`)
does only that. To unpublish, set `status: draft` and run it again. Images referenced as
`./images/x.png` are uploaded automatically, named by their content so edits are never hidden by caches.
`published_at` is a date in your time zone (`SITE_TIMEZONE`, default `Asia/Kolkata`): a post
dated today is live today.

Files and the browser don't overwrite each other by accident. If a post was last saved in the
browser, publishing a file for it is refused until the file has been pulled since that save
(`--pull` records the `revision:` it pulled at). `--force` overwrites anyway.

`posts/hello-world.md` is a demo that uses every supported feature. It's published on staging.
Replace it, or set it to `draft`, before publishing to production.

## Test

```sh
(cd backend && go test ./...)       # frontmatter, rendering, publishing, config, API handlers
# store tests need a Postgres; compose's works (they use their own test_* databases):
# TEST_DATABASE_URL='postgres://postgres:dev@localhost:5433/blog?sslmode=disable' go test ./internal/store/...
pnpm --filter anuragpradhan-web check
pnpm --filter anuragpradhan-web test   # sign-in: password hashing, sessions, lockout
pnpm infra:typecheck
```

## Contributing

See [`CONTRIBUTING.md`](./CONTRIBUTING.md): the quick start, the checks a PR needs, and what not to
include (real post content).

## Deploy

Deploys need the owner's Cloudflare and Railway accounts. See [`infra/README.md`](./infra/README.md). In short: enable R2 in the Cloudflare dashboard, then run
`pnpm exec alchemy profile edit --add Cloudflare` (and `--add Railway`) from `infra/`. After that,
`pnpm infra:deploy:staging`, `pnpm infra:deploy:shared` (the shared Railway project and its
Postgres), and `pnpm infra:deploy:prod`.

## License

The code is under the [MIT licence](./LICENSE). The posts, their images and diagrams, and the
resume content are © Anurag Pradhan, all rights reserved, and not covered by it, wherever they
live: the database, R2, [`posts/`](./posts/) (including the sample post) and the private backup.
Quoting a short passage with a link back is welcome. The exception is the made-up sample content
in [`seed/`](./seed/), which is MIT like the code. See
[`CONTENT-LICENSE.md`](./CONTENT-LICENSE.md). Fonts and icons made by others keep their own
licences: [`THIRD-PARTY-NOTICES.md`](./THIRD-PARTY-NOTICES.md).
