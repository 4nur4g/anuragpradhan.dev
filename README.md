# anuragpradhan.dev

A minimal personal site with a homepage and a blog, modelled on the visual language of
[boat.dev](https://boat.dev).

**Status:** built and tested locally. Not deployed yet, because that needs your Cloudflare and
Railway logins. See [Deploy](#deploy).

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

## Write and publish a post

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

`posts/hello-world.md` is a demo that uses every supported feature. It's published on staging.
Replace it, or set it to `draft`, before publishing to production.

## Test

```sh
(cd backend && go test ./...)       # frontmatter, rendering, config, API handlers
pnpm --filter anuragpradhan-web check
pnpm infra:typecheck
```

## Deploy

See [`infra/README.md`](./infra/README.md). In short: enable R2 in the Cloudflare dashboard, then run
`pnpm exec alchemy profile edit --add Cloudflare` (and `--add Railway`) from `infra/`. After that,
`pnpm infra:deploy:staging`, `pnpm infra:deploy:shared` (the shared Railway project and its
Postgres), and `pnpm infra:deploy:prod`.

## Before going live

- Review the **draft copy** on the homepage (`frontend/src/pages/index.astro`, hero and "Now") and
  the resume tagline. Both are marked `DRAFT`. Fill in the Clueso role in `resume.ts`; it is
  marked `draft: true` and stays hidden outside `pnpm dev` until you remove the flag. Resume content lives in `frontend/src/lib/resume.ts`. After editing it, run
  `pnpm resume:pdf` in `frontend/` (needs Chrome, or set `CHROME_PATH`), check
  `public/resume.pdf`, and commit it.
- Rewrite the **journey** in `frontend/src/lib/journey.ts` in your own words. The entries are drafts
  written from the resume; the ones with TODOs are marked `draft: true` and show (dimmed) only in
  `pnpm dev`.
- Write a real first post. `posts/hello-world.md` is a placeholder draft.
