#!/bin/sh
# End-to-end test of the Android app on a running emulator, with nothing faked:
# a real Cadenza server, the real cadenza CLI as the agent, the real APK, and
# Maestro flows tapping and swiping through the app as the owner.
#
#   scripts/android-e2e.sh path/to/app.apk
#
# Needs: the web app built into the server (make web: the phone gets the
# viewer of artifacts from there), a booted emulator (adb devices), Go,
# python3 and maestro on PATH
# (or MAESTRO=/path/to/maestro). Exits non-zero if any step fails.
set -eu

apk="${1:?usage: scripts/android-e2e.sh path/to/app.apk}"
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
port="${CADENZA_E2E_PORT:-18383}"
host_url="http://127.0.0.1:$port"
device_url="http://10.0.2.2:$port" # the host as the emulator sees it
password="maestro e2e password"
title="Maestro check $(date +%s)"
question="Ship the change?"
choice="Ship it"
maestro="${MAESTRO:-maestro}"
server_pid=""
wait_pid=""

cleanup() {
  [ -n "$wait_pid" ] && kill "$wait_pid" 2>/dev/null || true
  [ -n "$server_pid" ] && kill "$server_pid" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

step() { printf '\n== %s\n' "$1"; }

step "Build the server and the CLI"
(cd "$root" && CGO_ENABLED=0 go build -tags nodynamic -o "$work/cadenza-server" ./cmd/cadenza-server)
(cd "$root" && CGO_ENABLED=0 go build -tags nodynamic -o "$work/cadenza" ./cmd/cadenza)

step "Start a server (trial mode) on port $port"
# The startup banner on stdout contains the setup token. Only stderr is safe to show in CI.
CADENZA_DATA_DIR="$work/data" CADENZA_ADDR="0.0.0.0:$port" CADENZA_PUBLIC_URL="$device_url" \
  "$work/cadenza-server" >/dev/null 2>"$work/server.log" &
server_pid=$!
# curl's retry window does not bound the last attempt. Leave one second for it.
if ! curl -sf --retry 30 --retry-all-errors --retry-delay 1 --retry-max-time 29 --max-time 1 "$host_url/healthz" >/dev/null; then
  printf 'Android test server did not answer within 30 seconds at %s/healthz. Server log:\n' "$host_url" >&2
  cat "$work/server.log" >&2
  exit 1
fi
if ! curl -s --max-time 10 "$host_url/viewer/viewer.js" | grep -c CadenzaViewer >/dev/null; then
  echo 'This server has no viewer, so the phone cannot show an artifact. Run "make web" first.' >&2
  exit 1
fi
token=$(curl -sf -XPOST -H 'Content-Type: application/json' -d "{\"password\":\"$password\"}" "$host_url/api/v1/auth/setup" |
  python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])')

# The Maestro flow signs in to a Local source, not a Public account.
if [ -n "${CADENZA_E2E_WORLD:-}" ]; then
  step "Seed the Local world before the agent posts"
  (cd "$root" && CADENZA_OWNER_PASSWORD="$password" CGO_ENABLED=0 go run -tags nodynamic ./tools/mockdata seed \
    --server "$host_url" --world "$CADENZA_E2E_WORLD")
fi

step "Pair the CLI as an agent machine"
export CADENZA_OUTPUT=json CADENZA_CONFIG_DIR="$work/cfg" CADENZA_SESSION="maestro-e2e" CADENZA_SERVER="$host_url"
"$work/cadenza" login "$host_url" >"$work/login.out" 2>"$work/login.err" &
login_pid=$!
code=""
for _ in $(seq 1 50); do
  code=$(sed -n 's/.*Pairing code: \([^ ]*\).*/\1/p' "$work/login.err" | head -1)
  [ -n "$code" ] && break
  sleep 0.2
done
curl -sf -XPOST -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"code\":\"$code\",\"name\":\"e2e-agent\"}" "$host_url/api/v1/pair/approve" >/dev/null
wait "$login_pid"

step "The agent shows work and asks a question"
post=$("$work/cadenza" post --new --title "$title" --template ui-change \
  --data '{"summary":"Checked end to end by Maestro.","changes":["One button moved"]}' |
  python3 -c 'import json,sys; print(json.load(sys.stdin)["post"])')
# A question about the work just posted: it belongs to that version.
qid=$("$work/cadenza" ask "$question" --about "$post" --choice "$choice" --choice "Hold" --waiting |
  python3 -c 'import json,sys; print(json.load(sys.stdin)["question"])')
"$work/cadenza" wait "$qid" --timeout 300s >"$work/wait.out" 2>"$work/wait.err" &
wait_pid=$!

pictures_title="Swipe check $(date +%s)"
python3 "$root/client/apps/mobile/e2e/steps/pictures.py" make "$work/pictures"
"$work/cadenza" post --new --title "$pictures_title" --template design-review --data "@$work/pictures/data.json" >/dev/null

step "Install the app"
# A slow CI emulator sometimes shows "Pixel Launcher isn't responding" over the
# app, which hides the login screen from Maestro. Don't show such dialogs.
adb shell settings put global hide_error_dialogs 1 || true
adb install -r "$apk"

step "Run the Maestro flow (the owner answers on the phone)"
flow() {
  "$maestro" test "$root/client/apps/mobile/e2e/answer-question.yaml" \
    -e SERVER_URL="$device_url" -e PASSWORD="$password" -e THREAD_TITLE="$title" \
    -e QUESTION="$question" -e CHOICE="$choice"
}
# The CI emulator sometimes drops off adb ("device offline"); that is the
# runner, not the app, so reconnect and run the flow once more.
if ! flow; then
  grep -rqs "device offline" "$HOME/.maestro/tests" || exit 1
  echo "The emulator went offline; reconnecting and running the flow again."
  adb reconnect offline || true
  adb wait-for-device
  flow
fi

step "The agent's cadenza wait gets the answer"
if ! wait "$wait_pid"; then
  wait_pid=""
  echo "cadenza wait failed:"; cat "$work/wait.out" "$work/wait.err"; exit 1
fi
wait_pid=""
python3 - "$work/wait.out" "$choice" <<'PY'
import json, sys
out = json.load(open(sys.argv[1]))
assert out["status"] == "answered", out
assert out["answer"]["choice"] == sys.argv[2], out
print("answered with", repr(out["answer"]["choice"]))
PY

step "Quick swipes across a row of pictures"
"$maestro" test "$root/client/apps/mobile/e2e/swipe-pictures.yaml" \
  -e SERVER_URL="$device_url" -e PASSWORD="$password" -e PICTURES_TITLE="$pictures_title"
in_front() {
  adb exec-out screencap >"$work/screen.raw"
  python3 "$root/client/apps/mobile/e2e/steps/pictures.py" check "$1" "$work/screen.raw"
}
in_front 2
"$maestro" test "$root/client/apps/mobile/e2e/steps/swipe-on.yaml"
in_front 3
echo "\nPASS: the owner answered in the Android app and the agent received it."
