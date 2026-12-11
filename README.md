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
| [`backend/`](./backend/) | Go: the read-only API (`cmd/api`) and the publisher CLI (`cmd/publish`). |
| [`posts/`](./posts/) | Markdown posts. Each one is published on its own. |
| [`infra/`](./infra/) | [`alchemy.run.ts`](./infra/alchemy.run.ts) declares every cloud resource; [`README`](./infra/README.md) is the runbook. |
| [`ARCHITECTURE.md`](./ARCHITECTURE.md) | Why it's built this way: stack, data model, content flow, environments. |

## Run it locally

Prerequisites: Go, Node 24, pnpm, Docker. Air (`go install github.com/air-verse/air@latest`) is optional.

```sh
pnpm install

# Option A: everything in containers, using the real Dockerfiles
docker compose up --build            # site: http://localhost:4321

# Option B: dev servers with live reload
docker run -d --name blog-pg -p 5432:5432 -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=blog postgres:18-alpine
cp backend/.env.example backend/.env
pnpm infra:deploy:staging            # one-time: creates the staging bucket, writes backend/.env.r2
(cd backend && air)                  # API on :8080, migrates on boot
pnpm --filter anuragpradhan-web dev  # site on :4321
```

Option B needs the staging bucket, which needs the Cloudflare login. Option A runs offline, with
S3Mock standing in for R2. The header comment in `docker-compose.yml` shows how to publish into it.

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

Locally, `docker compose up --build` has the editor on, with the username `admin` and the password
`local-admin-password`. For dev servers, give the API `ADMIN_API_TOKEN`, and give the site the same
token plus `ADMIN_USERNAME`, `ADMIN_PASSWORD_HASH` and `SESSION_SECRET` (see
[`ARCHITECTURE.md`](./ARCHITECTURE.md#6-environments)). For production, see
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

**Locally**, with `docker compose up --build`:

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
go run ./cmd/publish --env staging ../posts/my-post.md     # local / staging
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
# store tests need a throwaway Postgres: TEST_DATABASE_URL=postgres://… go test ./internal/store
pnpm --filter anuragpradhan-web check
pnpm --filter anuragpradhan-web test   # sign-in: password hashing, sessions, lockout
pnpm infra:typecheck
```

## Deploy

See [`infra/README.md`](./infra/README.md). In short: enable R2 in the Cloudflare dashboard, then run
`pnpm exec alchemy profile edit --add Cloudflare` (and `--add Railway`) from `infra/`. After that,
`pnpm infra:deploy:staging`, `pnpm infra:deploy:shared` (the shared Railway project and its
Postgres), and `pnpm infra:deploy:prod`.

## License

The code is under the [MIT licence](./LICENSE). The posts, their images and diagrams, and the
resume content are © Anurag Pradhan, all rights reserved, and not covered by it, wherever they
live: the database, R2, [`posts/`](./posts/) (including the sample post) and the private backup.
Quoting a short passage with a link back is welcome. See
[`CONTENT-LICENSE.md`](./CONTENT-LICENSE.md). Fonts and icons made by others keep their own
licences: [`THIRD-PARTY-NOTICES.md`](./THIRD-PARTY-NOTICES.md).
