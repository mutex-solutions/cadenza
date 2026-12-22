#!/bin/sh
# CLI and API smoke flows against a running mode stack (local.sh, public.sh
# or hosted.sh up first). Prints PASS or FAIL per step, exits non-zero if
# any failed. Uses a fresh machine each run, so it can run again and again.
#
#   scripts/modes/smoke.sh local|public|hosted
set -u
. "$(dirname "$0")/lib.sh"

mode="${1:-}"
case "$mode" in local | public | hosted) ;; *) die "usage: scripts/modes/smoke.sh local|public|hosted" ;; esac
state="$modes_dir/$mode"
[ -f "$state/stack.json" ] || die "no $mode stack: run scripts/modes/$mode.sh first"
if [ -f "$state/caddy-root.crt" ]; then
  curl_opts="--cacert $state/caddy-root.crt"
  export SSL_CERT_FILE="$state/ca-bundle.crt"
fi
url=$(cat "$state/api_url")
run="$state/smoke/$(date +%s)"
mkdir -p "$run/code/.git" "$run/home"
printf '[remote "origin"]\n\turl = https://github.com/acme/smoke.git\n' >"$run/code/.git/config"
export HOME="$run/home" CADENZA_CONFIG_DIR="$run/config" CADENZA_AGENT=claude-code CADENZA_OUTPUT=json CADENZA_SESSION="smoke-$(date +%s)"
passed=0 failed=0

# check <name> <command...>: runs one step quietly; its output goes to the run's log.
check() {
  name=$1
  shift
  if (cd "$run/code" && "$@") >>"$run/log" 2>&1; then
    printf 'PASS  %s\n' "$name"
    passed=$((passed + 1))
  else
    printf 'FAIL  %s   (see %s/log)\n' "$name" "$run"
    failed=$((failed + 1))
  fi
}

cli() { "$cli_bin" "$@"; }

step_pair() {
  cli login "$url" --name "smoke-$(date +%s)" --no-browser 2>"$run/login.err" &
  pid=$!
  code=""
  for _ in $(seq 1 50); do
    code=$(sed -n 's/.*Pairing code: \([^ ]*\).*/\1/p' "$run/login.err" | head -1)
    [ -n "$code" ] && break
    sleep 0.2
  done
  [ -n "$code" ] || return 1
  api "$state" POST /api/v1/pair/approve "{\"code\":\"$code\",\"name\":\"smoke machine\"}" >/dev/null
  wait "$pid"
}

step_post() {
  cli post --new --title "Smoke check $(date +%s)" --template release-notes \
    --data '{"version":"0.9.9","highlights":["Smoke run"],"changes":["Checked end to end"]}' >"$run/post.json"
  thread=$(json_field thread <"$run/post.json")
  [ -n "$thread" ]
}

step_ask() {
  cli ask "Ship the smoke build?" --why "The build is ready and needs your approval." \
    --choice Ship --choice Hold --thread "$(json_field thread <"$run/post.json")" >"$run/ask.json"
  [ -n "$(json_field question <"$run/ask.json")" ]
}

step_answer() {
  q=$(json_field question <"$run/ask.json")
  api "$state" POST "/api/v1/questions/$q/answer" '{"choice":"Ship"}' >/dev/null
  cli wait "$q" --timeout 20s >"$run/wait.json"
  [ "$(json_field status <"$run/wait.json")" = answered ]
}

step_list() {
  cli list >"$run/list.json"
  python3 -I -c 'import json,sys; d=json.load(open(sys.argv[1])); items=d.get("artifacts", d) if isinstance(d, dict) else d; assert len(items) > 0, d' "$run/list.json"
}

# An artifact outside the access level: open asks (exit 2), the owner allows
# the request, and open then prints it.
step_open_ask() {
  own=$(python3 -I -c 'import json,sys; print(json.load(open(sys.argv[1]))["own"]["u1"])' "$state/stack.json")
  cli open "$own" --reason "smoke: read the owner's notes" >"$run/open1.out" 2>&1
  [ $? -eq 2 ] || return 1
}

step_open_allow() {
  own=$(python3 -I -c 'import json,sys; print(json.load(open(sys.argv[1]))["own"]["u1"])' "$state/stack.json")
  req=$(api "$state" GET /api/v1/access-requests | python3 -I -c 'import json,sys; r=[x for x in json.load(sys.stdin)["requests"] if x["artifact_id"]==sys.argv[1]]; print(r[0]["id"])' "$own")
  api "$state" POST "/api/v1/access-requests/$req/decide" '{"decision":"allow"}' >/dev/null
  cli open "$own" >"$run/open2.out"
}

step_upload() {
  # A one-pixel PNG with a colour from the clock, so each run uploads new bytes.
  python3 -I -c 'import struct,sys,time,zlib
def chunk(t, d): return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d))
px = int(time.time()).to_bytes(4, "big")[1:]
png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 1, 1, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(b"\0" + px)) + chunk(b"IEND", b"")
open(sys.argv[1], "wb").write(png)' "$run/code/smoke.png"
  cli post --new --title "Smoke file $(date +%s)" "$run/code/smoke.png" >"$run/upload.json"
  python3 -I -c 'import json,sys; t=json.load(open(sys.argv[1]))["thread"]; open(sys.argv[2],"w").write(t)' "$run/upload.json" "$run/upload.id"
  cli open "$(cat "$run/upload.id")" >"$run/upload-open.out"
  # The CLI converts the image (to WebP); the saved file must match the stored hash.
  python3 -I -c 'import hashlib,json,os,sys
out = json.load(open(sys.argv[1])); f = out["post"]["attachments"][0]["file"]
path = os.path.join(sys.argv[2], ".cadenza", "artifacts", out["artifact"]["id"], f["name"])
assert hashlib.sha256(open(path, "rb").read()).hexdigest() == f["sha256"], path' "$run/upload-open.out" "$run/code"
}

step_delete() {
  id=$(cat "$run/upload.id")
  [ -n "$id" ] || return 1
  api "$state" DELETE "/api/v1/artifacts/$id" >/dev/null
  ! cli open "$id" >"$run/deleted.out" 2>&1
}

# backup and restore, into a scratch database so the running stack is untouched.
step_backup() {
  case "$mode" in
  local)
    CADENZA_DATA_DIR="$state/data" CADENZA_DATABASE="sqlite:$state/data/cadenza.db" "$server_bin" backup "$run/backup.tar.gz" &&
      CADENZA_DATA_DIR="$run/restore" CADENZA_DATABASE="sqlite:$run/restore/cadenza.db" "$server_bin" restore "$run/backup.tar.gz" &&
      [ -s "$run/restore/cadenza.db" ]
    ;;
  public)
    pg='postgres://cadenza:harness@127.0.0.1:15490'
    db="restore_$(date +%s)"
    docker compose -f "$root/deploy/test-modes/public/compose.yml" exec -T postgres createdb -U cadenza "$db" &&
      CADENZA_DATA_DIR="$state/data" CADENZA_DATABASE="$pg/cadenza?sslmode=disable" "$server_bin" backup "$run/backup.tar.gz" &&
      CADENZA_DATA_DIR="$run/restore" CADENZA_DATABASE="$pg/$db?sslmode=disable" "$server_bin" restore "$run/backup.tar.gz"
    ;;
  hosted)
    c="docker compose -p cadenza-modes-hosted -f $root/deploy/local-hosted/compose.yml"
    db="restore_$(date +%s)"
    $c exec -T cadenza /cadenza-server backup /data/smoke-backup.tar.gz &&
      $c exec -T postgres createdb -U cadenza "$db" &&
      $c run --rm --no-deps -T -e CADENZA_DATABASE="postgres://cadenza:rehearsal@postgres:5432/$db?sslmode=disable" \
        -e CADENZA_DATA_DIR=/tmp/restore cadenza restore /data/smoke-backup.tar.gz
    ;;
  esac
}

printf 'Smoke against the %s stack at %s\n' "$mode" "$url"
check "server is healthy" curl -sf $curl_opts "$url/healthz"
check "pair a CLI (cadenza login, owner approves)" step_pair
check "post a filled template" step_post
check "ask a question" step_ask
check "owner answers, cadenza wait gets it" step_answer
check "list artifacts at the access level" step_list
check "open outside the level asks the owner (exit 2)" step_open_ask
check "owner allows the request, open prints it" step_open_allow
check "upload a file and read it back" step_upload
check "owner deletes it, open fails" step_delete
check "backup, and restore into a fresh database" step_backup
printf '\n%d passed, %d failed (log: %s/log)\n' "$passed" "$failed" "$run"
[ "$failed" -eq 0 ]
