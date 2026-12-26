#!/usr/bin/env bash
# The Android app against the Local stack (scripts/modes/local.sh up first):
# boots the Pixel 6a emulator, installs the APK, has seeded machines post,
# ask and ask to read through the real CLI, starts a second empty server for
# "add a source" and, when a flow makes accounts, a Public one with emailed
# codes, then runs the Maestro flows in client/apps/mobile/e2e and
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
# pins it, is downloaded into the cache folder if it is not on PATH. Other
# phones and emulators may be connected: it uses the emulator that runs that
# AVD, or starts it; ANDROID_SERIAL names another emulator to use.
# scripts/test-modes-android.sh tests this script without a phone.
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
people_port="${CADENZA_MODES_PEOPLE_PORT:-$((port + 2))}"
smtp_port=$((people_port + 1))
mail_port=$((people_port + 2))
share_port="${CADENZA_MODES_SHARE_PORT:-$((port + 5))}"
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
    cd android && CADENZA_ALLOW_DEBUG_SIGNING=1 ./gradlew --init-script ../metro/function-names.gradle assembleRelease -PreactNativeArchitectures=x86_64 --no-daemon >>"$modes_dir/apk.log" 2>&1) ||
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

# avd_of <serial>: the AVD that emulator runs; nothing for a real phone or a device that isn't there.
avd_of() { "$adb" -s "$1" shell getprop ro.boot.qemu.avd_name 2>/dev/null | tr -d '\r' || true; }

# pick_running: sets serial to the emulator to use if it runs already. Other
# devices may be connected, and the flows clear the app and Chrome on theirs:
# only the emulator ANDROID_SERIAL names, or the one that runs $avd, will do.
pick_running() {
  serial="${ANDROID_SERIAL:-}"
  if [ -n "$serial" ]; then
    [ -n "$(avd_of "$serial")" ] || die "ANDROID_SERIAL: $serial is not a running emulator"
    return 0
  fi
  for s in $(emulators); do
    [ "$(avd_of "$s")" = "$avd" ] || continue
    [ -z "$serial" ] || die "$serial and $s both run $avd: name one with ANDROID_SERIAL"
    serial=$s
  done
}

# emulators: the serials of the emulators adb knows, also those still starting.
emulators() { "$adb" devices | sed -n 's/^\(emulator-[0-9]*\)[[:space:]].*/\1/p'; }

# boot: serial is the emulator to use, started if it doesn't run. adb and Maestro use no other from then on.
boot() {
  pick_running
  if [ -n "$serial" ]; then
    say "$serial is already running"
    export ANDROID_SERIAL="$serial"
    return
  fi
  taken=$(emulators)
  console=5554
  while grep -qx "emulator-$console" <<<"$taken"; do console=$((console + 2)); done
  export ANDROID_SERIAL="emulator-$console"
  serial=$ANDROID_SERIAL
  say "Boot the $avd emulator (headless) as $serial"
  sg kvm -c "'$sdk/emulator/emulator' -avd '$avd' -port $console -no-window -no-audio -no-snapshot-save -gpu swiftshader_indirect" \
    >"$modes_dir/emulator.log" 2>&1 &
  for _ in $(seq 1 300); do
    if [ "$("$adb" shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ]; then
      [ "$(avd_of "$serial")" = "$avd" ] || die "$serial does not run $avd"
      return 0
    fi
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

# shared_file: a file of this run in the phone's Downloads, for the flow that
# shares it, and the name of the phone's Files app (Google's or Android's own).
SHARED_FILE=""
files_app=""
shared_file() {
  SHARED_FILE="phone-share-$run.txt"
  "$adb" shell "echo 'Shared from the phone, run $run.' > /sdcard/Download/$SHARED_FILE"
  files_app=$("$adb" shell pm list packages documentsui | tr -d '\r' | sed -n 's/^package:\(com\.\(google\.\)\{0,1\}android\.documentsui\)$/\1/p')
}

# clean_up: what a run leaves behind goes: the other servers with their mail, the Fold's screen and the shared file.
clean_up() {
  stop_server "$second"
  if [ -n "$people" ]; then
    stop_server "$people"
    [ -z "$mail_pid" ] || kill "$mail_pid" 2>/dev/null || true
  fi
  [ -z "$share_host" ] || stop_server "$share_host"
  fold_off >/dev/null 2>&1 || true
  [ -z "$SHARED_FILE" ] || "$adb" shell "rm -f /sdcard/Download/$SHARED_FILE" || true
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
  PICTURES_TITLE="Phone pictures $run"
  python3 "$flows_dir/steps/pictures.py" make "$modes_dir/pictures"
  agent vm0 "phone-$run" claude-code post --new --title "$PICTURES_TITLE" --template design-review \
    --data "@$modes_dir/pictures/data.json" >/dev/null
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

# people_server: a Public server where anybody makes an account with an emailed
# code, for the flows about a new account's @name; its owner is @$PEOPLE_OWNER.
people=""
mail_pid=""
PEOPLE_OWNER=""
people_server() {
  people="$modes_dir/android-people"
  stop_server "$people"
  rm -rf "$people"
  mkdir -p "$people"
  (umask 077 && touch "$people/credentials.env")
  printf 'http://127.0.0.1:%s' "$people_port" >"$people/api_url"
  say "Start a third server (Public mode, open sign-up) on port $people_port, its mail on $smtp_port"
  python3 -I "$root/scripts/modes/mail-codes.py" "$smtp_port" "$mail_port" &
  mail_pid=$!
  CADENZA_MODE=public CADENZA_ADDR="0.0.0.0:$people_port" CADENZA_PUBLIC_URL="http://10.0.2.2:$people_port" \
    CADENZA_DATA_DIR="$people/data" CADENZA_DATABASE="sqlite:$people/data/cadenza.db" CADENZA_SIGNUP=open CADENZA_PEOPLE_FIELD=everybody \
    CADENZA_SMTP_URL="smtp://127.0.0.1:$smtp_port" CADENZA_SMTP_FROM=cadenza@localhost \
    start_server "$people" "$people_port"
  owner_setup "$people" "" "$(setup_token <"$people/server.log")"
  PEOPLE_OWNER="host.$tag"
  api "$people" POST /api/v1/people "{\"handle\":\"$PEOPLE_OWNER\",\"name\":\"Hanh Host\"}" >/dev/null
}

# needs_people <flow>: the flow makes accounts on the people server.
needs_people() { grep -q 'PEOPLE_URL' "$flows_dir/$1.yaml"; }

# connect_share_host: a Public server the Local one publishes pages on, for the flow that publishes; stopped on exit.
share_host=""
connect_share_host() {
  share_host="$modes_dir/android-share"
  stop_server "$share_host"
  rm -rf "$share_host"
  mkdir -p "$share_host"
  (umask 077 && touch "$share_host/credentials.env")
  printf 'http://127.0.0.1:%s' "$share_port" >"$share_host/api_url"
  say "Start a server for public pages (Public mode) on port $share_port"
  CADENZA_MODE=public CADENZA_ADDR="127.0.0.1:$share_port" CADENZA_PUBLIC_URL="http://127.0.0.1:$share_port" \
    CADENZA_DATA_DIR="$share_host/data" CADENZA_DATABASE="sqlite:$share_host/data/cadenza.db" \
    start_server "$share_host" "$share_port"
  # In a shell of its own: it sets $password, which the flows sign in with.
  (owner_setup "$share_host" "" "$(setup_token <"$share_host/server.log")")
  key=$(api "$share_host" POST /api/v1/host-keys '{"label":"Phone flows"}' | json_field key)
  api "$state" POST /api/v1/share-hosts "{\"name\":\"Pages\",\"url\":\"http://127.0.0.1:$share_port\",\"key\":\"$key\"}" >/dev/null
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
  MAESTRO_CLI_NO_ANALYTICS=1 "$mbin" --device "$serial" test "$flows_dir/$name.yaml" --debug-output "$dir" \
    -e SERVER_URL="http://10.0.2.2:$port" -e WEB_URL="http://10.0.2.2:$port" -e API_URL="http://127.0.0.1:$port" \
    -e PASSWORD="$password" -e OWNER_TOKEN="$token" \
    -e SECOND_URL="http://10.0.2.2:$second_port" -e SECOND_PASSWORD="$(get_cred "$second" OWNER_PASSWORD)" \
    -e SIGNIN_LINK="$signin_link" \
    -e THREAD_TITLE="$THREAD_TITLE" -e QUESTION="$QUESTION" -e CHOICE="$CHOICE" \
    -e REVIEW_TITLE="$REVIEW_TITLE" -e CHANGES_TITLE="$CHANGES_TITLE" \
    -e ACCESS_TITLE="$ACCESS_TITLE" -e MUTE_TITLE="$MUTE_TITLE" -e ACCESS_REASON="$ACCESS_REASON" \
    -e PICTURES_TITLE="$PICTURES_TITLE" \
    -e PEOPLE_URL="http://10.0.2.2:$people_port" -e PEOPLE_API="http://127.0.0.1:$people_port" \
    -e PEOPLE_TOKEN="$people_token" -e PEOPLE_OWNER="$PEOPLE_OWNER" -e MAIL_URL="http://127.0.0.1:$mail_port" -e TAG="$tag" \
    -e FILES_APP="$files_app" -e SHARED_FILE="$SHARED_FILE" \
    >"$dir/maestro.raw" 2>&1 || status=$?
  case "$name" in fold-*) fold_off ;; esac
  # Maestro echoes typed text; secrets are masked in what is kept.
  sed -e "s|$password|********|g" -e "s|$token|********|g" ${people_token:+-e "s|$people_token|********|g"} "$dir/maestro.raw" >"$dir/maestro.log"
  rm -f "$dir/maestro.raw"
  return $status
}

# check_answer: the agent's `cadenza wait` received the phone's answer.
check_answer() {
  wait "$wait_pid" || return 1
  [ "$(json_field status <"$modes_dir/phone-wait.json")" = answered ]
}

# in_front n: picture n is the one the phone shows.
in_front() {
  "$adb" exec-out screencap >"$out_dir/swipe-pictures/screen.raw"
  python3 "$flows_dir/steps/pictures.py" check "$1" "$out_dir/swipe-pictures/screen.raw"
}

# check_pictures: each of two swipes went one picture on.
check_pictures() {
  in_front 2 && MAESTRO_CLI_NO_ANALYTICS=1 "$mbin" --device "$serial" test "$flows_dir/steps/swipe-on.yaml" \
    >"$out_dir/swipe-pictures/again.log" 2>&1 && in_front 3
}

[ -n "$apk" ] || apk=$(build_apk)
mbin=$(find_maestro)
boot
say "Install $apk"
"$adb" install -r "$apk" >/dev/null
prepare_phone
fixtures
second_source
trap clean_up EXIT

password=$(get_cred "$state" OWNER_PASSWORD)
token=$(get_cred "$state" OWNER_TOKEN)
challenge=$(head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n')
signin_link="http://10.0.2.2:$port/signin?app_challenge=$challenge&app_redirect=cadenza%3A%2F%2Fsignin%3Fstate%3De2e"

if [ ${#picked[@]} -eq 0 ]; then mapfile -t picked < <(all_flows); fi
for name in "${picked[@]}"; do [ -f "$flows_dir/$name.yaml" ] || die "no flow $name in $flows_dir"; done
case " ${picked[*]} " in *' share-file '*) shared_file ;; esac
# Letters only, new for each run: part of the emails and @names the flows make.
tag=$(printf '%s' "$run" | tr 0-9 a-j)
people_token=""
for name in "${picked[@]}"; do
  if needs_people "$name"; then
    people_server
    people_token=$(get_cred "$people" OWNER_TOKEN)
    break
  fi
done
case " ${picked[*]} " in *' share-publish '*) connect_share_host ;; esac

wait_pid=""
passed=()
failed=()
for name in "${picked[@]}"; do
  say "Flow $name"
  ok=1
  # Started with its flow: the flows before it take longer than the wait's limit.
  if [ "$name" = answer-question ]; then
    agent vm0 "phone-$run" claude-code wait "$qid" --timeout 300s >"$modes_dir/phone-wait.json" 2>&1 &
    wait_pid=$!
  fi
  run_flow "$name" || ok=0
  if [ "$name" = answer-question ] && [ $ok = 1 ]; then check_answer || ok=0; fi
  if [ "$name" = swipe-pictures ] && [ $ok = 1 ]; then check_pictures || ok=0; fi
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
