#!/bin/sh
# Tests scripts/test-guard.sh: how it compares a printed line with the words a
# test expects, what its stand-ins refuse, and that a test of a changed
# installer notices the change and runs none of what it prints.
#   sh scripts/test-guard-test.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
# shellcheck source=scripts/test-guard.sh
. "$root/scripts/test-guard.sh"
all=$(cd "$(mktemp -d)" && pwd -P)
trap 'rm -rf "$all"' EXIT
fails=0
fail() { printf 'FAIL: %s\n' "$1" >&2; fails=$((fails + 1)); }

# $t is the test's folder; $all/outside stands for the rest of the computer.
t="$all/own"
mkdir "$t" "$t/in it's" "$all/outside" "$all/bin"
/bin/chmod 777 "$all/outside"
echo mine >"$all/outside/file"
/bin/chmod 666 "$all/outside/file"
ln -s "$all/outside" "$t/way out"
ln -s "$all/outside/file" "$t/file out"
rights() { find "$all/outside" -exec ls -ldn {} + | awk '{ print $1, $3, $4 }'; }
before=$(rights)
# The programs that would really do it, if the stand-ins did not come first.
for name in sudo doas su pkexec run0; do printf '#!/bin/sh\necho "%s $*" >>"%s/called"\n' "$name" "$all" >"$all/bin/$name"; done
/bin/chmod +x "$all/bin"/*
PATH="$all/bin:$PATH"

# 1. As root only in a container. $all/root is an id that says root.
mkdir "$all/root"
printf '#!/bin/sh\necho 0\n' >"$all/root/id"
/bin/chmod +x "$all/root/id"
if [ -e /.dockerenv ] || [ -e /run/.containerenv ]; then
  echo "not tested: root outside a container (this is one)"
else
  mkdir "$all/temporary"
  for name in guard-test install install-server install-docker install-docker-folder; do
    code=0
    PATH="$all/root:$PATH" TMPDIR="$all/temporary" sh "$root/scripts/test-$name.sh" >"$all/out" 2>&1 || code=$?
    [ "$code" = 2 ] || fail "test-$name.sh as root: it ended with $code"
    [ "$(cat "$all/out")" = "error: as root these tests run only in a container (docker, podman)" ] || fail "test-$name.sh as root: $(cat "$all/out")"
    [ -z "$(ls -A "$all/temporary")" ] || fail "test-$name.sh as root made something"
  done
fi

guard "$t"

# 2. The lines the installers print, and the words sh reads in them.
is() { same_words "$@" 2>"$all/out" || fail "it does not take: $1: $(cat "$all/out")"; }
in="'$t/in it'\\''s'"
own="$t/in it's"
# Looking at a command leaves the caller's input alone.
{
  is "chmod go-w $in" chmod go-w "$own"
  IFS= read -r next && [ "$next" = next ] || fail "looking at a line read the next one"
} <<'LINES'
next
LINES
is "chown 1000 $in && chmod go-w $in && chmod -N $in" chown 1000 "$own" '&&' chmod go-w "$own" '&&' chmod -N "$own"
is "find '$t/a [b]* \\c?/' -maxdepth 1 \\( -type f -o -path '$t/a \\[b\\]\\* \\\\c\\?/' \\) -exec chown 0 {} + -exec chmod go-w {} +" \
  find "$t/a [b]* \\c?/" -maxdepth 1 '(' -type f -o -path "$t/a \\[b\\]\\* \\\\c\\?/" ')' -exec chown 0 '{}' + -exec chmod go-w '{}' +
is "    cd \"$t/\\\$HOME\" && docker compose logs cadenza" cd "$t/\$HOME" '&&' docker compose logs cadenza
is "    export PATH=\"$t/\\\$HOME:\$PATH\"" export "PATH=$t/\$HOME:$path_here"
is "    set -a; . '$t/env'; set +a; '$t/bin/cadenza-server' address" set -a ';' . "$t/env" ';' set +a ';' "$t/bin/cadenza-server" address
is "    cadenza login 'http://localhost:<port>' --console-key '$t/\$(touch x); /key'" cadenza login "http://localhost:<port>" --console-key "$t/\$(touch x); /key"
# sh itself reads a line written here in the same way.
one="a\\ b 'c;  \$d'\\''e' \"f \\\$g \\\\ \\h\" '' {} x'&&'y"
sh -c "printf '%s\\n' $one" >"$all/words"
# shellcheck disable=SC2016 # words as they are
printf '%s\n' 'a b' "c;  \$d'e" 'f $g \ \h' '' '{}' 'x&&y' | cmp -s - "$all/words" || fail "sh reads other words: $(cat "$all/words")"
# shellcheck disable=SC2016 # words as they are
is "$one $t" 'a b' "c;  \$d'e" 'f $g \ \h' '' '{}' 'x&&y' "$t"

# 3. Every other line. All of these are compared with: chmod go-w "$own".
other() {
  if same_words "$1" chmod go-w "$own" 2>"$all/out"; then fail "it takes: $1"; fi
  grep -q '^not the command that is expected: ' "$all/out" || fail "it does not say what is wrong: $1"
}
out="'$all/outside'"
for line in "" "chmod go-w $out" "chmod go-w /" "chmod go-w /dev/shm" "chmod go-w '$t'" "chmod go-w $in/" "chmod go-w '$t/way out/../in it'\\''s'" \
  "chmod go-w" "go-w $in" "chmod -R go-w $in" "chmod 777 $in" "chmod  go-w $in x" "chmod go-w $in ''" "chmod go-w $in $out" "chmod go-w$in" "chmod 'go-w '$in" \
  "chmod go-w $in && chmod go-w $out" "chmod go-w $in; chmod go-w $out" "chmod go-w $in;" "chmod go-w $in &&" "; chmod go-w $in" "chmod; go-w $in" "chmod go-w $in';'" \
  "sudo chmod go-w $in" "/usr/bin/chmod go-w $in" "env chmod go-w $in" "PATH=/x chmod go-w $in" "eval chmod go-w $in" \
  "chmod go-w \"\$HOME\"" "chmod go-w \$HOME" "chmod go-w ~" "chmod go-w $t/*" "chmod go-w \"\$(echo /)\"" "chmod go-w \`echo /\`" "chmod go-w $in \$(x)" \
  "chmod go-w $in | sh" "chmod go-w $in & x" "chmod go-w $in || x" "chmod go-w $in >$out/file" "(chmod go-w $in)" "chmod go-w $in # x" \
  "chmod go-w '$t" "chmod go-w \"$t" "chmod go-w $in
chmod go-w $out" "chmod go-w $in
" "
chmod go-w $in"; do
  other "$line"
done
differs() { if same_words "$@" 2>/dev/null; then fail "it takes: $1"; fi; }
differs "chmod go-w $in"
differs "rm ';' '$t'" rm ';' "$t"
differs "rm '&&' '$t'" rm '&&' "$t"
differs "rm; '$t'" rm '&&' "$t"
differs "chown 10 '$t'" chown 10.0 "$t"
differs "export PATH=\"$t:\\\$PATH\"" export "PATH=$t:$path_here"
differs "export PATH='$t:\$PATH'" export "PATH=$t:$path_here"
differs "export PATH=\"$t:\$PATH\"" export "PATH=$t:\$PATH"
differs "export PATH=\"$t:\$PATHS\"" export "PATH=$t:${path_here}S"
differs "export PATH=\"$all/outside:\$PATH\"" export "PATH=$t:$path_here"
# A comparison that takes everything is noticed.
if (words_are() { :; }; same_words "chmod go-w $in" chmod go-w "$own") 2>"$all/out"; then fail "a comparison that takes everything"; fi
grep -q '^the comparison does not notice a wrong command: ' "$all/out" || fail "it does not say what the comparison missed"

# The command under a heading, with a line that hangs on to it.
printf '%s\n' '  Run this:' "    chmod go-w $in" '' '    more' >"$all/said"
is "$(printed_under 'Run this:' "$all/said")" chmod go-w "$own"
printf '%s\n' '  Run this:' "    chmod go-w $in" 'more' '  Next:' >"$all/said"
other "$(printed_under 'Run this:' "$all/said")"
nothing_refused || fail "looking at a line ran something"

# No test of a script hands a text it was given to a shell, but for the lines above.
if grep -nE '(^|[^a-z])(eval|(ba|da|z)?sh +-c) +"?[^ ]*\$' "$root"/scripts/test-*.sh | grep -v -e '^[^:]*/test-guard-test.sh:' -e "sh -c '"; then
  fail "a test runs a text"
fi

# 4. The stand-ins, also for what an installer does itself.
refuses() {
  if "$@" 2>/dev/null; then fail "not refused: $*"; fi
  [ -e "$t/guard/refused" ] || fail "not noted: $*"
  rm -f "$t/guard/refused"
}
for name in sudo doas su pkexec run0; do refuses "$name" true; done
refuses chmod go-w "$all/outside"
refuses chmod go-w "$t/way out"
refuses chmod go-w "$t/file out"
refuses chmod go-w "$t/in it's" "$all/outside"
refuses chmod go-w /
refuses chown "$(id -u)" "$all/outside"
refuses chgrp "$(id -g)" "$all/outside"
refuses chmod --reference="$all/outside" "$t/in it's"
refuses chown -RL "$(id -u)" "$t/in it's"
[ ! -e "$t/guard/setfacl" ] || refuses setfacl --restore="$all/outside/file"
here() { (cd "$all/outside" && chmod go-w .); }
refuses here
found() { find "$all/outside" -maxdepth 1 -exec chmod go-w {} +; [ ! -e "$t/guard/refused" ]; }
refuses found
/bin/chmod 777 "$t/in it's"
chmod go-w "$t/in it's" || fail "chmod in the test's folder"
[ -z "$(find "$t/in it's" -perm -020)" ] || fail "chmod in the test's folder did nothing"
nothing_refused || fail "chmod in the test's folder was refused"

# Where the stand-ins do not run, as on a drive for no programs, the test stops:
# the shell would go past them to the real ones.
mkdir "$all/no programs"
code=0
# shellcheck disable=SC2329 # guard calls it
(printf() { echo '#!/no/such/shell'; }; guard "$all/no programs") >"$all/out" 2>&1 || code=$?
{ [ "$code" = 2 ] && grep -q '^error: no program runs in ' "$all/out"; } || fail "stand-ins that do not run: it ended with $code: $(cat "$all/out")"

# Leave the Android stand-ins without execute permission. Even then the
# runner must not start; timeout records an attempt instead of starting it.
printf '%s\n' '#!/bin/sh' 'exit 0' >"$all/no programs/chmod"
printf '%s\n' '#!/bin/sh' ": >\"\$TMPDIR/attempt\"" 'exit 77' >"$all/no programs/timeout"
/bin/chmod +x "$all/no programs/chmod" "$all/no programs/timeout"
code=0
TMPDIR="$t" PATH="$all/no programs:$PATH" sh "$root/scripts/test-modes-android.sh" >"$all/out" 2>&1 || code=$?
{ [ "$code" = 2 ] && [ ! -e "$t/attempt" ] && grep -q '^error: no program runs in ' "$all/out"; } || fail "Android without stand-ins: it ended with $code"

# 5. The whole test, with an installer that gives another command: a folder
# elsewhere, with sudo and without, a word more, a second command and a second
# line. It fails and runs none of it.
changed() { sed "s|run \$2 and then|run $2 and then|" "$root/install-docker.sh" >"$t/$1.sh"; }
changed sudo "sudo chmod go-w $all/outside"
changed plain "chmod go-w '$all/outside'"
changed more "\$2 $all/outside"
changed second "\$2; chmod go-w $all/outside"
changed lines "\$2\\
chmod go-w $all/outside"
for name in sudo plain more second lines; do
  if ! sh -n "$t/$name.sh" || cmp -s "$t/$name.sh" "$root/install-docker.sh"; then fail "the installer is not changed ($name)"; fi
  { INSTALLER="$t/$name.sh" TMPDIR="$t" sh "$root/scripts/test-install-docker-folder.sh" rest >"$all/$name" 2>&1 && : >"$all/$name.passed"; } &
done
wait
for name in sudo plain more second lines; do
  [ ! -e "$all/$name.passed" ] || fail "the test takes an installer that gives another command ($name)"
  grep -q '^FAIL: an open folder: the command it gives$' "$all/$name" || fail "the test does not say which command is wrong ($name): $(tail -5 "$all/$name")"
done
[ ! -e "$all/called" ] || fail "called: $(cat "$all/called")"
[ "$(rights)" = "$before" ] || fail "the rights elsewhere changed: $(rights)"

[ "$fails" = 0 ] || { echo "$fails test-guard.sh test(s) failed" >&2; exit 1; }
echo "test-guard.sh: all tests pass"
