#!/bin/sh
# ci-browsers.sh tries the system packages again when a try runs out of time, and gives up after the fourth. Stand-ins take the place of sudo, timeout, node and pnpm: nothing is installed and nothing waits.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
export TEST_DIR="$t"
printf '%s\n' '#!/bin/sh' 'echo "sudo $*" >>"$TEST_DIR/calls"' 'exec "$@"' >"$t/sudo"
# The stand-in for timeout runs out of time as often as the file "slow" says.
cat >"$t/timeout" <<'EOF'
#!/bin/sh
left=$(cat "$TEST_DIR/slow")
if [ "$left" -gt 0 ]; then
  echo $((left - 1)) >"$TEST_DIR/slow"
  exit 124
fi
shift
exec "$@"
EOF
printf '%s\n' '#!/bin/sh' 'echo "node $*" >>"$TEST_DIR/calls"' >"$t/node"
printf '%s\n' '#!/bin/sh' 'echo "pnpm $*" >>"$TEST_DIR/calls"' >"$t/pnpm"
printf '%s\n' '#!/bin/sh' 'echo "dpkg $*" >>"$TEST_DIR/calls"' >"$t/dpkg"
chmod +x "$t/sudo" "$t/timeout" "$t/node" "$t/pnpm" "$t/dpkg"

run() {
  echo "$1" >"$t/slow"
  : >"$t/calls"
  PATH="$t:$PATH" sh "$root/scripts/ci-browsers.sh" chromium webkit >"$t/out" 2>&1
}
count() { grep -c "$1" "$t/calls" || true; }

run 0
[ "$(count '^node .*install-deps chromium webkit$')" = 1 ] || { echo 'A first try that worked was not the only one.' >&2; exit 1; }
[ "$(count '^pnpm exec playwright install --only-shell chromium webkit$')" = 1 ] || { echo 'The browsers were not fetched.' >&2; exit 1; }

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
echo ok
