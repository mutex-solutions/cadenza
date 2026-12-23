#!/bin/sh
# Tests install-docker.sh against fake releases on disk, made from the real
# deploy/compose: no network, and a fake docker that records what it was
# asked, so no container starts. Linux only (the CI runner).
#   sh scripts/test-install-docker.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
fails=0
fail() { printf 'FAIL: %s\n' "$1" >&2; fails=$((fails + 1)); }
has() { grep -qF -- "$2" "$1" || fail "$1 lacks: $2"; }
lacks() { if grep -qF -- "$2" "$1"; then fail "$1 has: $2"; fi; }

# Docker builds get the tag (v1.2.3); GoReleaser gives both binaries the version (1.2.3).
# shellcheck disable=SC2016 # check the build expression, not the test environment
has "$root/Dockerfile" 'main.Version=${VERSION#v}" -o /cadenza-server'

# A release holds the stacks as the release workflow archives them.
make_release() {
  rel="$t/release-$1"
  mkdir -p "$rel"
  (cd "$root/deploy/compose" && tar -czf "$rel/cadenza-compose.tar.gz" ./*.yml up.sh README.md)
  (cd "$rel" && sha256sum cadenza-compose.tar.gz >checksums.txt)
}
make_release 9.9.9
make_release 9.9.10

mkdir -p "$t/fakebin" "$t/empty"
cat >"$t/fakebin/docker" <<EOF
#!/bin/sh
echo "\$*" >>"$t/docker.log"
[ "\${FAKE_NO_COMPOSE:-}" = 1 ] && [ "\$1 \$2" = "compose version" ] && exit 1
exit 0
EOF
chmod +x "$t/fakebin/docker"

home="$t/home"
mkdir -p "$home"
# run installs release $VER (default 9.9.9) into $DIR (default ~/cadenza).
run() {
  env -i PATH="${XPATH:-$t/fakebin:/usr/bin:/bin}" HOME="$home" ${TMPDIR:+TMPDIR=$TMPDIR} \
    CADENZA_VERSION="v${VER:-9.9.9}" CADENZA_RELEASE_URL="file://$t/release-${VER:-9.9.9}" \
    ${DIR:+CADENZA_COMPOSE_DIR=$DIR} ${FAKE_NO_COMPOSE:+FAKE_NO_COMPOSE=1} \
    /bin/sh "$root/install-docker.sh" "$@" </dev/null >"$t/out" 2>&1
}
dir="$home/cadenza"
get() { sed -n "s/^$1=//p" "$dir/.env"; }

# 1. One command: the stacks land in ~/cadenza, .env pins the release's image
# and is private, sqlite starts, and it says how to set the server up.
run || { cat "$t/out"; fail "first install"; }
for f in sqlite.yml postgres.yml sqlite-rustfs.yml postgres-rustfs.yml up.sh README.md; do
  [ -f "$dir/$f" ] || fail "$f was not installed"
done
[ -x "$dir/up.sh" ] || fail "up.sh is not executable"
[ "$(get CADENZA_VERSION)" = v9.9.9 ] || fail "the image is not pinned to the release"
[ "$(get COMPOSE_FILE)" = sqlite.yml ] || fail "the default stack is not sqlite"
[ "$(stat -c %a "$dir/.env")" = 600 ] || fail ".env is not private"
has "$t/docker.log" "compose up -d --wait"
has "$t/out" "Checksum verified."
has "$t/out" "Cadenza is running: http://"
has "$t/out" "docker compose logs cadenza"
has "$t/out" "Next:"
has "$t/out" "curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh"
has "$t/out" "cadenza login $(get CADENZA_PUBLIC_URL)"
has "$t/out" "https://mutex.solutions/docs/cadenza/self-host/docker/"
lacks "$t/out" "login <address>"

# 2. A rerun updates: the new release's image and stacks, the same port and
# stack, and no first-run steps.
port=$(get CADENZA_PORT)
echo "# mine" >>"$dir/sqlite.yml"
: >"$t/docker.log"
VER=9.9.10 run || { cat "$t/out"; fail "update"; }
has "$t/out" "Updating Cadenza v9.9.9 → v9.9.10"
[ "$(get CADENZA_VERSION)" = v9.9.10 ] || fail "the update did not move the image"
[ "$(grep -c '^CADENZA_VERSION=' "$dir/.env")" = 1 ] || fail "the update left two versions in .env"
[ "$(get CADENZA_PORT)" = "$port" ] || fail "the update changed the port"
[ "$(get COMPOSE_FILE)" = sqlite.yml ] || fail "the update changed the stack"
[ "$(stat -c %a "$dir/.env")" = 600 ] || fail ".env is not private after an update"
lacks "$dir/sqlite.yml" "# mine"
has "$t/docker.log" "compose up -d --wait"
lacks "$t/out" "New server"
VER=9.9.10 run || fail "rerun"
has "$t/out" "Cadenza v9.9.10 was already installed"

# 3. Another stack on a folder that runs one is refused; the data does not move.
printf '%s\n' '# local changes' >>"$dir/sqlite.yml"
cp -R "$dir" "$t/before"
if run postgres; then fail "switching the stack must fail"; fi
has "$t/out" "this folder already runs sqlite.yml"
diff -qr "$t/before" "$dir" || fail "refused stack changed the install"
if run; then fail "downgrade must fail"; fi
diff -qr "$t/before" "$dir" || fail "downgrade changed the install"

# 4. A stack by name, in a folder of your choosing: its secrets are made and never printed.
DIR="$t/team" run postgres-rustfs || { cat "$t/out"; fail "postgres-rustfs install"; }
has "$t/team/.env" "COMPOSE_FILE=postgres-rustfs.yml"
secret=$(sed -n 's/^POSTGRES_PASSWORD=//p' "$t/team/.env")
[ -n "$secret" ] || fail "no Postgres password was made"
lacks "$t/out" "$secret"
if DIR="$t/team2" run mysql; then fail "an unknown stack must fail"; fi
[ ! -e "$t/team2" ] || fail "an unknown stack made a folder"
# Help works piped too, where there is no script file to read.
env -i PATH="$t/fakebin:/usr/bin:/bin" HOME="$home" /bin/sh -s -- --help <"$root/install-docker.sh" >"$t/out" 2>&1 || fail "--help piped"
has "$t/out" "usage: install-docker.sh [sqlite|postgres|sqlite-rustfs|postgres-rustfs]"

# 5. A folder with other files in it is left alone.
mkdir -p "$t/repo"
echo "mine" >"$t/repo/README.md"
if DIR="$t/repo" run; then fail "a folder with other files must be refused"; fi
has "$t/out" "has other files in it"
has "$t/repo/README.md" "mine"

# 6. A bad checksum stops before anything is written.
sed 's/^[0-9a-f]*/0000000000000000000000000000000000000000000000000000000000000000/' "$t/release-9.9.9/checksums.txt" >"$t/sums"
cp "$t/sums" "$t/release-9.9.9/checksums.txt"
if DIR="$t/bad" run; then fail "bad checksum must fail"; fi
has "$t/out" "checksum mismatch"
[ ! -e "$t/bad" ] || fail "a bad checksum still made the folder"

# 7. Without Docker, or with a Docker that has no Compose, it says so and downloads nothing.
if XPATH="$t/empty" DIR="$t/none" run; then fail "no Docker must fail"; fi
has "$t/out" "Docker is not installed"
if FAKE_NO_COMPOSE=1 DIR="$t/none" run; then fail "no Compose must fail"; fi
has "$t/out" "has no Compose"
lacks "$t/out" "Downloading"

if [ "$fails" -gt 0 ]; then
  echo "$fails install-docker.sh test(s) failed" >&2
  exit 1
fi
echo "install-docker.sh: all tests pass"
