#!/bin/sh
# Purges Cloudflare's cached pages after `alchemy deploy --stage prod`.
#
# Pages cached before a deploy link the old build's CSS and JS, which the new
# build no longer serves. Alchemy returns once Railway reports the new
# deployment live, so the first purge clears the old pages; the second, 30s
# later, clears any the old instance cached again while it shut down.
set -eu
cd "$(dirname "$0")/../backend"
go run ./cmd/publish --env production --purge-only
sleep 30
go run ./cmd/publish --env production --purge-only
