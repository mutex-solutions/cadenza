#!/bin/sh
# Takes the docs' web screenshots (docs/images/<page>-<what>.webp) from the
# seeded Local stack, with client/e2e/specs/docs/screenshots.spec.ts.
#
#   scripts/docs-screenshots.sh [playwright args...]
#
# Starts its own Local stack under $CADENZA_MODES_DIR (default
# ~/.cache/cadenza-build/modes-docs) on $CADENZA_MODES_LOCAL_PORT (default
# 18495), so it never touches the stack another session runs on 18480. The
# first-run screenshot also starts a fresh server on port 18496. Phone
# screenshots need the emulator and are not taken here.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
export CADENZA_MODES_DIR="${CADENZA_MODES_DIR:-$HOME/.cache/cadenza-build/modes-docs}"
export CADENZA_MODES_LOCAL_PORT="${CADENZA_MODES_LOCAL_PORT:-18495}"
state="$CADENZA_MODES_DIR/local"

# A fresh stack each time, so every screenshot shows the same seeded data.
"$root/scripts/modes/local.sh" clean >/dev/null 2>&1 || true
"$root/scripts/modes/local.sh" up
mkdir -p "$root/docs/images"
cd "$root/client/e2e"
CADENZA_E2E_MODE=local CADENZA_E2E_STACK="$state" CADENZA_E2E_TMP="$state/e2e" \
  CADENZA_E2E_DOCS="$root/docs/images" CADENZA_E2E_PREBUILT=1 pnpm exec playwright test "$@"
echo "Screenshots written to docs/images. Stop the stack with: CADENZA_MODES_DIR=$CADENZA_MODES_DIR scripts/modes/local.sh down"
