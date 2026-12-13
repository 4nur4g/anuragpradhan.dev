# Contributing

Thanks for looking. This is a personal site, but the code is MIT and fixes, design work and ideas
are welcome. Everything below runs offline on your own machine: you don't need any of the owner's
accounts, and nothing you do locally can reach the live site.

## Prerequisites

- **Docker**, with Compose (Docker Desktop, OrbStack or similar).
- **Node 24** and **pnpm 10** (`corepack enable` gives you the pnpm version in `package.json`).
- **Go 1.27**, for the API and the publisher, which `pnpm seed` runs.
- Optional: **Air** for live reload of the API, `go install github.com/air-verse/air@latest`.

## Quick start

```sh
git clone https://github.com/4nur4g/anuragpradhan.dev.git
cd anuragpradhan.dev
pnpm install
```

Then start the site in one of two ways. **Option A** is the quickest; **Option B** reloads as you
edit. Both are offline: [S3Mock](https://github.com/adobe/S3Mock) stands in for Cloudflare R2.

**Option A: everything in containers**, using the real Dockerfiles:

```sh
docker compose up --build -d   # site, API, MCP server, Postgres, S3Mock
pnpm seed                      # the sample content
```

**Option B: dev servers with live reload.** Postgres and S3Mock still run in containers:

```sh
docker compose up -d db r2     # if Option A is running: docker compose stop api web
cp backend/.env.example backend/.env
cp frontend/.env.example frontend/.env
(cd backend && air)                  # API on :8080, migrates on boot; or: go run ./cmd/api
pnpm --filter anuragpradhan-web dev  # site on :4321, in a second terminal
pnpm seed                            # in a third
```

Then open <http://localhost:4321>. To use the editor, go to <http://localhost:4321/login> and sign
in as **`admin`** with the password **`local-admin-password`**. That login, the admin token and
the session secret in `docker-compose.yml` and the `.env.example` files are **local-only**: they
exist for your laptop and are used nowhere else. For a password of your own, run
`pnpm --filter anuragpradhan-web admin:hash-password` and put what it prints in
`frontend/.env` as `ADMIN_PASSWORD_HASH` (Option B), or in `docker-compose.yml` (Option A).

### Ports

| What | Port on your machine | Move it with |
|---|---|---|
| Site | 4321 | `LOCAL_WEB_PORT` |
| API | 8080 | `LOCAL_API_PORT` |
| MCP server | 8090 | `LOCAL_MCP_PORT` |
| Postgres | **5433** (not 5432, so it doesn't clash with one you already run) | `LOCAL_DB_PORT` |
| S3Mock | 9090 | `LOCAL_S3_PORT` |

If one is taken, set the variable for both Compose and `pnpm seed`, e.g.:

```sh
export LOCAL_WEB_PORT=14321 LOCAL_API_PORT=18080 LOCAL_MCP_PORT=18090 LOCAL_DB_PORT=15433 LOCAL_S3_PORT=19090
docker compose up --build -d
pnpm seed
```

For Option B, also change the matching ports in `backend/.env` (`DATABASE_URL`, `PORT`,
`R2_ENDPOINT`, `MCP_PORT`, `MCP_URL`, `SITE_URL`) and `frontend/.env` (`API_URL`, `SITE_URL`), and
start the site with `pnpm --filter anuragpradhan-web dev --port 14321`.

### Sample content

`pnpm seed` fills the site with made-up posts, tags, series and a Start here list, chosen so every
part of the design has something in it: long and short posts, code, tables, images and drawings,
a draft and a scheduled post, months enough for the archive's two columns. It only ever writes to
the stack on your machine, and refuses otherwise. Run it as often as you like; a second run
changes nothing. `docker compose down -v` empties the database and the bucket to start again.
What's in it and why: [`seed/README.md`](./seed/README.md).

## Checks

There's no CI: these are the gate, and a PR should pass all of them.

```sh
pnpm --filter anuragpradhan-web test    # unit tests
pnpm --filter anuragpradhan-web check   # astro check: 0 errors, 0 warnings
pnpm --filter anuragpradhan-web build
cd backend
gofmt -l .                              # prints nothing
go vet ./...
go test ./...
# The store tests need a Postgres, and skip without one. Compose's works: they make their own
# test_* databases beside the one named, and wipe those.
TEST_DATABASE_URL='postgres://postgres:dev@localhost:5433/blog?sslmode=disable' go test ./internal/store/...
```

If you change `infra/`, also run `pnpm infra:typecheck`.

## Where things are

- [`ARCHITECTURE.md`](./ARCHITECTURE.md): how it's built and why; read the section for what
  you're changing, and update it in the same PR when behaviour changes.
- [`frontend/design/DESIGN.md`](./frontend/design/DESIGN.md): the design spec, with the notes and
  mockups beside it in `frontend/design/`.
- [`seed/`](./seed/): the sample content.

## Pull requests

- Branch from `main`; one change per PR, with what changed and why in the description, and
  screenshots for anything visual.
- **Don't include real post content.** `posts/` holds the owner's writing, © all rights reserved
  ([`CONTENT-LICENSE.md`](./CONTENT-LICENSE.md)). Use or extend `seed/` for examples and tests.
- Deploying needs the owner's Cloudflare and Railway accounts, so it's the owner's job: PRs are
  never deployed by their author. The runbook is [`infra/README.md`](./infra/README.md).
