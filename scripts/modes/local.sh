#!/bin/sh
# Local mode test stack: cadenza-server from this checkout, Local mode, on
# SQLite, with the web app embedded, seeded through the real CLI and API.
#
#   scripts/modes/local.sh [up]     build, start, seed, print the URLs
#   scripts/modes/local.sh down     stop the server (keeps the data)
#   scripts/modes/local.sh clean    stop and delete the data
#
# CADENZA_MODES_LOCAL_PORT (18480) moves the port. The server listens on
# 0.0.0.0 so an Android emulator reaches it at http://10.0.2.2:<port>.
set -eu
. "$(dirname "$0")/lib.sh"

mode=local
port="${CADENZA_MODES_LOCAL_PORT:-18480}"
state=$(state_dir $mode)

up() {
  [ ! -f "$state/stack.json" ] || die "already seeded: scripts/modes/local.sh clean first, or just start it again with: scripts/modes/local.sh start"
  build
  start
  owner_setup "$state"
  seed "$state"
  summary "$state" $mode "Emulator URL http://10.0.2.2:$port (scripts/modes/android.sh)"
}

# start: the server on its existing data (after down).
start() {
  say "Start cadenza-server (Local mode, SQLite) on port $port"
  printf 'http://127.0.0.1:%s' "$port" >"$state/api_url"
  printf 'http://127.0.0.1:%s' "$port" >"$state/web_url"
  CADENZA_MODE=local CADENZA_ADDR="0.0.0.0:$port" CADENZA_PUBLIC_URL="http://127.0.0.1:$port" \
    CADENZA_DATA_DIR="$state/data" CADENZA_DATABASE="sqlite:$state/data/cadenza.db" CADENZA_SHARE_HOSTS_LOOPBACK=1 \
    start_server "$state" "$port"
}

case "${1:-up}" in
up) up ;;
start) start && summary "$state" $mode ;;
down) stop_server "$state" && say "stopped (data kept in $state)" ;;
clean) stop_server "$state" && rm -rf "$state" && say "deleted $state" ;;
*) die "usage: scripts/modes/local.sh [up|start|down|clean]" ;;
esac
