# The browser on the Mac Mini

The API loads some of the site's own pages in a browser: to draw the mermaid
diagrams of posts saved over MCP or with the CLI, and to print the resume to
PDF. It tries a browser of ours first, on the Mac Mini at home, and falls back
to Cloudflare Browser Rendering, whose free plan takes about one page every ten
seconds.

```
API (Railway) ── https://browser.anuragpradhan.dev ── Cloudflare Access ── tunnel ── Mac Mini
                                                      (service token)              cloudflared
                                                                                    → 127.0.0.1:9223
                                                                                    → browserd → Chrome
```

## What runs there

- **browserd** (`backend/cmd/browserd`, `backend/internal/browserd`): a small Go
  service around one headless Chrome. Chrome starts on the first request and
  closes after 30 minutes with none. Each page gets its own tab in a fresh
  browser context, at most two at once; a third gets 503 and the API keeps the
  job for a moment later. It listens on 127.0.0.1 only.
- **cloudflared**, running the tunnel `anuragpradhan.dev-browser`, which sends
  `browser.anuragpradhan.dev` to that port.

Both are launchd daemons in `/Library/LaunchDaemons`, so they start at boot,
before anyone logs in (the Mac Mini comes back on its own after a power cut).
They run as your user, not root. The machine's other tunnels are untouched.

## Who can reach it

Three checks, any one of which stops a stranger:

1. **Cloudflare Access** on `browser.anuragpradhan.dev` lets through only
   requests carrying the API's service token (`CF_ACCESS_CLIENT_ID` and
   `CF_ACCESS_CLIENT_SECRET` on `api`). Anything else gets a 403 from Cloudflare
   and never reaches the house.
2. **browserd's own token** (`BROWSERD_TOKEN` here, `BROWSER_TOKEN` on `api`).
3. **Only this site.** browserd loads only `https://anuragpradhan.dev` URLs, and
   Chrome runs behind a gate inside browserd (`internal/browserd/gate.go`): a
   proxy on loopback that connects to this site and refuses everything else.
   It sits below the page, at the network, so it covers fetches, images,
   redirects, workers and WebSockets alike, and Chrome's own calls home. So
   even with both tokens, it can't be pointed at the router or anything else
   on the home network.

No port is open on the router: the tunnel is a connection the Mac Mini makes
out to Cloudflare.

## Setting it up

1. In `infra/.env`, add `BROWSER_TUNNEL=on`.
2. Deploy prod (`pnpm infra:deploy:prod`). It creates the tunnel, its DNS
   record, the Access application and service token, gives `api` the four
   settings above, and writes `backend/.env.browserd` (the tunnel token and
   browserd's settings; gitignored).
3. On the Mac Mini, from the repo:

   ```sh
   sudo infra/mac-mini/install.sh
   ```

   It builds browserd, writes its settings to `/usr/local/anuragpradhan-browserd`
   (readable by you only), installs the two daemons, waits for browserd to
   answer, and loads the site's homepage through it, which proves Chrome
   starts under launchd.

Until step 3, the API just uses Cloudflare: a Mac Mini that isn't answering is
never an error.

## Updating

After pulling a change to browserd, run `sudo infra/mac-mini/install.sh` again.
It rebuilds and restarts both daemons.

## Checking on it

```sh
curl -s http://127.0.0.1:9223/healthz          # {"ok":true,"chrome":false,"active":0,"max":2}
tail -f /Library/Logs/anuragpradhan-browserd/*.log
sudo launchctl print system/dev.anuragpradhan.browserd | head
```

From outside, `curl -i https://browser.anuragpradhan.dev/healthz` should get
403 from Cloudflare Access: that's the guard working.

The API logs `mac mini browser failed; trying the fallback` each time it falls
back to Cloudflare. browserd logs `blocked a connection off the allowed
origins` for anything the gate refuses; Google hosts there are Chrome itself.

If the API's settings for it are incomplete (say, the Access secret is lost
from the deploy's state), the API logs `ignoring BROWSER_URL` and runs on
Cloudflare alone, rather than failing to start.

## Settings

`/usr/local/anuragpradhan-browserd/browserd.env`, from `backend/.env.browserd`:

| Setting | Default | |
|---|---|---|
| `BROWSERD_TOKEN` | (generated) | the API sends it |
| `BROWSERD_ALLOWED` | `https://anuragpradhan.dev` | origins it loads, comma-separated |
| `BROWSERD_ADDR` | `127.0.0.1:9223` | must be loopback |
| `BROWSERD_MAX` | `2` | pages at once |
| `BROWSERD_IDLE` | `30m` | how long Chrome stays open unused |
| `CHROME_PATH` | Google Chrome in /Applications | |

Chrome uses a couple of hundred MB while open and closes when idle.

## Turning it off

`sudo infra/mac-mini/uninstall.sh` stops and removes both daemons. To remove the
tunnel and Access application too, set `BROWSER_TUNNEL=off` and deploy.

## Backing up posts

The Mac Mini also backs up every post to git once a week:
`infra/mac-mini/backup-posts.sh` (`pnpm posts:backup`), run by a Hermes cron
job. It pulls every post with `publish --pull-all` and pushes them to the
`backup/posts` branch of the private repo
`https://github.com/4nur4g/anuragpradhan.dev-posts`. It's unrelated to browserd
and needs no sudo.

Drafts must never reach the public code repo, so the clone has two remotes,
which the script sets up again on every run: `code`, the public repo, fetched
for `main` only and with a push URL git refuses, and `origin`, the private
repo, fetched and pushed for `backup/posts` only. It merges `code/main` into
`backup/posts`, and checks right before pushing that `origin` pushes to the
private repo. A clone made before the move, whose `origin` was the code repo,
is switched over on its next run with nothing to do by hand.

It works only in its own clone, by default
`~/Library/Application Support/anuragpradhan-backup/repo` (`BACKUP_REPO`),
which it makes on the first run and marks as its own; it refuses any
directory it didn't make, so it can't reset the checkout you work in. It needs:

- **The GitHub CLI, signed in** (`gh auth login`) as an account that can read
  and write the private repo. Scheduled jobs have no SSH agent, so it fetches
  and pushes over HTTPS through `gh auth git-credential`.
- **Go**, to run the publisher (`/opt/homebrew/bin`, `/usr/local/go/bin` and
  `~/go/bin` are on its PATH).
- **The production credentials**, `backend/.env.r2.production` (written by a
  prod deploy), from `BACKUP_ENV_FILE`, by default the one in
  `~/Desktop/anuragpradhan`. A background job reading a file under
  `~/Desktop` can stall on a macOS privacy prompt nobody sees, so the script
  gives up after 30 seconds. If that happens, copy the file somewhere else
  (`install -m 600 ~/Desktop/anuragpradhan/backend/.env.r2.production
  ~/Library/Application\ Support/anuragpradhan-backup/env`) and point
  `BACKUP_ENV_FILE` at the copy; copy it again after a deploy that rotates them.

Its stdout is what the scheduler sends you: nothing when no post changed,
`Backed up posts: <n> files changed, pushed <sha> to backup/posts`, or
`Post backup FAILED: <step>` with the last 20 lines of that step. Every run is
logged to `~/Library/Logs/anuragpradhan-backup.log`.

To try a change to the script without touching GitHub, point it at local bare
repos: `BACKUP_CODE_URL` and `BACKUP_POSTS_URL` override the two URLs, and
`BACKUP_REPO` and `BACKUP_ENV_FILE` the clone and the credentials.
