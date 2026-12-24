# Shared by the mode scripts (local.sh, public.sh, hosted.sh, smoke.sh).
# Sourced, not run. Each mode keeps its state in $CADENZA_MODES_DIR/<mode>
# (default ~/.cache/cadenza-build/modes): the server's data and log, the
# paired machines' CLI configs, stack.json (ids), api_url and web_url, and
# credentials.env (secrets, mode 600). Nothing here prints a secret.
# shellcheck shell=sh disable=SC2086 # $curl_opts is a list of options

root=$(cd "$(dirname "$0")/../.." && pwd)
modes_dir="${CADENZA_MODES_DIR:-$HOME/.cache/cadenza-build/modes}"
server_bin="$root/bin/cadenza-server"
cli_bin="$root/bin/cadenza"
# Extra curl options, e.g. "--cacert <file>" for the hosted stack's local CA.
curl_opts="${curl_opts:-}"

say() { printf '== %s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

# state_dir <mode>: the mode's state folder, created.
state_dir() { mkdir -p "$modes_dir/$1" && printf '%s' "$modes_dir/$1"; }

# build: the web app embedded in the server, and the CLI (make web build).
# CADENZA_MODES_PREBUILT=1 reuses bin/ as it is.
build() {
  if [ "${CADENZA_MODES_PREBUILT:-}" = 1 ]; then
    [ -x "$server_bin" ] && [ -x "$cli_bin" ] || die "CADENZA_MODES_PREBUILT=1 but bin/ is empty: run make web build"
    return 0
  fi
  say "Build the web app, the server and the CLI (make web build)"
  (cd "$root" && make web build >"$modes_dir/build.log" 2>&1) || die "build failed, see $modes_dir/build.log"
}

# wait_healthy <url>: up to 60 s for /healthz.
wait_healthy() {
  for _ in $(seq 1 120); do
    curl -sf $curl_opts "$1/healthz" >/dev/null 2>&1 && return 0
    sleep 0.5
  done
  die "$1/healthz did not answer"
}

# start_server <state> <port>, with the CADENZA_* settings in the
# environment: runs bin/cadenza-server in the background, logs to
# <state>/server.log, remembers its pid.
start_server() {
  stop_server "$1"
  nohup "$server_bin" serve >"$1/server.log" 2>&1 &
  echo $! >"$1/server.pid"
  wait_healthy "http://127.0.0.1:$2"
}

# stop_server <state>: stops the server start_server ran, if it runs.
stop_server() {
  [ -f "$1/server.pid" ] || return 0
  pid=$(cat "$1/server.pid")
  if kill "$pid" 2>/dev/null; then
    for _ in $(seq 1 40); do kill -0 "$pid" 2>/dev/null || break; sleep 0.25; done
  fi
  rm -f "$1/server.pid"
}

# secret: a random value for a password.
secret() { head -c 18 /dev/urandom | base64 | tr -d '/+='; }

# put_cred <state> <KEY> <value>: sets one line of credentials.env (mode 600).
put_cred() {
  f="$1/credentials.env"
  (
    umask 077
    touch "$f"
    grep -v "^$2=" "$f" >"$f.new" || true
    printf '%s=%s\n' "$2" "$3" >>"$f.new"
    mv "$f.new" "$f"
  )
}

# get_cred <state> <KEY>: one value from credentials.env.
get_cred() { sed -n "s/^$2=//p" "$1/credentials.env" 2>/dev/null | head -1; }

# json_field <field>: reads JSON on stdin and prints one top-level field.
json_field() { python3 -I -c 'import json,sys; v=json.load(sys.stdin).get(sys.argv[1]); print("" if v is None else v)' "$1"; }

# setup_token: the latest first-run setup token in the server log on stdin.
setup_token() {
  grep -o 'cz_setup_[A-Za-z0-9_-]*' | tail -1 | grep . || die "no setup token in the server's log"
}

# owner_setup <state> [terms-version] [setup-token]: the first run's owner
# password (random, kept in credentials.env) and the session token it
# returns. A Public server needs the setup token from its log.
owner_setup() {
  password=$(get_cred "$1" OWNER_PASSWORD)
  [ -n "$password" ] || { password=$(secret); put_cred "$1" OWNER_PASSWORD "$password"; }
  body=$(python3 -I -c 'import json,sys; b={"password":sys.argv[1]}; sys.argv[2] and b.update(accept_terms=sys.argv[2]); sys.argv[3] and b.update(setup_token=sys.argv[3]); print(json.dumps(b))' "$password" "${2:-}" "${3:-}")
  out=$(printf '%s' "$body" | curl -sf $curl_opts -XPOST -H 'Content-Type: application/json' --data-binary @- \
    "$(cat "$1/api_url")/api/v1/auth/setup") || die "owner setup failed (already set up? run the clean command first)"
  put_cred "$1" OWNER_TOKEN "$(printf '%s' "$out" | json_field token)"
}

# api <state> <method> <path> [json]: one call as the owner; the answer on stdout.
api() {
  auth="Authorization: Bearer $(get_cred "$1" OWNER_TOKEN)"
  if [ -n "${4:-}" ]; then
    printf '%s' "$4" | curl -sf $curl_opts -X "$2" -H "$auth" -H 'Content-Type: application/json' --data-binary @- "$(cat "$1/api_url")$3"
  else
    curl -sf $curl_opts -X "$2" -H "$auth" "$(cat "$1/api_url")$3"
  fi
}

# seed <state>: the mock's scenario through the real CLI and API.
seed() {
  say "Seed: two machines, agent sessions, posts, questions, requests, uploads, canvases, a share"
  (cd "$root/client/e2e" && PATH="$root/bin:$PATH" node --experimental-transform-types --no-warnings src/modes/seed-stack.ts "$(cat "$1/api_url")" "$1")
}

# summary <state> <mode> [extra lines...]: where everything is. No secrets.
summary() {
  state=$1 mode=$2
  shift 2
  cat <<EOF

Cadenza $mode stack is up.
  Web app      $(cat "$state/web_url")
  API          $(cat "$state/api_url")
  Credentials  $state/credentials.env   (passwords and tokens, mode 600)
  Stack ids    $state/stack.json
  Server log   ${server_log:-$state/server.log}
EOF
  for line in "$@"; do printf '  %s\n' "$line"; done
  cat <<EOF

  Smoke        scripts/modes/smoke.sh $mode
  Playwright   scripts/modes/e2e.sh $mode
  Stop         scripts/modes/$mode.sh down    (keeps the data)
  Clean        scripts/modes/$mode.sh clean   (deletes the data)
EOF
}
