#!/bin/sh
# Hosted rehearsal test stack: deploy/local-hosted (the web app and the API
# on two HTTPS hostnames under Caddy's local CA, Postgres, terms set, Public
# mode with accounts), built
# from this checkout and seeded through the real CLI and API.
#
#   scripts/modes/hosted.sh [up]    build the images, start, seed, print the URLs
#   scripts/modes/hosted.sh start   start again on the kept data (after down)
#   scripts/modes/hosted.sh down    stop the containers (keeps the data)
#   scripts/modes/hosted.sh clean   stop and delete the data and volumes
#
# CADENZA_MODES_HOSTED_PORT (9443) is the HTTPS port; 443 is often taken.
# CADENZA_MODES_HOSTED_PROJECT names the compose project, for a second stack.
# Nothing is added to the system trust store: the scripts pass the CA to
# curl, node (NODE_EXTRA_CA_CERTS) and the CLI (SSL_CERT_FILE), and
# Playwright ignores certificate errors for this mode.
set -eu
. "$(dirname "$0")/lib.sh"

mode=hosted
port="${CADENZA_MODES_HOSTED_PORT:-9443}"
web="https://app.cadenza.localhost:$port"
apiurl="https://api.cadenza.localhost:$port"
compose="docker compose -p ${CADENZA_MODES_HOSTED_PROJECT:-cadenza-modes-hosted} -f $root/deploy/local-hosted/compose.yml"
export CADENZA_HTTPS_PORT="$port" CADENZA_HTTPS_PORT_SUFFIX=":$port"
state=$(state_dir $mode)
server_log="$compose logs cadenza"

up() {
  [ ! -f "$state/stack.json" ] || die "already seeded: scripts/modes/hosted.sh clean first, or scripts/modes/hosted.sh start"
  start
  terms=$(curl -sf $curl_opts "$apiurl/api/v1/version" | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["legal"].get("terms_version",""))')
  say "Owner setup, accepting terms $terms, with the setup token from the server's log"
  token=$($compose logs cadenza 2>/dev/null | grep -o 'cz_setup_[A-Za-z0-9_-]*' | tail -1)
  [ -n "$token" ] || die "no setup token in the server's log"
  prepare_seed
  owner_setup "$state" "$terms" "$token"
  # The CLI and node trust the local CA through these.
  SSL_CERT_FILE="$state/ca-bundle.crt" NODE_EXTRA_CA_CERTS="$state/caddy-root.crt" seed "$state"
  summary "$state" $mode \
    "Local CA     $state/caddy-root.crt   (curl --cacert; see deploy/local-hosted/README.md to trust it)" \
    "Metrics      $apiurl/metrics   (Bearer CADENZA_METRICS_TOKEN from deploy/local-hosted/compose.yml)"
}

# prepare_seed builds the host CLI and installs the client workspace dependencies
# the seeding script runs with. The container images do not provide either.
prepare_seed() {
  if [ "${CADENZA_MODES_PREBUILT:-}" = 1 ]; then
    [ -x "$cli_bin" ] || die "CADENZA_MODES_PREBUILT=1 but $cli_bin is missing: run make build"
  else
    say "Build the host CLI for seeding (make build)"
    (cd "$root" && make build >"$modes_dir/hosted-build.log" 2>&1) || die "host CLI build failed, see $modes_dir/hosted-build.log"
  fi
  say "Install the client workspace dependencies for seeding"
  (cd "$root/client" && pnpm install --frozen-lockfile >"$modes_dir/hosted-web-install.log" 2>&1) || die "workspace install failed, see $modes_dir/hosted-web-install.log"
}

# start: build and start the containers, then fetch Caddy's root CA.
start() {
  say "Build and start deploy/local-hosted on port $port (a few minutes the first time)"
  $compose up -d --build >"$modes_dir/hosted-up.log" 2>&1 || die "compose up failed, see $modes_dir/hosted-up.log"
  printf '%s' "$apiurl" >"$state/api_url"
  printf '%s' "$web" >"$state/web_url"
  for _ in $(seq 1 60); do
    $compose cp caddy:/data/caddy/pki/authorities/local/root.crt "$state/caddy-root.crt" >/dev/null 2>&1 && break
    sleep 1
  done
  [ -s "$state/caddy-root.crt" ] || die "Caddy's root CA did not appear"
  cat /etc/ssl/certs/ca-certificates.crt "$state/caddy-root.crt" >"$state/ca-bundle.crt"
  curl_opts="--cacert $state/caddy-root.crt"
  wait_healthy "$apiurl"
  # The browser checks compare with the resolved inputs, not another /version response.
  $compose config --format json | python3 -I -c '
import json, sys
env = json.load(sys.stdin)["services"]["cadenza"]["environment"]
json.dump({key.lower(): env["CADENZA_" + key] for key in ("TERMS_VERSION", "TERMS_URL", "PRIVACY_URL")}, sys.stdout)
' >"$state/legal.json"
}

curl_opts="--cacert $state/caddy-root.crt"
case "${1:-up}" in
up) up ;;
start) start && summary "$state" $mode ;;
down) $compose stop >/dev/null 2>&1 && say "stopped (data kept)" ;;
clean) $compose down -v >/dev/null 2>&1 && rm -rf "$state" && say "deleted $state and the volumes" ;;
*) die "usage: scripts/modes/hosted.sh [up|start|down|clean]" ;;
esac
