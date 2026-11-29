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
