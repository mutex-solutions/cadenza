#!/bin/bash
# Installs the key helper on a Mac, looks whether it does what it should, and removes it again.
#
#   CADENZA_TRY_ON_THIS_MAC=throw-away packaging/keyhelper/macos/try.sh
#
# ONLY for a virtual Mac that is thrown away afterwards, as those of the checks: it makes a user and an account, writes
# below /Library and starts services as root. It needs Go and sudo without a password. With Node and the packages of
# client/ (pnpm install) it also pairs the helper with a made-up server; without them it says that it left that out.
#
# What this can't show: a real restart of the Mac (it only starts the services in the worst order), sleep, FileVault, an
# update of macOS, Apple's check of a downloaded program's signature, and what somebody's own Mac has set differently. It
# sends no key either: the helper refuses a made-up service.
set -uo pipefail
cd "$(dirname "$0")/../../.." || exit 1

service=solutions.mutex.cadenza-keyhelper
recheck=solutions.mutex.cadenza-keyhelper-recheck
program=/Library/PrivilegedHelperTools/cadenza-keyhelper
daemons=/Library/LaunchDaemons
state=/var/db/cadenza-keyhelper
run=/var/db/cadenza-keyhelper-run
allowed=/etc/cadenza-keyhelper
account=_cadenza-keyhelper
other=cadenzatry # a user who is no administrator
me=$(id -un)
passed=0 failed=0 left_out=0

say() { printf '\n== %s\n' "$*"; }
pass() { passed=$((passed + 1)); echo "pass  $1"; }
fail() { failed=$((failed + 1)); echo "FAIL  $1${2:+: $2}"; }
is() { if [ "$2" = "$3" ]; then pass "$1"; else fail "$1" "it is \"$2\", want \"$3\""; fi; }
works() { # works <what> <command…>
  local what=$1 said
  shift
  if said=$("$@" 2>&1); then pass "$what"; else fail "$what" "$said"; fi
}
refused() { # refused <what> <words of the refusal> <command…>
  local what=$1 words=$2 said
  shift 2
  if said=$("$@" 2>&1); then fail "$what" "it was allowed"; elif [[ $said == *"$words"* ]]; then pass "$what"; else fail "$what" "$said"; fi
}
stop_here() {
  echo "try.sh: $1" >&2
  exit 2
}

[ "$(uname -s)" = Darwin ] || stop_here "this is no Mac"
[ "${CADENZA_TRY_ON_THIS_MAC:-}" = throw-away ] || stop_here "only for a virtual Mac that is thrown away: read the first lines of this file"
[ "$me" != root ] || stop_here "run it as the user whose agents would ask, not as root"
sudo -n true 2>/dev/null || stop_here "it needs sudo without a password"
command -v go >/dev/null || stop_here "it needs Go"
for there in "$program" "$daemons/$service.plist" "$daemons/$recheck.plist" "$state" "$run" "$allowed"; do
  ! sudo test -e "$there" || stop_here "$there is there already, and it isn't this script's to change"
done
for name in "$account" "$other"; do
  ! dscl . -read "/Users/$name" >/dev/null 2>&1 || stop_here "there is a user $name already"
done
! dscl . -read "/Groups/$account" >/dev/null 2>&1 || stop_here "there is a group $account already"

work=$(mktemp -d /tmp/cadenza-try.XXXXXX) || exit 1
tidy() { # what this script made, also when it was stopped in the middle
  trap - EXIT
  for one in "$service" "$recheck"; do sudo launchctl bootout "system/$one" 2>/dev/null; done
  # Written out in full: this runs as root.
  sudo rm -f /Library/PrivilegedHelperTools/cadenza-keyhelper
  sudo rm -f /Library/LaunchDaemons/solutions.mutex.cadenza-keyhelper.plist
  sudo rm -f /Library/LaunchDaemons/solutions.mutex.cadenza-keyhelper-recheck.plist
  sudo rm -rf /var/db/cadenza-keyhelper
  sudo rm -rf /var/db/cadenza-keyhelper-run
  sudo rm -rf /etc/cadenza-keyhelper
  sudo dscl . -delete /Users/cadenzatry 2>/dev/null
  sudo dscl . -delete /Users/_cadenza-keyhelper 2>/dev/null
  sudo dscl . -delete /Groups/_cadenza-keyhelper 2>/dev/null
  rm -f "$work/helper" "$work/pair.log"
  rmdir "$work"
}
trap tidy EXIT
trap 'exit 130' INT TERM

free_number() { # the first number between two that no user and no group has
  local n
  for n in $(seq "$1" "$2"); do
    if [ -z "$(dscl . -search /Users UniqueID "$n")$(dscl . -search /Groups PrimaryGroupID "$n")" ]; then
      echo "$n"
      return
    fi
  done
  stop_here "no free number for a user"
}
make_user() { # make_user <name> <number> <group>
  sudo dscl . -create "/Users/$1" && sudo dscl . -create "/Users/$1" UniqueID "$2" && sudo dscl . -create "/Users/$1" PrimaryGroupID "$3" &&
    sudo dscl . -create "/Users/$1" UserShell /usr/bin/false && sudo dscl . -create "/Users/$1" NFSHomeDirectory /var/empty &&
    sudo dscl . -create "/Users/$1" RealName "Cadenza key helper trial" && sudo dscl . -create "/Users/$1" Password '*'
}
rights() { sudo stat -f '%Sp %Su %Sg' "$1" 2>&1; }
hello() { # hello <user>: what the helper answers them; nothing when it doesn't
  # The line stays open: the helper gives up on somebody who goes, and its look may take three seconds.
  { printf '{"op":"hello"}\n'; sleep 4; } | sudo -n -u "$1" /usr/bin/nc -U "$run/control.sock" 2>/dev/null | head -n 1
}
word() { sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p"; } # word <name>: its value in a line of JSON
ask_root() {                                          # what root's job answers to a question, within the three seconds the helper waits
  local name
  name=$(LC_ALL=C tr -dc 'A-Z2-7' </dev/urandom | head -c 26)
  sudo -u "$account" touch "$run/recheck.d/$name" || return
  for _ in $(seq 30); do
    if [ -e "$run/checked.d/$name" ]; then
      word admin <"$run/checked.d/$name"
      return
    fi
    sleep 0.1
  done
  echo "no answer"
}
root_answers() { # root_answers <what>: any clear answer will do
  local said
  said=$(ask_root)
  case $said in yes | no | unknown) pass "$1 ($said)" ;; *) fail "$1" "$said" ;; esac
}
pid_of() { sudo launchctl print "system/$1" 2>/dev/null | awk '$1 == "pid" {print $3; exit}'; }
known() { if sudo launchctl print "system/$1" >/dev/null 2>&1; then echo yes; else echo no; fi; }

say "This Mac"
sw_vers
uname -m
id
ls -lde /Library
mine=""
case $(sudo -n -l 2>/dev/null) in *NOPASSWD* | *'!authenticate'*) mine=yes ;; esac

say "Install, as a package would"
go build -o "$work/helper" ./cmd/cadenza-keyhelper || stop_here "the helper can't be built"
number=$(free_number 350 499) || exit 2
{ sudo dscl . -create "/Groups/$account" && sudo dscl . -create "/Groups/$account" PrimaryGroupID "$number" &&
  make_user "$account" "$number" "$number" && sudo dscl . -create "/Users/$account" IsHidden 1; } || stop_here "the helper's account can't be made"
number=$(free_number 550 599) || exit 2
make_user "$other" "$number" 20 || stop_here "the other user can't be made"
[ -d /Library/PrivilegedHelperTools ] || sudo install -d -o root -g wheel -m 1755 /Library/PrivilegedHelperTools
{ sudo install -o root -g wheel -m 755 "$work/helper" "$program" &&
  sudo install -o root -g wheel -m 644 "packaging/keyhelper/macos/$service.plist" "packaging/keyhelper/recheck/macos/$recheck.plist" "$daemons/" &&
  sudo install -d -o "$account" -g "$account" -m 755 "$state"; } || stop_here "the files can't be installed"
for one in "$service" "$recheck"; do works "$one.plist can be read" plutil -lint "$daemons/$one.plist"; done
is "nothing runs before somebody is allowed" "$(known $service) $(known $recheck)" "no no"
refused "allow without root" "only root can do this" "$program" allow "$me"

say "Allow $me"
works "allow, right after the installation" sudo "$program" allow "$me"
is "launchd knows both services" "$(known $service) $(known $recheck)" "yes yes"
is "the folder" "$(rights "$run")" "drwxr-xr-x root wheel"
is "the folder of questions" "$(rights "$run/recheck.d")" "drwx------ $account $account"
is "the folder of answers" "$(rights "$run/checked.d")" "drwxr-xr-x root wheel"
socket=$(rights "$run/control.sock")
is "the socket is $me's alone" "${socket% *}" "srw------- $me"
said=$(hello "$me")
is "$me gets an answer" "$(echo "$said" | cut -c1-10)" '{"ok":true'
is "$other gets none" "$(hello "$other")" ""
pid=$(pid_of $service)
if [ -n "$pid" ]; then
  is "it runs under its own account" "$(ps -o uid= -p "$pid" | tr -d ' ')" "$(id -u "$account")"
  is "it has no network port" "$(sudo lsof -nP -a -p "$pid" -iTCP -sTCP:LISTEN 2>/dev/null)" ""
else
  fail "it runs"
fi
# launchd starts a job every ten seconds at most, unless it is told otherwise.
for i in 1 2 3 4 5; do root_answers "root's job answers in time, $i of 5"; done
if [ -n "$mine" ]; then
  is "$me needs no password for sudo, and the helper warns" "$(hello "$me" | word admin)" yes
else
  left_out=$((left_out + 1))
  echo "left out: whether the helper warns of $me, who needs a password for sudo"
fi

say "Pair it with a made-up server"
paired=""
if [ -d client/apps/web/node_modules/vite ] && command -v node >/dev/null && command -v npm >/dev/null; then
  if CADENZA_E2E_KEYS=1 CADENZA_E2E_KEYS_INSTALLED=$program go test -count=1 -v -run '^TestAnInstalledHelperIsPaired$' ./internal/e2e/keys >"$work/pair.log" 2>&1 &&
    grep -q '^--- PASS: TestAnInstalledHelperIsPaired' "$work/pair.log"; then
    pass "paired, and the eight words are the same on both sides"
    paired=yes
    is "the pairing can be read, the key can't" "$(rights "$state/pairing.json" | cut -c1-10) $(rights "$state/identity.key" | cut -c1-10)" "-rw-r--r-- -rw-------"
    refused "allow for another user" "it is paired for the user $me" sudo "$program" allow "$other"
  else
    fail "pairing"
    tail -n 40 "$work/pair.log"
  fi
else
  left_out=$((left_out + 1))
  echo "left out: pairing. It needs node, npm and pnpm install in client/"
fi
identity=$(hello "$me" | word helper)
still() { # still <after what>: it answers, and is the same helper with the same server
  local said
  said=$(hello "$me")
  is "$1: it answers" "$(echo "$said" | cut -c1-10)" '{"ok":true'
  is "$1: the same helper" "$(echo "$said" | word helper)" "$identity"
  [ -z "$paired" ] || case $said in *'"paired":true'*) pass "$1: still paired" ;; *) fail "$1: still paired" "$said" ;; esac
}

say "Restart the service"
before=$(pid_of $service)
works "launchd restarts it" sudo launchctl kickstart -k "system/$service"
still "restarted"
after=$(pid_of $service)
if [ -n "$after" ] && [ "$after" != "$before" ]; then
  pass "it is another process"
  sudo kill -9 "$after"
  still "killed"
else
  fail "it is another process" "\"$before\", then \"$after\""
fi

say "Start both in the worst order a restart of the Mac could have"
for one in "$service" "$recheck"; do
  sudo launchctl bootout "system/$one" 2>/dev/null
  for _ in $(seq 50); do
    [ "$(known "$one")" = yes ] || break
    sleep 0.2
  done
done
is "nothing of it lies where the start of a Mac empties" "$(sudo find /private/var/run /private/tmp -name '*cadenza-keyhelper*' 2>/dev/null)" ""
works "the helper first" sudo launchctl bootstrap system "$daemons/$service.plist"
works "root's job after it" sudo launchctl bootstrap system "$daemons/$recheck.plist"
still "worst order"
root_answers "worst order: root's job answers"

say "Reset, and allow $other, who is no administrator"
works "reset" sudo "$program" reset
works "allow $other" sudo "$program" allow "$other"
socket=$(rights "$run/control.sock")
is "the socket is $other's alone" "${socket% *}" "srw------- $other"
is "$me gets no answer any more" "$(hello "$me")" ""
is "no warning" "$(hello "$other" | word admin)" no
is "root's job says the same" "$(ask_root)" no
sudo chmod +a "group:everyone deny delete" "$program"
ls -le "$program"
is "an access list that only denies" "$(ask_root)" no
sudo chmod +a "user:$other allow write" "$program"
ls -le "$program"
is "an access list that allows" "$(ask_root)" unknown
sudo chmod -N "$program"
is "no access list" "$(ask_root)" no

say "Remove"
works "remove" sudo "$program" remove
is "launchd knows neither service" "$(known $service) $(known $recheck)" "no no"
is "no file is left" "$(sudo find /Library /private/etc /private/var/db /private/var/run /usr/local -name '*cadenza-keyhelper*' 2>/dev/null)" ""
is "nothing of it runs" "$(pgrep -f "$program")" ""
echo "By design the account $account stays; this script deletes it now. launchd also remembers that both were switched on:"
sudo launchctl print-disabled system | grep cadenza-keyhelper

say "$passed passed, $failed failed, $left_out left out"
tidy
[ "$failed" -eq 0 ]
