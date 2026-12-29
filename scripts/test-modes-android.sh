#!/bin/sh
# Tests scripts/modes/android.sh with a stand-in adb, emulator, Maestro, server
# and CLI: which emulator it uses, and when the agent starts to wait. No
# phone, no network, no real wait. Linux only (the CI runner).
#   sh scripts/test-modes-android.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
export TEST_DIR="$t"
fails=0
fail() { printf 'FAIL: %s: %s\n' "$case" "$1" >&2; fails=$((fails + 1)); }
script() { cat >"$1" && chmod +x "$1"; }

# The runner in a repository of its own, so its bin/ holds the stand-ins.
mkdir -p "$t/repo/scripts/modes" "$t/repo/bin" "$t/repo/client/apps/mobile/e2e" "$t/bin" "$t/sdk/platform-tools" "$t/sdk/emulator"
cp "$root/scripts/modes/android.sh" "$root/scripts/modes/lib.sh" "$t/repo/scripts/modes/"
touch "$t/repo/client/apps/mobile/e2e/add-source.yaml" "$t/repo/client/apps/mobile/e2e/answer-question.yaml" \
  "$t/repo/client/apps/mobile/e2e/share-file.yaml"
echo '- inputText: PEOPLE_URL' >"$t/repo/client/apps/mobile/e2e/sign-up-name.yaml"
cat >"$t/repo/scripts/modes/mail-codes.py" <<'EOF2'
import os, sys
with open(os.environ["TEST_DIR"] + "/calls", "a") as calls:
    print("mail", *sys.argv[1:], file=calls)
EOF2

mkdir "$t/repo/client/apps/mobile/e2e/steps"
cp "$root/client/apps/mobile/e2e/steps/pictures.py" "$t/repo/client/apps/mobile/e2e/steps/"


# adb: $TEST_DIR/devices has a line "<serial> <avd>" for each device ("-" for a
# real phone). What changes a device goes to $TEST_DIR/calls, with its serial.
# $TEST_DIR/sdcard is the devices' storage.
script "$t/sdk/platform-tools/adb" <<'EOF2'
#!/bin/sh
serial=${ANDROID_SERIAL:-}
if [ "$1" = -s ]; then serial=$2; shift 2; fi
if [ "$1" = devices ]; then
  echo 'List of devices attached'
  while read -r s _; do printf '%s\tdevice\n' "$s"; done <"$TEST_DIR/devices"
  exit 0
fi
if [ -z "$serial" ]; then
  [ "$(wc -l <"$TEST_DIR/devices")" = 1 ] || { echo 'error: more than one device/emulator, or none' >&2; exit 1; }
  serial=$(cut -d' ' -f1 "$TEST_DIR/devices")
fi
avd=$(sed -n "s/^$serial //p" "$TEST_DIR/devices")
[ -n "$avd" ] || { echo "error: device '$serial' not found" >&2; exit 1; }
[ "$avd" != - ] || avd=
case "$*" in
get-state) echo device ;;
get-serialno) echo "$serial" ;;
wait-for-device) ;;
'shell getprop sys.boot_completed') echo 1 ;;
'shell getprop ro.boot.qemu.avd_name') echo "$avd" ;;
*)
  echo "adb $serial $*" >>"$TEST_DIR/calls"
  # The phone's /sdcard is a folder of the test. It knows the two commands for a shared file, and no other.
  case "$*" in *..*) ;;
  "shell echo '"*"' > /sdcard/Download/"*) text=${2#*\'} && echo "${text%%\'*}" >"$TEST_DIR/sdcard/Download/${2##*/}" ;;
  'shell rm -f /sdcard/Download/'*) rm -f "$TEST_DIR/sdcard/Download/${2##*/}" ;;
  esac ;;
esac
EOF2
script "$t/sdk/emulator/emulator" <<'EOF2'
#!/bin/sh
port=5554
while [ $# -gt 0 ]; do
  case "$1" in -avd) avd=$2 ;; -port) port=$2 ;; esac
  shift
done
echo "emulator-$port $avd" >>"$TEST_DIR/devices"
echo "started emulator-$port" >>"$TEST_DIR/calls"
echo up >"$TEST_DIR/booted"
EOF2
script "$t/bin/sg" <<'EOF2'
#!/bin/sh
# Only the command for the emulator, word by word but for the port. It starts the stand-in with words of its own.
port=${3##* -port }
port=${port%% *}
case "$port" in ''|*[!0-9]*) port=none ;; esac
emulator="$TEST_DIR/sdk/emulator/emulator"
if [ "$#:$1:$2" = 3:kvm:-c ] &&
  [ "$3" = "'$emulator' -avd 'pixel6a' -port $port -no-window -no-audio -no-snapshot-save -gpu swiftshader_indirect" ]; then
  exec "$emulator" -avd pixel6a -port "$port"
fi
echo "sg: a test does not run: $3" >&2
exit 1
EOF2
# The runner sleeps only while it waits for the emulator to boot, or for a server to stop.
script "$t/bin/sleep" <<'EOF2'
#!/bin/sh
grep -q ' pixel6a$' "$TEST_DIR/devices" || read -r _ <"$TEST_DIR/booted"
EOF2
script "$t/bin/curl" <<'EOF2'
#!/bin/sh
case "$*" in */auth/setup*) cat >/dev/null; echo '{"token":"t"}' ;; esac
EOF2
# Check the stand-in by path before the runner looks up programs on PATH.
"$t/bin/curl" 2>/dev/null || { echo "error: no program runs in $t; set TMPDIR to a folder where one does" >&2; exit 2; }
# Maestro: at add-source it looks whether the runner has a wait in the
# background (a bash of its own); at answer-question it answers once the agent waits.
script "$t/bin/maestro" <<'EOF2'
#!/bin/sh
echo "maestro $*" >>"$TEST_DIR/calls"
case "$*" in
*share-file.yaml*)
  name=$(echo "$*" | sed -n 's/.*SHARED_FILE=\([^ ]*\).*/\1/p')
  [ -s "$TEST_DIR/sdcard/Download/$name" ] || { echo "no file to share: $name"; exit 1; } ;;
*add-source.yaml*) if ps -o comm= --ppid "$PPID" | grep -q '^bash'; then echo 'early wait' >>"$TEST_DIR/calls"; fi ;;
*answer-question.yaml*) read -r _ <"$TEST_DIR/waiting"; echo yes >"$TEST_DIR/answer" ;;
esac
EOF2
script "$t/repo/bin/cadenza-server" <<'EOF2'
#!/bin/sh
echo "server $CADENZA_MODE sign-up ${CADENZA_SIGNUP:-}" >>"$TEST_DIR/calls"
echo 'token: cz_setup_abc'
read -r _ <"$TEST_DIR/never"
EOF2
script "$t/repo/bin/cadenza" <<'EOF2'
#!/bin/sh
case "$1" in
post) echo '{"post":"p1","thread":"t1"}' ;;
ask) echo '{"question":"q1"}' ;;
open) exit 2 ;;
wait) echo now >"$TEST_DIR/waiting"; read -r _ <"$TEST_DIR/answer"; echo '{"status":"answered"}' ;;
esac
EOF2
mkfifo "$t/booted" "$t/waiting" "$t/answer" "$t/never"
# Held open, so writing to one never waits for its reader.
exec 5<>"$t/booted" 6<>"$t/waiting" 7<>"$t/answer" 8<>"$t/never"

# run <case> <serial to ask for, or ""> <device line>...: the flows in $flows
# against those devices; sets rc.
flows="add-source answer-question"
run() {
  case=$1 want=$2
  shift 2
  : >"$t/devices"
  for d in "$@"; do echo "$d" >>"$t/devices"; done
  : >"$t/calls"
  rm -rf "$t/modes" "$t/sdcard"
  mkdir -p "$t/sdcard/Download"
  echo mine >"$t/sdcard/Download/phone-share-notes.txt"
  mkdir -p "$t/modes/local"
  echo '{}' >"$t/modes/local/stack.json"
  printf 'OWNER_PASSWORD=p\nOWNER_TOKEN=t\n' >"$t/modes/local/credentials.env"
  rc=0
  # shellcheck disable=SC2086 # one word per flow
  env -u CADENZA_AVD ANDROID_SERIAL="$want" PATH="$t/bin:$PATH" ANDROID_HOME="$t/sdk" CADENZA_MODES_DIR="$t/modes" \
    timeout 60 bash "$t/repo/scripts/modes/android.sh" app.apk $flows >"$t/out" 2>&1 || rc=$?
}
# only <serial>: the run passed, and touched that device alone.
only() {
  [ "$rc" = 0 ] || { fail "exit $rc"; cat "$t/out" >&2; }
  grep -q "^adb $1 install" "$t/calls" || fail "the app was not installed on $1"
  [ "$(grep -c "^maestro --device $1 test " "$t/calls")" = 2 ] || fail "Maestro was not told to use $1"
  [ "$(ls "$t/sdcard/Download")" = phone-share-notes.txt ] || fail "the phone's Downloads hold: $(ls "$t/sdcard/Download")"
  if grep '^adb ' "$t/calls" | grep -v "^adb $1 "; then fail "another device was changed"; fi
}
# refused <words>: the run stopped with those words before it changed anything.
refused() {
  [ "$rc" != 0 ] || fail "it ran"
  grep -qF -- "$1" "$t/out" || { fail "it does not say: $1"; cat "$t/out" >&2; }
  [ ! -s "$t/calls" ] || { fail "it changed a device"; cat "$t/calls" >&2; }
}

# The stand-in for sg starts nothing for another command.
case="sg"
: >"$t/devices"
: >"$t/calls"
boot="'$t/sdk/emulator/emulator' -avd 'pixel6a' -port 5554"
rest="-no-window -no-audio -no-snapshot-save -gpu swiftshader_indirect"
for wrong in "'$t/other/emulator' -avd 'pixel6a' -port 5554 $rest" "$boot $rest -wipe-data" "$boot $rest; : >'$t/ran'" "$boot $rest
: >'$t/ran'" "$boot; : >'$t/ran' $rest" "$boot
: >'$t/ran' $rest" "$boot \$(: >'$t/ran') $rest" "$boot"; do
  if "$t/bin/sg" kvm -c "$wrong" 2>/dev/null; then fail "it takes: $wrong"; fi
done
{ [ ! -s "$t/calls" ] && [ ! -e "$t/ran" ]; } || fail "a wrong command ran"

run "someone else's emulator is the only device" "" "emulator-5554 devapp"
only emulator-5556
grep -qx 'started emulator-5556' "$t/calls" || fail "it did not start its own emulator"
if grep -qx 'early wait' "$t/calls"; then fail "the agent waited before the flow that answers it"; fi

run "a phone is plugged in" "" "R5CT10 -"
only emulator-5554

run "its emulator runs beside another" "" "emulator-5554 devapp" "emulator-5558 pixel6a"
only emulator-5558
if grep -q '^started' "$t/calls"; then fail "it started a second emulator"; fi

run "two emulators have its name" "" "emulator-5554 pixel6a" "emulator-5558 pixel6a"
refused "name one with ANDROID_SERIAL"

run "the emulator to use is named" emulator-5558 "emulator-5554 pixel6a" "emulator-5558 mine"
only emulator-5558

run "the named device is a real phone" R5CT10 "R5CT10 -" "emulator-5554 pixel6a"
refused "R5CT10 is not a running emulator"

run "the named emulator is not there" emulator-5570 "emulator-5554 pixel6a"
refused "emulator-5570 is not a running emulator"

# Only the flow that shares a file puts one on the phone, and takes it away again.
flows="add-source answer-question"
run "no flow shares a file" "" "emulator-5554 pixel6a"
only emulator-5554
if grep -q /sdcard/ "$t/calls"; then fail "it touched the phone's files"; fi
flows="add-source share-file"
run "a flow shares a file" "" "emulator-5554 pixel6a"
only emulator-5554

# Only a flow that makes accounts starts the Public server and its mail.
if grep -q '^server public\|^mail ' "$t/calls"; then fail "it started the Public server for no flow"; fi
flows="add-source sign-up-name"
run "a flow makes an account" "" "emulator-5554 pixel6a"
only emulator-5554
grep -q 'add-source.yaml .* -e PASSWORD=p ' "$t/calls" || fail "the Public server changed the Local flow's password"
grep -qx 'server public sign-up open' "$t/calls" || fail "it did not start a Public server with open sign-up"
grep -q 'sign-up-name.yaml .*PEOPLE_URL=http://10.0.2.2:18482 .*PEOPLE_TOKEN=t .*TAG=[a-j]* ' "$t/calls" || fail "the flow was not told the Public server"
[ ! -e "$t/modes/android-people/server.pid" ] || fail "the Public server was left running"

# Independent sign-up flows must not spend each other's allowance for new accounts.
cp "$t/repo/client/apps/mobile/e2e/sign-up-name.yaml" "$t/repo/client/apps/mobile/e2e/sign-up-name-later.yaml"
flows="sign-up-name sign-up-name-later"
run "two flows make accounts" "" "emulator-5554 pixel6a"
only emulator-5554
[ "$(grep -c '^server public sign-up open' "$t/calls")" = 2 ] || fail "the sign-up flows shared one server"
[ ! -e "$t/modes/android-people/server.pid" ] || fail "the last Public server was left running"

[ "$fails" = 0 ] || exit 1
echo 'scripts/modes/android.sh: ok'
