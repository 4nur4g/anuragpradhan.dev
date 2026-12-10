#!/usr/bin/env bash
# Backs up every post (drafts included) from production into git, on the
# backup/posts branch. A weekly job on the Mac Mini runs it; see
# "Backing up posts to git" in the README and infra/MAC-MINI.md.
#
#   bash infra/mac-mini/backup-posts.sh      # or: pnpm posts:backup
#
# It works only in its own clone (BACKUP_REPO), never in the checkout you
# edit in, and makes that clone the first time. stdout is for the scheduler:
# nothing when no post changed, one line after a backup was pushed, or
# "Post backup FAILED: <step>" and the step's output, with a non-zero exit.
# Every run is also logged to ~/Library/Logs/anuragpradhan-backup.log.
#
#   BACKUP_REPO      the clone (default ~/Library/Application Support/anuragpradhan-backup/repo)
#   BACKUP_ENV_FILE  production credentials (default ~/Desktop/anuragpradhan/backend/.env.r2.production)
set -euo pipefail

export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin:$HOME/go/bin:$PATH"

REPO_URL=https://github.com/4nur4g/anuragpradhan.dev.git
BRANCH=backup/posts
REPO=${BACKUP_REPO:-"$HOME/Library/Application Support/anuragpradhan-backup/repo"}
ENV_FILE=${BACKUP_ENV_FILE:-"$HOME/Desktop/anuragpradhan/backend/.env.r2.production"}
LOG="$HOME/Library/Logs/anuragpradhan-backup.log"
# Written into the clone's .git when this script makes it. Without it, the
# directory is someone's working copy, and the script won't reset it.
MARKER=anuragpradhan-backup-clone

mkdir -p "$(dirname "$LOG")"
log() { printf '%s %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$*" >>"$LOG"; }

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

fail() { # step, output file
  log "FAILED: $1"
  echo "Post backup FAILED: $1"
  [ -s "${2:-}" ] && tail -n 20 "$2"
  exit 1
}

# step NAME COMMAND...: runs the command, logging its output, and fails the
# backup with that output if it fails.
step() {
  local name=$1 out="$TMP/step.out"
  shift
  log "$name"
  if ! "$@" >"$out" 2>&1; then
    cat "$out" >>"$LOG"
    fail "$name" "$out"
  fi
  cat "$out" >>"$LOG"
}

# Scheduled jobs have no SSH agent, so talk to GitHub over HTTPS with the
# GitHub CLI's login.
gitauth() { git -c credential.helper= -c 'credential.helper=!gh auth git-credential' "$@"; }

# Commits made here (the merge, the backup) shouldn't depend on a signing
# key or agent the scheduler can't reach. Use the configured author when
# there is one.
gitc() {
  if git config user.email >/dev/null; then
    git -c commit.gpgsign=false "$@"
  else
    git -c commit.gpgsign=false -c user.name="Post backup" -c user.email=backup@anuragpradhan.dev "$@"
  fi
}

log "start (repo: $REPO)"

if [ ! -e "$REPO" ]; then
  mkdir -p "$(dirname "$REPO")"
  step clone gitauth clone -q "$REPO_URL" "$REPO"
  touch "$REPO/.git/$MARKER"
fi
[ -f "$REPO/.git/$MARKER" ] || {
  echo "$REPO isn't a clone made by this script (no .git/$MARKER); refusing to touch it" >"$TMP/check.out"
  fail "check clone" "$TMP/check.out"
}
cd "$REPO"

# Nothing in this clone is anyone's work: drop whatever a failed run left
# (a half-done merge, pulled files never committed) so the pull doesn't
# mistake them for unpublished edits.
step reset sh -c 'git reset -q --hard && git clean -fdq'
step fetch gitauth fetch -q --prune origin

if git rev-parse -q --verify "refs/remotes/origin/$BRANCH" >/dev/null; then
  step checkout git checkout -q -B "$BRANCH" "origin/$BRANCH"
  step merge gitc merge -q --no-edit origin/main
else
  step checkout git checkout -q -B "$BRANCH" origin/main
fi

# Read the credentials with a time limit: a background job reading a file
# under ~/Desktop can wait forever on a macOS privacy prompt nobody sees.
read_env() {
  cat "$ENV_FILE" >"$TMP/env" &
  local pid=$! i
  for i in $(seq 1 30); do
    kill -0 "$pid" 2>/dev/null || break
    sleep 1
  done
  if kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null || true
    echo "reading $ENV_FILE took over 30s (blocked by macOS privacy settings?); move it out of ~/Desktop and set BACKUP_ENV_FILE"
    return 1
  fi
  wait "$pid" || { echo "can't read $ENV_FILE"; return 1; }
}
chmod 700 "$TMP"
step "read credentials" read_env
set -a
# shellcheck disable=SC1091
. "$TMP/env"
set +a
rm -f "$TMP/env"

step pull sh -c 'cd backend && go run ./cmd/publish --env production --pull-all --out ../posts'

step stage git add posts
if git diff --cached --quiet; then
  log "no changes"
  exit 0
fi
changed=$(git diff --cached --name-only | wc -l | tr -d ' ')
step commit gitc commit -q -m "Back up posts $(date +%F)"
step push gitauth push -q origin "$BRANCH"

msg="Backed up posts: $changed files changed, pushed $(git rev-parse --short HEAD) to $BRANCH"
log "$msg"
echo "$msg"
