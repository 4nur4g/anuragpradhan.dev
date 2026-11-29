#!/bin/sh
# Installs, or updates, the browser service (backend/cmd/browserd) and its
# tunnel on the Mac Mini, as two launchd daemons that start at boot and run
# as you, not root. See infra/MAC-MINI.md.
#
#   sudo infra/mac-mini/install.sh
#
# Needs backend/.env.browserd, which a prod deploy with BROWSER_TUNNEL=on
# in infra/.env writes. Run it again after pulling to rebuild and restart.
set -eu

[ "$(id -u)" = 0 ] || { echo "Run it with sudo: sudo $0" >&2; exit 1; }
USER_NAME=${SUDO_USER:-}
[ -n "$USER_NAME" ] && [ "$USER_NAME" != root ] || { echo "Run it with sudo from your own account, not as root." >&2; exit 1; }
USER_HOME=$(dscl . -read "/Users/$USER_NAME" NFSHomeDirectory | awk '{print $2}')

REPO=$(cd "$(dirname "$0")/../.." && pwd)
ENV_SRC="$REPO/backend/.env.browserd"
DIR=/usr/local/anuragpradhan-browserd
LOGS=/Library/Logs/anuragpradhan-browserd
BROWSERD_LABEL=dev.anuragpradhan.browserd
TUNNEL_LABEL=dev.anuragpradhan.browser-tunnel

[ -f "$ENV_SRC" ] || { echo "No $ENV_SRC: deploy prod with BROWSER_TUNNEL=on in infra/.env first." >&2; exit 1; }
CLOUDFLARED=$(command -v cloudflared || true)
[ -n "$CLOUDFLARED" ] || CLOUDFLARED=/opt/homebrew/bin/cloudflared
[ -x "$CLOUDFLARED" ] || { echo "cloudflared isn't installed (brew install cloudflared)." >&2; exit 1; }
CHROME="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
[ -x "$CHROME" ] || { echo "Google Chrome isn't in /Applications." >&2; exit 1; }

echo "Building browserd…"
mkdir -p "$DIR" "$LOGS"
chown "$USER_NAME" "$DIR" "$LOGS"
chmod 700 "$DIR"
sudo -u "$USER_NAME" -H zsh -lc "cd '$REPO/backend' && go build -trimpath -o '$DIR/browserd.new' ./cmd/browserd"
mv "$DIR/browserd.new" "$DIR/browserd"

# The tunnel's token goes in a file of its own, so it's never on a command
# line where ps would show it.
umask 077
grep -v '^TUNNEL_TOKEN=' "$ENV_SRC" > "$DIR/browserd.env"
echo "CHROME_PATH=$CHROME" >> "$DIR/browserd.env"
sed -n 's/^TUNNEL_TOKEN=//p' "$ENV_SRC" | tr -d '\n' > "$DIR/tunnel-token"
[ -s "$DIR/tunnel-token" ] || { echo "No TUNNEL_TOKEN in $ENV_SRC." >&2; exit 1; }
chown "$USER_NAME" "$DIR/browserd.env" "$DIR/tunnel-token"

plist() { # label, then the program and its arguments
  label=$1; shift
  args=""
  for a in "$@"; do args="$args    <string>$a</string>
"; done
  cat > "/Library/LaunchDaemons/$label.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>$label</string>
  <key>ProgramArguments</key>
  <array>
$args  </array>
  <key>UserName</key><string>$USER_NAME</string>
  <key>EnvironmentVariables</key>
  <dict><key>HOME</key><string>$USER_HOME</string></dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>ThrottleInterval</key><integer>5</integer>
  <key>StandardOutPath</key><string>$LOGS/$label.log</string>
  <key>StandardErrorPath</key><string>$LOGS/$label.log</string>
</dict>
</plist>
PLIST
  chmod 644 "/Library/LaunchDaemons/$label.plist"
  launchctl bootout "system/$label" 2>/dev/null || true
  # bootout returns before the old job has gone; bootstrapping while it's
  # still there fails with "5: Input/output error".
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    launchctl print "system/$label" >/dev/null 2>&1 || break
    sleep 1
  done
  launchctl bootstrap system "/Library/LaunchDaemons/$label.plist"
}

plist "$BROWSERD_LABEL" "$DIR/browserd" -env "$DIR/browserd.env"
plist "$TUNNEL_LABEL" "$CLOUDFLARED" tunnel --no-autoupdate run --token-file "$DIR/tunnel-token"

printf "Waiting for browserd…"
for _ in 1 2 3 4 5 6 7 8 9 10; do
  if curl -fsS http://127.0.0.1:9223/healthz >/dev/null 2>&1; then
    echo " up."
    # A real page, so a Chrome that can't start under launchd shows now
    # and not on the first diagram.
    TOKEN=$(sed -n 's/^BROWSERD_TOKEN=//p' "$DIR/browserd.env")
    SITE=$(sed -n 's/^BROWSERD_ALLOWED=//p' "$DIR/browserd.env" | cut -d, -f1)
    printf "Loading %s in Chrome… " "$SITE"
    if curl -fsS -m 60 -X POST http://127.0.0.1:9223/content -H "Authorization: Bearer $TOKEN" \
        -d "{\"url\":\"$SITE/\",\"wait_for\":\"body\"}" -o /dev/null; then
      echo "ok."
    else
      echo "failed. See $LOGS/$BROWSERD_LABEL.log" >&2
      exit 1
    fi
    curl -fsS http://127.0.0.1:9223/healthz; echo
    echo "Logs: $LOGS"
    exit 0
  fi
  printf "."; sleep 1
done
echo " not answering. See $LOGS/$BROWSERD_LABEL.log" >&2
exit 1
