---
name: ship-pr
description: Take a change in this repo from latest main to an open pull request — branch off origin/main, implement, run every backend and frontend check, commit in the repo's style, push and raise the PR. Use when asked to build something "and raise a PR", "ship it", "open a PR", or to branch off main for a change.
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

## 4. Commit in the repo's style

Match `git log`: a sentence-case imperative subject with no trailing period, a blank line,
then prose paragraphs wrapped near 72 columns. The body says what changed for a reader
and why, not a list of files. Put unrelated fixes made along the way in a short "Also …"
paragraph, or in their own commit. Use a heredoc (`git commit -F -`) for the message.

## 5. Push and raise the PR

```bash
git push -u origin HEAD
gh pr create --base main --title "<the commit subject>" --body-file <file>
```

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

## 6. Hand back

Link the PR (with `link_pull_request` when that tool is available), then report the URL,
the branch, what was verified and what wasn't. Don't merge or deploy unless asked;
deploys are `pnpm infra:deploy:prod` from the root, which purges the edge cache itself.
