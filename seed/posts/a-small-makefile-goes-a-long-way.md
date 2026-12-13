---
title: A small Makefile goes a long way
description: Not as a build system. As a list of the commands this project needs, with names.
tags: [terminal, tooling]
status: published
published_at: 2026-09-24
---

Every project has a handful of commands nobody can remember: the one that runs the tests with the
right flags, the one that starts the database, the one that regenerates the types. A `Makefile` is
a good home for them, even when nothing is being "made".

```makefile
.PHONY: test db types

test:          ## run every test
	go test ./...

db:            ## start a throwaway Postgres on 5433
	docker run --rm -d -p 5433:5432 -e POSTGRES_PASSWORD=dev postgres:18-alpine

types:         ## regenerate the TypeScript types
	node scripts/gen-types.mjs
```

Now `make test` works for everyone, and `make` with a tab-complete lists what there is.

## Things that bite

1. **Tabs.** Recipe lines start with a tab, not spaces. Editors that "helpfully" convert tabs
   will break the file in ways that are hard to see.
2. **One shell per line.** Each recipe line runs in its own shell, so `cd dir` on one line is
   forgotten on the next. Join them with `&&`, or use `.ONESHELL:`.
3. **`.PHONY`.** Without it, a file called `test` in the directory makes `make test` think
   there's nothing to do.

A CI job can then call the same targets, so the commands it runs are the ones you run:

```yaml
steps:
  - run: make test
```
