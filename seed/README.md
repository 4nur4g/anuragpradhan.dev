# Sample content

Made-up posts for working on the site locally, so there's something realistic to design against
and test with. Unlike [`posts/`](../posts/), everything in this folder is **MIT-licensed**, like the
code: written for this repository, the images and drawings included, and free to copy, change and
reuse. None of it is real writing, and none of it is published anywhere.

```sh
pnpm seed                # from the repo root, with the stack running (CONTRIBUTING.md)
pnpm seed -- --force     # also put back sample posts you edited in the browser
docker compose down -v   # start from nothing: empties the database and the bucket
```

`pnpm seed` runs [`seed.mjs`](./seed.mjs). In order, it:

1. **Refuses** unless the database, the bucket and the API are all on this machine
   (`localhost`, `127.0.0.1`, `::1`, or docker-compose's `db`, `r2` and `api`). It checks before
   contacting anything, and reads no env files: only `DATABASE_URL`, `R2_ENDPOINT`, `R2_BUCKET`,
   `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `API_URL` and `ADMIN_API_TOKEN` from the shell,
   defaulting to docker-compose's local values (and its ports, which `LOCAL_DB_PORT`,
   `LOCAL_S3_PORT` and `LOCAL_API_PORT` move).
2. Creates the **tags** in [`curation.json`](./curation.json) through the local admin API: a post
   can only be given a tag that's on the list.
3. Publishes **[`posts/`](./posts/)** with `go run ./cmd/publish --env local`, which also refuses a
   database or bucket that isn't local, never reads `backend/.env` or `backend/.env.r2*`, and skips a
   post that's already stored as its file has it.
4. Sets the **series** and **Start here** through the admin API.

Each change is printed, and every list's revision is read just before it's changed. A second run
prints `unchanged` for everything and `nothing to change`.

## What's here, and what it's for

Each post exists to put the site into a state worth seeing:

| Post | Shows |
|---|---|
| `a-tour-of-the-sample-blog` | what the rest is for; blockquote, footnote, diff and SQL, a small image |
| `tiny-db-a-log-is-all-you-need` | three headings: the contents rail on a wide screen, no box; Go; an SVG figure |
| `tiny-db-indexes` | a table, internal links |
| `tiny-db-compaction` | an Excalidraw drawing; a mermaid diagram |
| `tiny-db-crash-recovery-and-fsync` | over 1,200 words and six sections: the contents box and rail; h3s; Go, C, sh and a line that scrolls; nested lists; a PNG chart; a long description |
| `shell-pipelines-i-use-every-week` | shell, a very long line, an SVG figure |
| `a-small-makefile-goes-a-long-way` | Makefile and YAML, ordered list |
| `reading-strace-output-without-panic` | a plain code block, a table |
| `boxes-and-arrows-a-field-guide` | an Excalidraw drawing, a mermaid flowchart |
| `when-a-diagram-should-be-a-table` | a wide table that scrolls |
| `field-notes-a-week-with-a-split-keyboard` | a post from last year (the archive shows the year); a series of one part |
| `on-naming-things` | a very long title with a one-word description: the Latest panel |
| `write-the-readme-first` | external links (hover previews), a rule |
| `code-review-etiquette` | a **draft**, with the only `career` tag: a tag with no posts on the site |
| `a-year-of-small-tools` | a **scheduled** post, dated 2030 |

The site has no "unlisted" state, so there's no unlisted sample.

Curation: **Start here** has five posts. There are **four series**, of 4, 3, 2 and 1 parts: four
cards in rows of three leave the second row short on `/series`, and on the homepage's Series view
a one-part series stands as one thin book under a long name. Nine **tags**, with descriptions of different lengths (one empty), used by 1 to 5 posts.

**Mermaid** diagrams show as code until a browser has drawn them: readers never download
mermaid, the site serves a stored drawing. The seed publishes from the command line, so the API
uses a browser of its own: a Chrome on your machine in Develop; in Docker there's none. Opening
the post in the local editor draws them too: your browser draws and stores them.

**The resume** isn't seeded. `/resume` and About's contact links show the owner's resume,
which migration `0006` puts in every new database; it's © Anurag Pradhan, all rights reserved
([`CONTENT-LICENSE.md`](../CONTENT-LICENSE.md)), so design against it but don't reuse it. To try
other content, change the draft in the local editor (`/admin/resume`); `docker compose down -v`
brings the original back.
