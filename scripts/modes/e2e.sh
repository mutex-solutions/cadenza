#!/bin/sh
# The Playwright suite against a running mode stack: the smoke spec and the
# mode's own specs (client/e2e/specs/modes/<mode>.spec.ts). Extra arguments go
# to Playwright, e.g. --headed or -g "passkey".
#
#   scripts/modes/e2e.sh local|public|hosted [playwright args...]
set -eu
. "$(dirname "$0")/lib.sh"

mode="${1:-}"
case "$mode" in local | public | hosted) ;; *) die "usage: scripts/modes/e2e.sh local|public|hosted [playwright args...]" ;; esac
shift
state="$modes_dir/$mode"
[ -f "$state/stack.json" ] || die "no $mode stack: run scripts/modes/$mode.sh first"
# The CLI (posting from the seeded machines) and node trust the hosted stack's local CA.
if [ -f "$state/ca-bundle.crt" ]; then
  export SSL_CERT_FILE="$state/ca-bundle.crt" NODE_EXTRA_CA_CERTS="$state/caddy-root.crt"
fi
cd "$root/client/e2e"
CADENZA_E2E_MODE="$mode" CADENZA_E2E_STACK="$state" CADENZA_E2E_TMP="$state/e2e" exec pnpm exec playwright test "$@"
