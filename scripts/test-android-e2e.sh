#!/bin/sh
# A failed Android test server must show its log and stop before setup, and one without the viewer must say so,
# without an emulator or a real wait.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
export TEST_DIR="$t"
mkfifo "$t/started"
cat >"$t/go" <<'EOF'
#!/bin/sh
while [ "$1" != -o ]; do shift; done
printf '%s\n' '#!/bin/sh' 'echo "private banner"' 'echo "could not start test server" >&2' 'echo ready >"$TEST_DIR/started"' >"$2"
chmod +x "$2"
EOF
cat >"$t/curl" <<'EOF'
#!/bin/sh
if [ ! -e "$TEST_DIR/requests" ]; then read -r _ <"$TEST_DIR/started"; fi
printf '%s\n' "$*" >>"$TEST_DIR/requests"
exit 7
EOF
printf '#!/bin/sh\nexit 0\n' >"$t/sleep"
chmod +x "$t/go" "$t/curl" "$t/sleep"
if PATH="$t:$PATH" sh "$root/scripts/android-e2e.sh" fake.apk >"$t/out" 2>&1; then
  echo 'A server that never answered passed the test.' >&2
  exit 1
fi
grep -qF 'did not answer within 30 seconds' "$t/out"
grep -qF 'could not start test server' "$t/out"
if grep -qF 'private banner' "$t/out"; then
  echo 'The setup banner was printed.' >&2
  exit 1
fi
grep -qF '/healthz' "$t/requests"
grep -qF -- '--retry-all-errors' "$t/requests"
grep -qF -- '--retry-max-time 29 --max-time 1' "$t/requests"
if grep -qF '/auth/setup' "$t/requests"; then
  echo 'Setup ran without a healthy server.' >&2
  exit 1
fi

printf '%s\n' '#!/bin/sh' 'printf "%s\n" "$*" >>"$TEST_DIR/later"' 'echo "<!doctype html>"' >"$t/curl"
printf '%s\n' '#!/bin/sh' 'while [ "$1" != -o ]; do shift; done' 'printf "#!/bin/sh\n" >"$2"' 'chmod +x "$2"' >"$t/go"
if PATH="$t:$PATH" sh "$root/scripts/android-e2e.sh" fake.apk >"$t/out" 2>&1; then
  echo 'A server without the viewer passed the test.' >&2
  exit 1
fi
grep -qF 'This server has no viewer' "$t/out"
if grep -qF '/auth/setup' "$t/later"; then
  echo 'Setup ran on a server without the viewer.' >&2
  exit 1
fi
