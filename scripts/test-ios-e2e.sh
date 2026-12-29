#!/bin/sh
# Tests scripts/ios-e2e.sh with a stand-in Xcode, server and Maestro: what a run keeps, that the server's password is
# never in it, and that a crash, an error in the app's log or a failed flow fails it. No Mac, no network, no real wait.
#   sh scripts/test-ios-e2e.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
export TEST_DIR="$t"
fails=0
fail() { printf 'FAIL: %s: %s\n' "$case" "$1" >&2; fails=$((fails + 1)); }
script() { cat >"$1" && chmod +x "$1"; }

mkdir -p "$t/bin" "$t/home/Library/Logs/DiagnosticReports" "$t/parts" "$t/Cadenza.app"
script "$t/bin/xcrun" <<'EOF'
#!/bin/sh
echo "xcrun $*" >>"$TEST_DIR/calls"
case "$*" in
'simctl list devices available -j')
  cat <<'JSON'
{"devices": {
  "com.apple.CoreSimulator.SimRuntime.iOS-9-3": [{"name": "iPhone 99", "udid": "OLD-IOS"}],
  "com.apple.CoreSimulator.SimRuntime.iOS-27-0": [{"name": "iPhone 17 Pro Max", "udid": "PRO"}, {"name": "iPhone 17", "udid": "GOOD"},
    {"name": "iPhone 16", "udid": "OLDER"}, {"name": "iPad Air", "udid": "PAD"}],
  "com.apple.CoreSimulator.SimRuntime.watchOS-27-0": [{"name": "Apple Watch", "udid": "WATCH"}]}}
JSON
  ;;
*bootstatus*) [ ! -e "$TEST_DIR/no-boot" ] || { echo 'the simulator is broken'; exit 1; } ;;
*screenshot*) for picture; do :; done; echo picture >"$picture" ;;
*'launchctl list') cat "$TEST_DIR/processes" ;;
*'log show'*) cat "$TEST_DIR/log" ;;
esac
EOF
script "$t/bin/killall" <<'EOF'
#!/bin/sh
echo "killall $*" >>"$TEST_DIR/calls"
[ -e "$TEST_DIR/for-good" ] || rm -f "$TEST_DIR/no-boot"
EOF
script "$t/bin/make" <<'EOF'
#!/bin/sh
echo "make $*" >>"$TEST_DIR/calls"
EOF
script "$t/bin/go" <<'EOF'
#!/bin/sh
while [ "$1" != -o ]; do shift; done
cp "$TEST_DIR/parts/mockdata" "$2"
EOF
script "$t/bin/curl" <<'EOF'
#!/bin/sh
while [ "$1" != -o ]; do shift; done
echo zip >"$2"
EOF
script "$t/bin/shasum" <<'EOF'
#!/bin/sh
read -r sum file
[ "${#sum}" = 64 ] && [ -s "$file" ] && [ ! -e "$TEST_DIR/wrong-sum" ]
EOF
script "$t/bin/unzip" <<'EOF'
#!/bin/sh
while [ "$1" != -d ]; do shift; done
mkdir -p "$2/maestro/bin"
cp "$TEST_DIR/parts/maestro" "$2/maestro/bin/maestro"
EOF
printf '#!/bin/sh\nexit 0\n' | script "$t/bin/sleep"
script "$t/parts/mockdata" <<'EOF'
#!/bin/sh
echo 'mockdata: seeding' >&2
[ ! -e "$TEST_DIR/no-server" ] || { echo 'the port is taken' >&2; exit 1; }
echo 'Owner password       pass-word-1'
echo 'Serving until Ctrl-C.'
echo "$$" >"$TEST_DIR/server-pid"
read -r _ <"$TEST_DIR/never"
EOF
# Maestro waits for the server like the app does, and writes the password where the real one does.
script "$t/parts/maestro" <<'EOF'
#!/bin/sh
echo "maestro $*" >>"$TEST_DIR/calls"
while [ "$1" != --test-output-dir ]; do shift; done
mkdir -p "$2/takeScreenshot"
echo picture >"$2/takeScreenshot/5-note.png"
echo '{"inputText": "pass-word-1"}' >"$2/commands.json"
[ ! -e "$TEST_DIR/crash" ] || echo report >"$HOME/Library/Logs/DiagnosticReports/Cadenza-new.ips"
[ ! -e "$TEST_DIR/flow-fails" ]
EOF
# On a drive that runs no programs the shell would go past the stand-ins to the real ones.
"$t/bin/make" 2>/dev/null || { echo "error: no program runs in $t; set TMPDIR to a folder where one does" >&2; exit 2; }
mkfifo "$t/never"
exec 8<>"$t/never" # held open, so the server waits

running='9134	0	UIKitApplication:solutions.mutex.cadenza[4b5e][rb-legacy]'
noise='2026-12-27 17:58:36.336 E  Cadenza[9134:ff21] [com.apple.corehaptics:hapi] Failed to read pattern library data: Error
2026-12-27 17:58:37.336 I  Cadenza[9134:ff21] [com.facebook.react.log:javascript] a warning'

# try <case> <sub-command>: sets rc. The marks in $t say what goes wrong.
try() {
  case=$1
  : >"$t/calls"
  rc=0
  if [ "$2" = prepare ]; then
    rm -rf "$t/work"
    set -- prepare "$t/work"
  else
    rm -rf "$t/work/keep" "$t/work/maestro-output" "$t/server-pid"
    set -- run "$t/work" "$t/Cadenza.app"
  fi
  env -u GITHUB_ACTIONS HOME="$t/home" PATH="$t/bin:$PATH" bash "$root/scripts/ios-e2e.sh" "$@" >"$t/out" 2>&1 || rc=$?
  if grep -rq 'pass-word-1' "$t/out" "$t/work/keep"; then fail "the password is in the output or in what is kept"; fi
  if [ -e "$t/server-pid" ] && kill -0 "$(cat "$t/server-pid")" 2>/dev/null; then fail "the server was left running"; fi
}
passed() { [ "$rc" = 0 ] || { fail "exit $rc"; cat "$t/out" >&2; }; }
# failed <words>: it failed and said why.
failed() {
  [ "$rc" != 0 ] || fail "it passed"
  grep -qF -- "$1" "$t/out" || { fail "it does not say: $1"; cat "$t/out" >&2; }
}
kept() { for f; do [ -s "$t/work/keep/$f" ] || fail "$f was not kept"; done; }
well() {
  printf '%s\n' "$running" >"$t/processes"
  printf '%s\n' "$noise" >"$t/log"
}
well

touch "$t/no-boot"
try "the simulator does not start" prepare
failed 'the simulator is broken'
rm "$t/no-boot"
touch "$t/wrong-sum"
try "Maestro is not the file it should be" prepare
failed 'get-maestro: failed'
rm "$t/wrong-sum"
try "everything gets ready" prepare
passed
[ "$(cat "$t/work/udid")" = GOOD ] || fail "it took the simulator $(cat "$t/work/udid")"

echo report >"$t/home/Library/Logs/DiagnosticReports/Cadenza-old.ips"
touch -t 202001010000 "$t/home/Library/Logs/DiagnosticReports/Cadenza-old.ips"
try "the app works" run
passed
kept end.png app.log server.log maestro/takeScreenshot/5-note.png maestro/commands.json
grep -q "simctl install GOOD $t/Cadenza.app" "$t/calls" || fail "the app was not installed"
grep -B1 "simctl install GOOD" "$t/calls" | grep -q "bootstatus GOOD -b" || fail "nobody looked whether the simulator still runs"
grep -q 'maestro --device GOOD test .*-e SERVER_URL=http://127.0.0.1:18480 .*/e2e/ios/start.yaml$' "$t/calls" || fail "Maestro did not run the flow"

touch "$t/no-boot"
try "the simulator service lost iOS during the build" run
passed
grep -q 'simctl runtime scan-and-mount' "$t/calls" || fail "iOS was not mounted again"
grep -q 'killall -9 com.apple.CoreSimulator.CoreSimulatorService' "$t/calls" || fail "the service was not started again"
touch "$t/no-boot" "$t/for-good"
try "the simulator is gone for good" run
failed 'The simulator does not start:'
if grep -q 'simctl install' "$t/calls"; then fail "it installed the app on nothing"; fi
rm "$t/no-boot" "$t/for-good"

touch "$t/flow-fails"
try "the flow fails" run
[ "$rc" != 0 ] || fail "it passed"
kept end.png app.log maestro/takeScreenshot/5-note.png
rm "$t/flow-fails"

touch "$t/crash"
try "the app crashes" run
failed 'the app crashed'
kept Cadenza-new.ips
rm "$t/crash" "$t/home/Library/Logs/DiagnosticReports/Cadenza-new.ips"

printf '%s\n' "$running" | sed 's/^9134/-/' >"$t/processes"
try "the app is gone at the end" run
failed 'the app is no longer running'
well

echo '2026-12-27 17:58:38.336 E  Cadenza[9134:ff21] [com.facebook.react.log:javascript] TypeError: undefined' >>"$t/log"
try "the app's code logs an error" run
failed 'TypeError: undefined'
well

echo 'log: could not open the log' >"$t/log"
try "the log can't be read" run
failed "the app's log could not be read"
well

touch "$t/no-server"
try "the server does not start" run
failed 'the port is taken'
if grep -q '^maestro' "$t/calls"; then fail "the flow ran without a server"; fi

[ "$fails" = 0 ] || exit 1
echo 'ok: scripts/ios-e2e.sh'
