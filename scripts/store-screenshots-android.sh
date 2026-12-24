#!/usr/bin/env bash
# Google Play screenshots on a running emulator, against scripts/modes/local.sh.
#   scripts/store-screenshots-android.sh <app.apk> <output folder>
# Play refuses a picture whose long side is more than twice the short one, so
# the phone is 1080x2160.
set -uo pipefail
root=$(cd "$(dirname "$0")/.." && pwd); out=$2; mkdir -p "$out"
password=$(sed -n 's/^OWNER_PASSWORD=//p' "${CADENZA_MODES_DIR:-$HOME/.cache/cadenza-build/modes}/local/credentials.env")
echo "::add-mask::$password"
adb install -r "$1"
adb shell settings put global sysui_demo_allowed 1
demo() { adb shell am broadcast -a com.android.systemui.demo -e command "$@" >/dev/null; }
status=0
for d in "phone 1080x2160 420" "tablet 1600x2560 320"; do
  read -r name size dpi <<<"$d"
  adb shell wm size "$size"; adb shell wm density "$dpi"; sleep 5
  demo enter; demo clock -e hhmm 0941; demo battery -e level 100 -e plugged false; demo notifications -e visible false
  demo network -e wifi show -e level 4
  adb shell pm grant solutions.mutex.cadenza android.permission.POST_NOTIFICATIONS || true
  mkdir -p "$out/$name" "$out/work-$name"
  (cd "$out/work-$name" && maestro test -e SERVER_URL=http://10.0.2.2:18480 -e PASSWORD="$password" \
    "$root/client/apps/mobile/store/screenshots.yaml") || { status=1; adb exec-out screencap -p >"$out/$name/failed.png"; }
  find "$HOME/.maestro/tests" "$out/work-$name" "$root/client/apps/mobile/store" -name '[0-9]-*.png' -exec cp {} "$out/$name/" \; 2>/dev/null
  rm -rf "$out/work-$name" "$HOME/.maestro/tests"
  find "$root/client/apps/mobile/store" -name '[0-9]-*.png' -delete
done
ls -lR "$out"
exit $status
