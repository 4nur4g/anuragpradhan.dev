#!/bin/sh
# Stops and removes the browser service and its tunnel (install.sh). The
# API falls back to Cloudflare Browser Rendering on its own.
#
#   sudo infra/mac-mini/uninstall.sh
set -eu
[ "$(id -u)" = 0 ] || { echo "Run it with sudo: sudo $0" >&2; exit 1; }
for label in dev.anuragpradhan.browser-tunnel dev.anuragpradhan.browserd; do
  launchctl bootout "system/$label" 2>/dev/null || true
  rm -f "/Library/LaunchDaemons/$label.plist"
done
rm -rf /usr/local/anuragpradhan-browserd
echo "Removed. Logs are left in /Library/Logs/anuragpradhan-browserd."
