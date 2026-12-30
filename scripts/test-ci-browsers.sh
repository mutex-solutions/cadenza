#!/bin/sh
# ci-browsers.sh tries the system packages again when a try runs out of time, and gives up after the fourth. Stand-ins take the place of sudo, timeout, node and pnpm: nothing is installed and nothing waits.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
export TEST_DIR="$t"
# The two commands ci-browsers.sh has for sudo, word by word. It starts the stand-ins itself, and for any other
# command nothing.
cat >"$t/sudo" <<'EOF'
#!/bin/sh
echo "sudo $*" >>"$TEST_DIR/calls"
is() {
  [ "$#" = "$given" ] || return 1
  for word in "$@"; do
    n=$((n + 1))
    [ "$word" = "$(sed -n "${n}p" "$TEST_DIR/words")" ] || return 1
  done
}
for word in "$@"; do
  case "$word" in *"
"*) echo "sudo: not run, a word has two lines: $*" >&2; exit 1 ;; esac
done
printf '%s\n' "$@" >"$TEST_DIR/words"
given=$# n=0
if is timeout 150 "$TEST_DIR/node" node_modules/@playwright/test/cli.js install-deps chromium webkit; then exec "$TEST_DIR/timeout"; fi
n=0
if is dpkg --configure -a; then exec "$TEST_DIR/dpkg" --configure -a; fi
echo "sudo: not run: $*" >&2
exit 1
EOF
# The stand-in for timeout runs out of time as often as the file "slow" says. sudo has looked at its words.
cat >"$t/timeout" <<'EOF'
#!/bin/sh
left=$(cat "$TEST_DIR/slow")
if [ "$left" -gt 0 ]; then
  echo $((left - 1)) >"$TEST_DIR/slow"
  exit 124
fi
exec "$TEST_DIR/node" node_modules/@playwright/test/cli.js install-deps chromium webkit
EOF
printf '%s\n' '#!/bin/sh' 'echo "node $*" >>"$TEST_DIR/calls"' >"$t/node"
printf '%s\n' '#!/bin/sh' 'echo "pnpm $*" >>"$TEST_DIR/calls"' >"$t/pnpm"
printf '%s\n' '#!/bin/sh' 'echo "dpkg $*" >>"$TEST_DIR/calls"' >"$t/dpkg"
chmod +x "$t/sudo" "$t/timeout" "$t/node" "$t/pnpm" "$t/dpkg"
# On a drive that runs no programs the shell would go past the stand-ins to the real ones.
"$t/dpkg" 2>/dev/null || { echo "error: no program runs in $t; set TMPDIR to a folder where one does" >&2; exit 2; }

run() {
  echo "$1" >"$t/slow"
  : >"$t/calls"
  env -u BROWSERS_LIMIT PATH="$t:$PATH" sh "${script:-$root/scripts/ci-browsers.sh}" chromium webkit >"$t/out" 2>&1
}
count() { grep -c "$1" "$t/calls" || true; }

run 0
[ "$(count '^node .*install-deps chromium webkit$')" = 1 ] || { echo 'A first try that worked was not the only one.' >&2; exit 1; }
[ "$(count '^pnpm exec playwright install --only-shell chromium webkit$')" = 1 ] || { echo 'The browsers were not fetched.' >&2; exit 1; }

[ "$(count '^pnpm ')" = 1 ] || { echo 'A whole browser was fetched that nobody asked for.' >&2; exit 1; }

export BROWSERS_WHOLE=chromium
run 0
unset BROWSERS_WHOLE
[ "$(count '^pnpm exec playwright install --no-shell chromium$')" = 1 ] || { echo 'The whole browser was not fetched.' >&2; exit 1; }

run 1
[ "$(count '^node ')" = 1 ] && [ "$(count '^dpkg --configure -a$')" = 1 ] && [ "$(count '^pnpm ')" = 1 ] ||
  { echo 'A slow first try was not followed by a second that installs.' >&2; cat "$t/calls" >&2; exit 1; }
grep -qF 'trying again' "$t/out"

run 3
[ "$(count '^node ')" = 1 ] && [ "$(count '^pnpm ')" = 1 ] || { echo 'Three slow tries were not followed by a fourth.' >&2; cat "$t/calls" >&2; exit 1; }

if run 4; then
  echo 'Four slow tries passed.' >&2
  exit 1
fi
[ "$(count '^pnpm ')" = 0 ] || { echo 'The browsers were fetched after four failed tries.' >&2; exit 1; }
grep -qF 'did not install in four tries' "$t/out"

# sudo's stand-in runs no other command: another program or word, one more, one less, or a second command in a word.
printf '%s\n' '#!/bin/sh' ': >"$TEST_DIR/other-ran"' >"$t/other"
chmod +x "$t/other"
echo 0 >"$t/slow"
refused() {
  : >"$t/calls"
  if PATH="$t:$PATH" "$t/sudo" "$@" 2>"$t/out" || ! grep -q '^sudo: not run' "$t/out" || grep -q '^node \|^dpkg \|^pnpm ' "$t/calls" || [ -e "$t/other-ran" ]; then
    echo "The stand-in for sudo ran: $*" >&2
    exit 1
  fi
}
cli=node_modules/@playwright/test/cli.js
refused "$t/other"
refused timeout 150 "$t/other" "$cli" install-deps chromium webkit
refused "$t/timeout" 150 "$t/node" "$cli" install-deps chromium webkit
refused timeout 150 "$t/node" "$cli" install-deps chromium
refused timeout 150 "$t/node" "$cli" install-deps chromium webkit firefox
refused timeout 150 "$t/node" "$cli" install-deps "chromium webkit"
refused timeout 150 "$t/node" "$cli" install-deps chromium "webkit; $t/other"
refused timeout 150 "$t/node" "$cli" install-deps chromium "webkit
$t/other"
refused dpkg --configure -a "$t/other"
refused dpkg --configure
refused dpkg --configure "-a
$t/other"

# The same for a changed ci-browsers.sh, whose command for timeout names another program.
script="$t/changed.sh"
sed 's|"$(command -v node)"|"$(command -v other)"|' "$root/scripts/ci-browsers.sh" >"$script"
if run 0 || [ -e "$t/other-ran" ]; then echo 'A changed command for timeout ran.' >&2; exit 1; fi
grep -qF "sudo: not run: timeout 150 $t/other " "$t/out" || { cat "$t/out" >&2; exit 1; }
echo ok
