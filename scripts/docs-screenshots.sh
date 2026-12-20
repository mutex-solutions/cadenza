#!/bin/sh
# Takes the docs' web screenshots (<page>-<what>.webp) from a seeded Local
# stack, with client/e2e/specs/docs/screenshots.spec.ts, into a folder you
# name: the user docs and their images live in the company site's repository.
#
#   scripts/docs-screenshots.sh <images-dir> [playwright args...]
#
# The stack lives in its own folder, $CADENZA_DOCS_SHOTS_DIR (default
# ~/.cache/cadenza-build/docs-screenshots), and is deleted and seeded again on
# every run. It deliberately ignores CADENZA_MODES_DIR, so it can never
# delete a stack you started with scripts/modes/. It listens on
# $CADENZA_DOCS_SHOTS_PORT (default 18495), away from the usual 18480; the
# first-run screenshot also starts a fresh server on port 18496. Phone
# screenshots need the emulator and are not taken here.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
[ $# -ge 1 ] || { echo "usage: scripts/docs-screenshots.sh <images-dir> [playwright args...]" >&2; exit 2; }
mkdir -p "$1"
images=$(cd "$1" && pwd)
shift
shots="${CADENZA_DOCS_SHOTS_DIR:-$HOME/.cache/cadenza-build/docs-screenshots}"
case "$shots" in
"" | / | "$HOME" | "$HOME/") echo "docs-screenshots: refusing to use $shots as the stack folder" >&2 && exit 1 ;;
esac
export CADENZA_MODES_DIR="$shots"
export CADENZA_MODES_LOCAL_PORT="${CADENZA_DOCS_SHOTS_PORT:-18495}"
state="$shots/local"

# A fresh stack each time, so every screenshot shows the same seeded data.
"$root/scripts/modes/local.sh" clean >/dev/null 2>&1 || true
"$root/scripts/modes/local.sh" up
cd "$root/client/e2e"
# Light, then dark (files ending in -dark): the docs show both.
for theme in light dark; do
  CADENZA_E2E_MODE=local CADENZA_E2E_STACK="$state" CADENZA_E2E_TMP="$state/e2e" CADENZA_E2E_THEME="$theme" \
    CADENZA_E2E_DOCS="$images" CADENZA_E2E_PREBUILT=1 pnpm exec playwright test "$@"
done
echo "Screenshots written to $images. Stop the stack with: CADENZA_MODES_DIR=$shots scripts/modes/local.sh down"
