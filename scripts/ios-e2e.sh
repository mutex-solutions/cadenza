#!/usr/bin/env bash
# Starts the iPhone app in the simulator and uses it, against a real Cadenza server with the mock world "default"
# (client/apps/mobile/e2e/ios/start.yaml says what it does there). macOS only; .github/workflows/ios.yml runs it.
#
#   scripts/ios-e2e.sh prepare <folder>            # the server, Maestro and a started simulator, side by side
#   scripts/ios-e2e.sh run <folder> <Cadenza.app>  # installs the app, runs the flow, then looks for errors
#
# prepare needs nothing of the app, so it can run while Xcode builds. <folder>/keep holds what is worth looking at
# afterwards: pictures, Maestro's log, the app's log and crash reports, without the server's password. A run fails when
# the flow fails, the app crashed or is no longer running, or its code logged an error (console.error counts). A release
# build does not log a rejected promise nobody handled, so neither can this.
#
# Needs Xcode with an iOS simulator, Go, Node, pnpm, python3 and Java 17 or newer. The simulator keeps running
# afterwards. scripts/test-ios-e2e.sh tests this script without a Mac.
set -euo pipefail

maestro_version=2.12.0
maestro_sha256=a6044a84542f522f434c5dc3d609e60c7446d423f3ed1b2ae513f5c48663ec5e
app_id=solutions.mutex.cadenza
port="${CADENZA_E2E_PORT:-18480}"
root=$(cd "$(dirname "$0")/.." && pwd)

usage() { echo "usage: scripts/ios-e2e.sh prepare <folder> | run <folder> <Cadenza.app>" >&2; exit 2; }
say() { printf '== %s\n' "$1"; }

build_server() {
  cd "$root"
  make web
  CGO_ENABLED=0 go build -tags nodynamic -o "$dir/mockdata" ./tools/mockdata
}

get_maestro() {
  curl -sSfL --retry 3 -o "$dir/maestro.zip" \
    "https://github.com/mobile-dev-inc/maestro/releases/download/cli-$maestro_version/maestro.zip"
  echo "$maestro_sha256  $dir/maestro.zip" | shasum -a 256 -c -
  unzip -qo "$dir/maestro.zip" -d "$dir"
}

# The newest plain iPhone (17, not 17 Pro Max) on the newest iOS that Xcode has.
start_simulator() {
  xcrun simctl list devices available -j | python3 -c '
import json, re, sys
found = []
for runtime, devices in json.load(sys.stdin)["devices"].items():
    if ".iOS-" not in runtime:
        continue
    ios = [int(n) for n in re.findall(r"\d+", runtime.split(".iOS-")[1])]
    for d in devices:
        if re.fullmatch(r"iPhone \d+", d["name"]):
            found.append((ios, int(d["name"].split()[1]), d["udid"]))
if not found:
    sys.exit("Xcode has no iPhone simulator.")
print(max(found)[2])' >"$dir/udid"
  # Fails when it runs already; bootstatus says whether it does.
  xcrun simctl boot "$(cat "$dir/udid")" || true
  xcrun simctl bootstatus "$(cat "$dir/udid")" -b
}

# The app was built since the simulator started. Meanwhile it may have shut down, and macOS may have tidied up its copies
# of iOS and mounted none of them again.
still_running() {
  for try in 1 2 3; do
    if [ "$try" = 1 ]; then
      xcrun simctl bootstatus "$udid" -b && return
    else
      start_simulator && return
    fi
    xcrun simctl runtime list || true
    xcrun simctl runtime scan-and-mount || true
    killall -9 com.apple.CoreSimulator.CoreSimulatorService || true
    sleep 10
  done >>"$dir/keep/start-simulator.log" 2>&1
  echo "The simulator does not start:" >&2
  tail -n 40 "$dir/keep/start-simulator.log" >&2
  return 1
}

prepare() {
  build_server >"$dir/keep/build-server.log" 2>&1 & server=$!
  get_maestro >"$dir/keep/get-maestro.log" 2>&1 & maestro=$!
  start_simulator >"$dir/keep/start-simulator.log" 2>&1 & simulator=$!
  failed=0
  for part in "build-server $server" "get-maestro $maestro" "start-simulator $simulator"; do
    if wait "${part#* }"; then
      say "${part% *}: done"
    else
      failed=1
      say "${part% *}: failed"
      tail -n 60 "$dir/keep/${part% *}.log"
    fi
  done
  return "$failed"
}

problem() {
  echo "FAILED: $1" >&2
  failed=1
}

# Runs however the run ends, so that a failed or stopped one can be looked at too.
finish() {
  failed=$?
  trap - EXIT
  trap '' INT TERM
  set +e
  if [ -n "$installed" ]; then
    look_for_errors
  fi
  if [ -n "$server_pid" ]; then
    kill "$server_pid" 2>/dev/null
    wait "$server_pid" 2>/dev/null
  fi
  cp "$dir/server.log" "$dir/keep/" 2>/dev/null
  cp -R "$dir/maestro-output" "$dir/keep/maestro" 2>/dev/null
  if [ -n "$password" ]; then
    PASSWORD="$password" python3 - "$dir/keep" <<'PY' || problem "the password could not be taken out of what is kept"
import os, pathlib, sys
password = os.environ["PASSWORD"].encode()
for path in pathlib.Path(sys.argv[1]).rglob("*"):
    if path.is_file():
        held = path.read_bytes()
        if password in held:
            path.write_bytes(held.replace(password, b"********"))
PY
  fi
  if [ "$failed" = 0 ]; then
    echo "PASS: the app started, signed in, and opened a question, a web page and a note."
  fi
  exit "$failed"
}

look_for_errors() {
  xcrun simctl io "$udid" screenshot "$dir/keep/end.png" >/dev/null 2>&1
  # A process that ended keeps its line for a while, with "-" for its number.
  xcrun simctl spawn "$udid" launchctl list >"$dir/processes"
  grep -qE "^[0-9]+[[:space:]].*UIKitApplication:$app_id\[" "$dir/processes" || problem "the app is no longer running"

  find "$HOME/Library/Logs/DiagnosticReports" -name 'Cadenza*' -type f -newer "$dir/started" -exec cp {} "$dir/keep/" \; -print \
    >"$dir/crashes" 2>/dev/null
  if [ -s "$dir/crashes" ]; then
    problem "the app crashed; the reports are kept:"
    cat "$dir/crashes" >&2
  fi

  log="$dir/keep/app.log"
  xcrun simctl spawn "$udid" log show --start "$since" --info --style compact \
    --predicate 'process == "Cadenza" AND (messageType >= 16 OR subsystem == "com.facebook.react.log")' >"$log" 2>&1
  # iOS itself logs errors in every run, so a log without a line of the app was not read.
  grep -q ' Cadenza\[' "$log" || problem "the app's log could not be read"
  # Only what the app's own code and React Native say: E is an error, F a fault.
  if grep -E '^[^ ]+ [^ ]+ +[EF] .*\[com\.facebook\.react\.log:|Terminating app due to uncaught exception|A screen failed to draw' \
    "$log" >"$dir/errors"; then
    problem "the app logged errors:"
    head -n 40 "$dir/errors" | cut -c1-1000 >&2
  fi
}

run() {
  app=$1
  installed="" password="" server_pid=""
  udid=$(cat "$dir/udid")
  touch "$dir/started"
  since=$(date '+%Y-%m-%d %H:%M:%S')
  trap finish EXIT
  trap 'exit 130' INT TERM

  say "Start a server with the mock world"
  "$dir/mockdata" serve --addr "127.0.0.1:$port" >"$dir/server.out" 2>"$dir/server.log" &
  server_pid=$!
  for _ in $(seq 1 120); do
    if grep -q '^Serving until' "$dir/server.out"; then break; fi
    kill -0 "$server_pid" 2>/dev/null || break
    sleep 1
  done
  password=$(sed -n 's/^Owner password  *//p' "$dir/server.out")
  if [ -z "$password" ] || ! grep -q '^Serving until' "$dir/server.out"; then
    echo "The test server did not start:" >&2
    cat "$dir/server.log" >&2
    exit 1
  fi
  [ -z "${GITHUB_ACTIONS:-}" ] || echo "::add-mask::$password"

  say "Install the app"
  still_running
  udid=$(cat "$dir/udid")
  xcrun simctl install "$udid" "$app"
  installed=1

  say "Run the flow"
  # Maestro's first start puts its own test app on the simulator, which is slow on a new machine.
  MAESTRO_CLI_NO_ANALYTICS=1 MAESTRO_DRIVER_STARTUP_TIMEOUT=300000 "$dir/maestro/bin/maestro" --device "$udid" test \
    --test-output-dir "$dir/maestro-output" -e SERVER_URL="http://127.0.0.1:$port" -e PASSWORD="$password" \
    "$root/client/apps/mobile/e2e/ios/start.yaml"
}

[ $# -ge 2 ] || usage
mkdir -p "$2/keep"
dir=$(cd "$2" && pwd)
case "$1 $#" in
"prepare 2") prepare ;;
"run 3") run "$3" ;;
*) usage ;;
esac
