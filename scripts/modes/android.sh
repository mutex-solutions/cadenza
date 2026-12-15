#!/usr/bin/env bash
# The Android app against the Local stack (scripts/modes/local.sh up first):
# boots the Pixel 6a emulator, installs the APK, has a seeded machine post
# and ask through the real CLI, runs the Maestro flow in which the owner
# answers on the phone, and checks the agent's `cadenza wait` got the answer.
#
#   scripts/modes/android.sh [app.apk]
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
avd="${CADENZA_AVD:-pixel6a}"
adb="$sdk/platform-tools/adb"
state="$modes_dir/local"
port="${CADENZA_MODES_LOCAL_PORT:-18480}"
maestro_version=2.12.0
[ -f "$state/stack.json" ] || die "no local stack: run scripts/modes/local.sh first"

apk() {
  if [ -n "${1:-}" ]; then printf '%s' "$1"; return; fi
  say "Build the APK (expo prebuild + gradlew assembleRelease, x86_64)" >&2
  (cd "$root/web/apps/mobile" && CI=1 npx expo prebuild --platform android --no-install >"$modes_dir/apk.log" 2>&1 &&
    cd android && ./gradlew assembleRelease -PreactNativeArchitectures=x86_64 --no-daemon >>"$modes_dir/apk.log" 2>&1) ||
    die "APK build failed, see $modes_dir/apk.log"
  printf '%s' "$root/web/apps/mobile/android/app/build/outputs/apk/release/app-release.apk"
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

file=$(apk "${1:-}")
mbin=$(find_maestro)
boot
say "Install $file"
"$adb" shell settings put global hide_error_dialogs 1 >/dev/null 2>&1 || true
"$adb" install -r "$file" >/dev/null

say "An agent on vm0 posts and asks (real CLI)"
title="Phone check $(date +%s)"
question="Ship the phone build?"
choice="Ship it"
m="$state/machines/vm0"
mkdir -p "$m/code/phone/.git"
printf '[remote "origin"]\n\turl = https://github.com/acme/phone.git\n' >"$m/code/phone/.git/config"
agent() { (cd "$m/code/phone" && HOME="$m" CADENZA_CONFIG_DIR="$m/config" CADENZA_AGENT=claude-code CADENZA_SESSION=phone-e2e "$cli_bin" "$@"); }
agent post --new --title "$title" --template release-notes --data '{"version":"0.9.9","highlights":["Checked on the phone"]}' >"$modes_dir/phone-post.json"
thread=$(json_field thread <"$modes_dir/phone-post.json")
qid=$(agent ask "$question" --choice "$choice" --choice Hold --thread "$thread" | json_field question)
agent wait "$qid" --timeout 300s >"$modes_dir/phone-wait.json" 2>&1 &
wait_pid=$!

say "Maestro: the owner signs in on the phone and answers"
password=$(get_cred "$state" OWNER_PASSWORD)
# Maestro echoes typed text; the password is masked in what it prints.
MAESTRO_CLI_NO_ANALYTICS=1 "$mbin" test "$root/web/apps/mobile/e2e/answer-question.yaml" \
  -e SERVER_URL="http://10.0.2.2:$port" -e PASSWORD="$password" -e THREAD_TITLE="$title" \
  -e QUESTION="$question" -e CHOICE="$choice" 2>&1 | sed "s|$password|********|g"

wait "$wait_pid" || die "cadenza wait failed: $(cat "$modes_dir/phone-wait.json")"
[ "$(json_field status <"$modes_dir/phone-wait.json")" = answered ] || die "not answered: $(cat "$modes_dir/phone-wait.json")"
say "PASS: the owner answered on the phone and the agent got it"
