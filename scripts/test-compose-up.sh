#!/bin/sh
# Tests deploy/compose/up.sh with stand-in docker and curl: no network, no
# containers. Checks the first run's .env, that each folder gets a project
# name of its own, that later runs keep the name and the pinned release, and
# that `up.sh update` moves the pin and recreates the stack.
#   sh scripts/test-compose-up.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
fails=0
fail() { printf 'FAIL: %s\n' "$1" >&2; fails=$((fails + 1)); }
has() { grep -qF -- "$2" "$1" || fail "$1 lacks: $2"; }
lacks() { if grep -qF -- "$2" "$1"; then fail "$1 has: $2"; fi; }

# The stand-in curl answers the latest-release lookup with $t/latest, or
# fails when it is missing. The stand-in docker records its arguments.
mkdir -p "$t/bin" "$t/stack"
cat >"$t/bin/curl" <<EOF
#!/bin/sh
[ -e "$t/latest" ] || exit 22
printf '{\n  "tag_name": "%s",\n  "name": "x"\n}\n' "\$(cat "$t/latest")"
EOF
cat >"$t/bin/docker" <<EOF
#!/bin/sh
echo "\$*" >>"$t/docker.log"
EOF
chmod +x "$t/bin/curl" "$t/bin/docker"
cp "$root"/deploy/compose/* "$t/stack/"
up() { PATH="$t/bin:$PATH" sh "$t/stack/up.sh" "$@" >"$t/out" 2>&1; }
env="$t/stack/.env"

# --help prints the usage and writes nothing.
up --help || fail "--help failed: $(cat "$t/out")"
has "$t/out" "./up.sh update"
[ ! -e "$env" ] || fail "--help wrote .env"

# First run: a pinned release, ports, secrets, the stack.
echo v0.3.0 >"$t/latest"
up sqlite-rustfs || fail "first run failed: $(cat "$t/out")"
has "$env" "CADENZA_VERSION=v0.3.0"
has "$env" "COMPOSE_FILE=sqlite-rustfs.yml:compose.override.yml"
[ "$(stat -c %a "$t/stack/compose.override.yml")" = 600 ] || fail "compose.override.yml is not mode 600"
echo "# mine" >>"$t/stack/compose.override.yml"
has "$env" "S3_SECRET_KEY="
has "$t/docker.log" "compose up -d --wait"
[ "$(stat -c %a "$env")" = 600 ] || fail ".env is not mode 600"
project=$(grep '^COMPOSE_PROJECT_NAME=' "$env")
echo "$project" | grep -Eq '^COMPOSE_PROJECT_NAME=cadenza-sqlite-rustfs-[0-9a-f]{6}$' \
  || fail "the project name is not cadenza-<stack>-<random>: $project"

# A second folder gets another project name, so the two stacks share no
# containers or volumes and `down -v` in one leaves the other's data.
mkdir "$t/other"
cp "$root"/deploy/compose/* "$t/other/"
PATH="$t/bin:$PATH" sh "$t/other/up.sh" sqlite-rustfs >"$t/out" 2>&1 || fail "second folder failed: $(cat "$t/out")"
other=$(grep '^COMPOSE_PROJECT_NAME=' "$t/other/.env")
echo "$other" | grep -Eq '^COMPOSE_PROJECT_NAME=cadenza-sqlite-rustfs-[0-9a-f]{6}$' \
  || fail "the second folder's project name is not cadenza-<stack>-<random>: $other"
[ "$other" != "$project" ] || fail "two folders share the project name $project"

# A later run keeps the project name, and the pin even when a newer release is out.
echo v0.3.1 >"$t/latest"
: >"$t/docker.log"
up || fail "second run failed: $(cat "$t/out")"
has "$env" "$project"
has "$t/stack/compose.override.yml" "# mine"
[ "$(grep -c '^COMPOSE_PROJECT_NAME=' "$env")" = 1 ] || fail "a later run added a project name"
has "$env" "CADENZA_VERSION=v0.3.0"
lacks "$env" "v0.3.1"
lacks "$t/docker.log" "compose pull"

# update moves the pin, keeps the rest, pulls and recreates.
secret=$(grep '^S3_SECRET_KEY=' "$env")
: >"$t/docker.log"
up update || fail "update failed: $(cat "$t/out")"
has "$env" "CADENZA_VERSION=v0.3.1"
lacks "$env" "v0.3.0"
has "$env" "$secret"
has "$env" "$project"
[ "$(grep -c '^CADENZA_VERSION=' "$env")" = 1 ] || fail "update duplicated CADENZA_VERSION"
[ "$(stat -c %a "$env")" = 600 ] || fail "update changed .env's mode"
[ "$(cat "$t/docker.log")" = "compose pull
compose up -d --wait" ] || fail "update ran: $(cat "$t/docker.log")"
has "$t/out" "v0.3.1 is running (was v0.3.0)"

echo v0.2.10 >"$t/latest"
: >"$t/docker.log"
if up update; then fail "accepted an older latest release"; fi
has "$env" "CADENZA_VERSION=v0.3.1"
[ ! -s "$t/docker.log" ] || fail "downgrade ran docker"

# A failed lookup changes nothing.
rm "$t/latest"
: >"$t/docker.log"
if up --update; then fail "update without a release lookup succeeded"; fi
has "$env" "CADENZA_VERSION=v0.3.1"
has "$t/out" "could not look up the latest release"
[ ! -s "$t/docker.log" ] || fail "a failed update ran docker"

# A folder from before compose.override.yml gets one. A file of that name that
# Compose did not read so far is only pointed out, and files of your own that
# follow the stack stay.
echo v0.3.1 >"$t/latest"
reset_files() { sed "s/^COMPOSE_FILE=.*/COMPOSE_FILE=$1/" "$env" >"$t/env" && cp "$t/env" "$env"; }
reset_files sqlite-rustfs.yml
up || fail "run with an unused compose.override.yml failed: $(cat "$t/out")"
has "$t/out" "compose.override.yml is not in use"
grep -qx "COMPOSE_FILE=sqlite-rustfs.yml" "$env" || fail "an unused compose.override.yml was put to use"
rm "$t/stack/compose.override.yml"
up || fail "run on an older folder failed: $(cat "$t/out")"
has "$env" "COMPOSE_FILE=sqlite-rustfs.yml:compose.override.yml"
[ -f "$t/stack/compose.override.yml" ] || fail "an older folder got no compose.override.yml"
rm "$t/stack/compose.override.yml"
up || fail "run without its compose.override.yml failed: $(cat "$t/out")"
[ -f "$t/stack/compose.override.yml" ] || fail "a deleted compose.override.yml did not come back"
reset_files sqlite-rustfs.yml:mine.yml
up || fail "run with files of your own failed: $(cat "$t/out")"
grep -qx "COMPOSE_FILE=sqlite-rustfs.yml:mine.yml" "$env" || fail "files of your own were dropped"

# update in a folder that runs nothing yet refuses.
rm "$env"
echo v0.3.1 >"$t/latest"
if up update; then fail "update with no stack succeeded"; fi
has "$t/out" "start one with ./up.sh first"

if [ "$fails" -gt 0 ]; then
  echo "$fails failure(s)" >&2
  exit 1
fi
echo "up.sh: all checks passed"
