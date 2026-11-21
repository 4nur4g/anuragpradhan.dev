---
name: ship-pr
description: Take a change in this repo from latest main to an open pull request — branch off origin/main, implement, run every backend and frontend check, verify it in a browser, commit in the repo's style, push and raise the PR. Use when asked to build something "and raise a PR", "ship it", "open a PR", to branch off main for a change, or to "verify the changes and raise a PR".
---

# Ship a change as a PR

The repo is a pnpm monorepo: `backend/` (Go API and publisher), `frontend/` (Astro), `infra/`.
There is no CI, so the checks below are the only gate. Run all of them, every time.

## 1. Branch off the latest main

```bash
git fetch origin
git status --short          # note what's already dirty before touching anything
git switch -c <short-kebab-name> origin/main
```

- Never commit on `main`.
- Leave unrelated untracked or modified files alone. Drafts under `posts/` are often
  in progress. Stage paths explicitly (`git add <paths>`), never `git add -A` or `git add .`.
- If tracked files are modified and would conflict with the switch, stop and ask.

## 2. Implement

Follow `ARCHITECTURE.md` and the existing code. When behaviour changes, update the
relevant `ARCHITECTURE.md` section in the same change.

## 3. Check everything

Backend (from `backend/`):

```bash
gofmt -l .        # must print nothing
go vet ./...
go test ./...
```

Frontend (from `frontend/`):

```bash
pnpm test
pnpm check        # astro check: must report 0 errors
pnpm build
```

If `infra/` changed, also run `pnpm infra:typecheck` from the root.

If a check fails, fix it and rerun that check. If a failure also happens on `origin/main`
(confirm with `git stash`), say so in the PR rather than hiding it.

## 4. Verify what the checks can't see

The checks above don't open a browser. When a change affects what a page looks like or how
client-side script behaves, look at it before raising the PR:

- **Rendered HTML:** run the real renderer on a sample post (a throwaway `main.go` under
  `backend/cmd/` that calls `render.New("").HTML`, deleted afterwards), wrap the output in a
  page that links the built stylesheet (`frontend/dist/client/_astro/Base.*.css`) and the same
  wrappers the page uses (`<main><article class="article wrap"><div class="prose">`).
- **Screenshots:** headless Chrome, light and dark (`<html class="dark">`), desktop and phone.
  Serve the files over `http://127.0.0.1` rather than `file://` when the page embeds third
  parties, since some (YouTube) refuse a page with no referrer. Headless Chrome won't go
  narrower than about 500px, so frame the page in a 390px-wide `<iframe>` for a phone view.
- **Client script:** lift the function out of the `.astro` source into a harness page, drive
  it through real cases, and print pass or fail into the DOM (`--dump-dom`). Run the harness
  against the old code too, to prove it can fail.
- Keep all of this in the scratchpad, never in the repo, and stop any server you started.

Say in the PR what was looked at this way and what wasn't.

## 5. Commit in the repo's style

Match `git log`: a sentence-case imperative subject with no trailing period, a blank line,
then prose paragraphs wrapped near 72 columns. The body says what changed for a reader
and why, not a list of files. Put unrelated fixes made along the way in a short "Also …"
paragraph, or in their own commit. Use a heredoc (`git commit -F -`) for the message.

## 6. Push and raise the PR

```bash
git push -u origin HEAD
gh pr list --head "$(git branch --show-current)"   # is there one already?
gh pr create --base main --title "<the commit subject>" --body-file <file>
```

If the branch already has an open PR, don't open a second: push to it and bring its body up
to date with `gh pr edit <number> --body-file <file>`.

PR body:

```markdown
## What
<two or three sentences: the change and why>

## How to use / what changes for readers
<syntax, screenshots or examples, if any>

## Checks
- [x] gofmt, go vet, go test ./...
- [x] pnpm test, pnpm check, pnpm build
- [ ] <anything not verified, e.g. "not checked in a browser">

## Not in this PR
<deliberate omissions and follow-ups>
```

Be honest in **Checks**: tick only what actually ran and passed.

## 7. Hand back

Link the PR (with `link_pull_request` when that tool is available), then report the URL,
the branch, what was verified and what wasn't. Don't merge or deploy unless asked;
deploys are `pnpm infra:deploy:prod` from the root, which purges the edge cache itself.
