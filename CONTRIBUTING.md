# Contributing

Thanks for looking. This is a personal site, but the code is MIT and fixes, design work and ideas
are welcome. Everything below runs offline on your own machine: you don't need any of the owner's
accounts, and nothing you do locally can reach the live site.

## Prerequisites

- **Docker**, with Compose (Docker Desktop, OrbStack or similar).
- **Node 24** and **pnpm 10** (`corepack enable` gives you the pnpm version in `package.json`).
- **Go 1.27**, for the API and the publisher, which `pnpm seed` runs.
- Optional: **Air** for live reload of the API, `go install github.com/air-verse/air@latest`.

## Getting it running

Clone the repository, then follow [the README's "Run it locally"](./README.md#run-it-locally). It
has the commands, once; this page explains them.

- **Develop** is the default. Postgres and S3Mock run in Docker; the API (with Air) and the site
  (Astro's dev server) run on your machine. Saving CSS, or a component's `<style>` block, updates
  the open page in place; saving markup in a page or a component reloads the page by itself.
  Saving a Go file rebuilds and restarts the API. Use it for design and code work.
- **Run the production build** runs the real Dockerfiles: the built site, as production serves
  it, with no dev server. Use it to check a change before you send it, especially one to the
  Dockerfiles, the build or anything that behaves differently once built. It doesn't see your
  edits until you rebuild with `docker compose up --build -d`. The data lives in the `db` and
  `r2` containers, so it survives a rebuild, and survives switching between the two routes: to
  go back to Develop, `docker compose stop api web` and start the dev servers.
- **The staging bucket** is the owner's: it needs the Cloudflare account.

**The editor.** Sign in at <http://localhost:4321/login> as **`admin`** with the password
**`local-admin-password`**. That login, the admin token and the session secret in
`docker-compose.yml` and the `.env.example` files are **local-only**: they exist for your laptop
and are used nowhere else. For a password of your own, run
`pnpm --filter anuragpradhan-web admin:hash-password` and put what it prints in `frontend/.env`
as `ADMIN_PASSWORD_HASH` (Develop), or in `docker-compose.yml` (production build).

### Ports

| What | Port on your machine | Move it with |
|---|---|---|
| Site | 4321 | `LOCAL_WEB_PORT` |
| API | 8080 | `LOCAL_API_PORT` |
| MCP server | 8090 | `LOCAL_MCP_PORT` |
| Postgres | **5433** (not 5432, so it doesn't clash with one you already run) | `LOCAL_DB_PORT` |
| S3Mock | 9090 | `LOCAL_S3_PORT` |

If one is taken, export the variables before the README's commands; Compose and `pnpm seed` both
read them:

```sh
export LOCAL_WEB_PORT=14321 LOCAL_API_PORT=18080 LOCAL_MCP_PORT=18090 LOCAL_DB_PORT=15433 LOCAL_S3_PORT=19090
```

For Develop, the dev servers read their ports from the `.env` files instead, so after copying the
examples, change them to match, and give the site its port when you start it:

```sh
sed -i.bak -e 's/:5433/:15433/' -e 's/^PORT=8080/PORT=18080/' -e 's/:9090/:19090/' \
  -e 's/^MCP_PORT=8090/MCP_PORT=18090/' -e 's/:8090/:18090/' -e 's/:4321/:14321/' backend/.env
sed -i.bak -e 's/:8080/:18080/' -e 's/:4321/:14321/' frontend/.env
pnpm --filter anuragpradhan-web dev --port 14321
```

### Sample content

`pnpm seed` fills the site with made-up posts, tags, series and a Start here list, chosen so every
part of the design has something in it: long and short posts, code, tables, images and drawings,
a draft and a scheduled post, months enough for the archive's two columns. It only ever writes to
the stack on your machine, and refuses otherwise. Run it as often as you like; a second run
changes nothing. `docker compose down -v` empties the database and the bucket to start again.
What's in it and why: [`seed/README.md`](./seed/README.md).

**Mermaid diagrams show as code at first.** Readers never download mermaid: a browser draws each
diagram once, and the site serves the stored drawing, falling back to the code until there is
one. The seed publishes from the command line, where there's no browser, so the API uses one of its
own: in Develop, a Chrome installed on your machine draws them within seconds of `pnpm seed`; the
production build's containers have none. Either way, opening the post in the editor draws them:
your browser does it and stores the drawing, and the page shows it from then on.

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

- **Fork the repository** and branch from `main` in your fork, then open the PR from there.
  Collaborators the owner has added can push a branch to this repository directly instead.
- One change per PR, with what changed and why in the description, and
  screenshots for anything visual.
- **Don't include real post content.** `posts/` holds the owner's writing, © all rights reserved
  ([`CONTENT-LICENSE.md`](./CONTENT-LICENSE.md)). Use or extend `seed/` for examples and tests.
- Every PR needs the owner's approval before it can merge (`main` is protected, and
  [`CODEOWNERS`](./.github/CODEOWNERS) names the owner). New commits after an approval need a
  fresh one. PRs are squash-merged.
- Deploying needs the owner's Cloudflare and Railway accounts, so it's the owner's job: PRs are
  never deployed by their author. The runbook is [`infra/README.md`](./infra/README.md).
