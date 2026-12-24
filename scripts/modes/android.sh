#!/usr/bin/env bash
# The Android app against the Local stack (scripts/modes/local.sh up first):
# boots the Pixel 6a emulator, installs the APK, has seeded machines post,
# ask and ask to read through the real CLI, starts a second empty server for
# "add a source", then runs the Maestro flows in client/apps/mobile/e2e and
# prints PASS or FAIL for each.
#
#   scripts/modes/android.sh [app.apk] [flow ...]
#
# Flows are named by file name without .yaml (answer-question, fold-two-pane,
# ...); without names every flow runs except those tagged known-issue (an
# app gap with an open issue; name one to run it). fold-* flows run with the
# screen at 1768x2208, 320 dpi (884 dp wide, the Fold's inner screen), reset
# afterwards. answer-question also checks the agent's `cadenza wait` got the
# answer. Each flow's log and Maestro's screenshots go to
# $CADENZA_MODES_DIR/android/<flow>/.
#
# Without an APK it builds one like CI (expo prebuild, then gradlew
# assembleRelease for x86_64; a debug APK needs Metro running, so a release
# build is the one that works on its own). Needs the Android SDK
# (ANDROID_HOME, default ~/Android/Sdk), the AVD (CADENZA_AVD, default
# pixel6a) and KVM through the kvm group (`sg kvm`). Maestro 2.12.0, as CI
# pins it, is downloaded into the cache folder if it is not on PATH.
set -euo pipefail
. "$(dirname "$0")/lib.sh"

sdk="${ANDROID_HOME:-$HOME/Android/Sdk}"
export ANDROID_HOME="$sdk"
# The agents' answers are read as JSON.
export CADENZA_OUTPUT=json
avd="${CADENZA_AVD:-pixel6a}"
adb="$sdk/platform-tools/adb"
state="$modes_dir/local"
port="${CADENZA_MODES_LOCAL_PORT:-18480}"
second_port="${CADENZA_MODES_SECOND_PORT:-$((port + 1))}"
flows_dir="$root/client/apps/mobile/e2e"
out_dir="$modes_dir/android"
maestro_version=2.12.0
[ -f "$state/stack.json" ] || die "no local stack: run scripts/modes/local.sh first"

apk=""
picked=()
for a in "$@"; do
  case "$a" in
  *.apk) apk="$a" ;;
  *) picked+=("${a%.yaml}") ;;
  esac
done

build_apk() {
  say "Build the APK (expo prebuild + gradlew assembleRelease, x86_64)" >&2
  (cd "$root/client/apps/mobile" && CI=1 CADENZA_ALLOW_DEBUG_SIGNING=1 npx expo prebuild --platform android --no-install >"$modes_dir/apk.log" 2>&1 &&
    cd android && CADENZA_ALLOW_DEBUG_SIGNING=1 ./gradlew assembleRelease -PreactNativeArchitectures=x86_64 --no-daemon >>"$modes_dir/apk.log" 2>&1) ||
    die "APK build failed, see $modes_dir/apk.log"
  printf '%s' "$root/client/apps/mobile/android/app/build/outputs/apk/release/app-release.apk"
}

find_maestro() {
  if command -v maestro >/dev/null 2>&1; then command -v maestro; return; fi
  bin="$modes_dir/maestro/bin/maestro"
  if [ ! -x "$bin" ]; then
    say "Download Maestro $maestro_version" >&2
    curl -sSfL -o "$modes_dir/maestro.zip" \
      "https://github.com/mobile-dev-inc/maestro/releases/download/cli-$maestro_version/maestro.zip"
    unzip -qo "$modes_dir/maestro.zip" -d "$modes_dir"
  fi
  printf '%s' "$bin"
}

boot() {
  if "$adb" get-state >/dev/null 2>&1; then say "Emulator already running"; return; fi
  say "Boot the $avd emulator (headless)"
  sg kvm -c "'$sdk/emulator/emulator' -avd '$avd' -no-window -no-audio -no-snapshot-save -gpu swiftshader_indirect" \
    >"$modes_dir/emulator.log" 2>&1 &
  "$adb" wait-for-device
  for _ in $(seq 1 180); do
    [ "$("$adb" shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ] && return 0
    sleep 1
  done
  die "the emulator did not finish booting, see $modes_dir/emulator.log"
}

# prepare_phone: no "isn't responding" dialogs, and Chrome without its
# first-run screens (the consent flows sign in to the web app in Chrome).
prepare_phone() {
  "$adb" shell settings put global hide_error_dialogs 1 >/dev/null 2>&1 || true
  "$adb" shell am set-debug-app --persistent com.android.chrome >/dev/null 2>&1 || true
  "$adb" shell "echo '_ --disable-fre --no-default-browser-check --no-first-run' > /data/local/tmp/chrome-command-line" || true
}

# agent <machine> <session> <agent> <args...>: the real CLI as one seeded machine's session.
agent() {
  m="$state/machines/$1"
  mkdir -p "$m/code/phone/.git"
  printf '[remote "origin"]\n\turl = https://github.com/acme/phone.git\n' >"$m/code/phone/.git/config"
  (cd "$m/code/phone" && HOME="$m" CADENZA_CONFIG_DIR="$m/config" CADENZA_AGENT="$3" CADENZA_SESSION="$2" "$cli_bin" "${@:4}")
}

# post <title> [--review]: a new artifact from vm0's phone session; prints the CLI's answer (post, thread).
post() {
  agent vm0 "phone-$run" claude-code post --new --title "$1" --template release-notes \
    --data '{"version":"0.9.9","highlights":["Checked on the phone"]}' "${@:2}"
}

# fixtures: fresh artifacts for the flows that change what they touch.
fixtures() {
  say "Agents on vm0 and macbook post, ask and ask to read (real CLI)"
  run=$(date +%s)
  THREAD_TITLE="Phone check $run"
  QUESTION="Ship the phone build?"
  CHOICE="Ship it"
  REVIEW_TITLE="Phone review $run"
  CHANGES_TITLE="Phone changes $run"
  ACCESS_TITLE="Phone access $run"
  MUTE_TITLE="Phone mute $run"
  ACCESS_REASON="I need the release dates for the payments migration."
  about=$(post "$THREAD_TITLE" | json_field post)
  qid=$(agent vm0 "phone-$run" claude-code ask "$QUESTION" --choice "$CHOICE" --choice Hold --about "$about" | json_field question)
  post "$REVIEW_TITLE" --review >/dev/null
  post "$CHANGES_TITLE" --review >/dev/null
  for t in "$ACCESS_TITLE" "$MUTE_TITLE"; do
    id=$(post "$t" | json_field thread)
    # Outside the default level (same machine), so `cadenza open` asks the owner and waits (exit 2).
    code=0
    agent macbook "phone-mac-$run" codex open "$id" --reason "$ACCESS_REASON" >/dev/null 2>&1 || code=$?
    [ "$code" = 2 ] || die "cadenza open $id on macbook should wait for the owner (exit 2), got $code"
  done
}

# second_source: an empty Local server for "add a source", on its own data; stopped on exit.
second_source() {
  second="$modes_dir/android-second"
  stop_server "$second"
  rm -rf "$second"
  mkdir -p "$second"
  # get_cred reads it; under pipefail a missing file would stop the script.
  (umask 077 && touch "$second/credentials.env")
  printf 'http://127.0.0.1:%s' "$second_port" >"$second/api_url"
  say "Start a second server (Local mode) on port $second_port"
  CADENZA_MODE=local CADENZA_ADDR="0.0.0.0:$second_port" CADENZA_PUBLIC_URL="http://127.0.0.1:$second_port" \
    CADENZA_DATA_DIR="$second/data" CADENZA_DATABASE="sqlite:$second/data/cadenza.db" \
    start_server "$second" "$second_port"
  owner_setup "$second"
}

# all_flows: every flow file, without those tagged known-issue.
all_flows() {
  for f in "$flows_dir"/*.yaml; do
    grep -q '^  - known-issue$' "$f" && continue
    basename "$f" .yaml
  done
}

fold_on() {
  "$adb" shell wm size 1768x2208
  "$adb" shell wm density 320
}

fold_off() {
  "$adb" shell wm size reset
  "$adb" shell wm density reset
}

# run_flow <name>: one Maestro flow with every input; its log in $out_dir/<name>.
run_flow() {
  name=$1
  dir="$out_dir/$name"
  rm -rf "$dir"
  mkdir -p "$dir"
  case "$name" in fold-*) fold_on ;; esac
  status=0
  MAESTRO_CLI_NO_ANALYTICS=1 "$mbin" test "$flows_dir/$name.yaml" --debug-output "$dir" \
    -e SERVER_URL="http://10.0.2.2:$port" -e WEB_URL="http://10.0.2.2:$port" -e API_URL="http://127.0.0.1:$port" \
    -e PASSWORD="$password" -e OWNER_TOKEN="$token" \
    -e SECOND_URL="http://10.0.2.2:$second_port" -e SECOND_PASSWORD="$(get_cred "$second" OWNER_PASSWORD)" \
    -e SIGNIN_LINK="$signin_link" \
    -e THREAD_TITLE="$THREAD_TITLE" -e QUESTION="$QUESTION" -e CHOICE="$CHOICE" \
    -e REVIEW_TITLE="$REVIEW_TITLE" -e CHANGES_TITLE="$CHANGES_TITLE" \
    -e ACCESS_TITLE="$ACCESS_TITLE" -e MUTE_TITLE="$MUTE_TITLE" -e ACCESS_REASON="$ACCESS_REASON" \
    >"$dir/maestro.raw" 2>&1 || status=$?
  case "$name" in fold-*) fold_off ;; esac
  # Maestro echoes typed text; secrets are masked in what is kept.
  sed -e "s|$password|********|g" -e "s|$token|********|g" "$dir/maestro.raw" >"$dir/maestro.log"
  rm -f "$dir/maestro.raw"
  return $status
}

# check_answer: the agent's `cadenza wait` received the phone's answer.
check_answer() {
  wait "$wait_pid" || return 1
  [ "$(json_field status <"$modes_dir/phone-wait.json")" = answered ]
}

[ -n "$apk" ] || apk=$(build_apk)
mbin=$(find_maestro)
boot
say "Install $apk"
"$adb" install -r "$apk" >/dev/null
prepare_phone
fixtures
second_source
trap 'stop_server "$second"; fold_off >/dev/null 2>&1 || true' EXIT

password=$(get_cred "$state" OWNER_PASSWORD)
token=$(get_cred "$state" OWNER_TOKEN)
challenge=$(head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n')
signin_link="http://10.0.2.2:$port/signin?app_challenge=$challenge&app_redirect=cadenza%3A%2F%2Fsignin%3Fstate%3De2e"

if [ ${#picked[@]} -eq 0 ]; then mapfile -t picked < <(all_flows); fi
for name in "${picked[@]}"; do [ -f "$flows_dir/$name.yaml" ] || die "no flow $name in $flows_dir"; done

wait_pid=""
for name in "${picked[@]}"; do
  if [ "$name" = answer-question ]; then
    agent vm0 "phone-$run" claude-code wait "$qid" --timeout 300s >"$modes_dir/phone-wait.json" 2>&1 &
    wait_pid=$!
  fi
done

passed=()
failed=()
for name in "${picked[@]}"; do
  say "Flow $name"
  ok=1
  run_flow "$name" || ok=0
  if [ "$name" = answer-question ] && [ $ok = 1 ]; then check_answer || ok=0; fi
  if [ $ok = 1 ]; then
    passed+=("$name")
    printf 'PASS %s\n' "$name"
  else
    failed+=("$name")
    printf 'FAIL %s (see %s)\n' "$name" "$out_dir/$name/maestro.log"
  fi
done
[ -n "$wait_pid" ] && kill "$wait_pid" 2>/dev/null || true

say "${#passed[@]} passed, ${#failed[@]} failed"
for name in "${failed[@]}"; do printf '  FAIL %s\n' "$name"; done
[ ${#failed[@]} -eq 0 ]
