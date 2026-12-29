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
# fails when it is missing. The stand-in docker records its arguments; only
# `compose config` goes to the real one, which starts nothing and needs no
# daemon: what Compose gives the server is what the update check's tests ask.
real=$(command -v docker) || { echo "these tests need docker compose" >&2; exit 1; }
mkdir -p "$t/bin" "$t/stack"
cat >"$t/bin/curl" <<EOF
#!/bin/sh
[ -e "$t/latest" ] || exit 22
printf '{\n  "tag_name": "%s",\n  "name": "x"\n}\n' "\$(cat "$t/latest")"
EOF
cat >"$t/bin/docker" <<EOF
#!/bin/sh
case "\$*" in "compose config"|"compose -f - config") exec "$real" "\$@" ;; esac
echo "\$*" >>"$t/docker.log"
[ ! -e "$t/broken" ] || [ "\$2" != "\$(cat "$t/broken")" ] || exit 1
EOF
chmod +x "$t/bin/curl" "$t/bin/docker"
# On a drive that runs no programs the shell would go past the stand-ins to the real ones.
"$t/bin/docker" 2>/dev/null || { echo "error: no program runs in $t; set TMPDIR to a folder where one does" >&2; exit 2; }
rm "$t/docker.log"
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
lacks "$t/out" "Update check:" # v0.3.0 has none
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

# Without ss, as on Alpine, a port still comes from BusyBox's tools: its lsof
# ignores the options and always succeeds, its netstat lists the ports. Here
# the first port tried is taken and the second is free. When every port is
# taken the script stops instead of starting a server with no port.
mkdir "$t/noss" "$t/alpine" "$t/full"
ln -s /usr/bin/* "$t/noss/"
rm -f "$t/noss/ss" "$t/noss/lsof" "$t/noss/netstat" "$t/noss/od"
printf '#!/bin/sh\necho "1 /bin/busybox /dev/null"\n' >"$t/noss/lsof"
cat >"$t/noss/netstat" <<'EOF'
#!/bin/sh
echo 'Active Internet connections (only servers)'
echo 'Proto Recv-Q Send-Q Local Address           Foreign Address         State'
echo 'tcp        0      0 127.0.0.1:20002         0.0.0.0:*               LISTEN'
echo 'tcp        0      0 :::20000                :::*                    LISTEN'
EOF
# The random numbers for ports are 0, 1, 2, …: port 20000 comes first.
cat >"$t/noss/od" <<EOF
#!/bin/sh
case "\$*" in *-N2*) ;; *) exec /usr/bin/od "\$@" ;; esac
n=\$(cat "$t/od" 2>/dev/null || echo 0)
echo "\$n"
echo \$((n + 1)) >"$t/od"
EOF
chmod +x "$t/noss/lsof" "$t/noss/netstat" "$t/noss/od"
cp "$root"/deploy/compose/* "$t/alpine/"
cp "$root"/deploy/compose/* "$t/full/"
PATH="$t/bin:$t/noss" sh "$t/alpine/up.sh" sqlite-rustfs >"$t/out" 2>&1 || fail "run without ss failed: $(cat "$t/out")"
grep -qx 'CADENZA_PORT=20001' "$t/alpine/.env" || fail "without ss, not the first free port: $(cat "$t/alpine/.env")"
grep -qx 'CADENZA_S3_PORT=20003' "$t/alpine/.env" || fail "without ss, not the next free port for RustFS: $(cat "$t/alpine/.env")"
# shellcheck disable=SC2016 # the stand-in expands it
printf '#!/bin/sh\necho "cadenza 1 me 3u IPv4 0t0 TCP *:${2#-iTCP:} (LISTEN)"\n' >"$t/noss/lsof"
: >"$t/docker.log"
if PATH="$t/bin:$t/noss" sh "$t/full/up.sh" sqlite >"$t/out" 2>&1; then fail "a run with no free port succeeded"; fi
has "$t/out" "no free port found"
lacks "$t/full/.env" "CADENZA_PORT="
[ ! -s "$t/docker.log" ] || fail "a run with no free port started the stack"

# v0.3.2 could write a .env with empty ports. Compose then uses its own, 24680
# and 24681, so a later run or an update writes those and completes the
# addresses; the server does not move.
broken() {
  rm -rf "$t/empty"
  mkdir "$t/empty"
  cp "$root"/deploy/compose/* "$t/empty/"
  printf '%s\n' COMPOSE_PROJECT_NAME=cadenza-sqlite-rustfs-abc123 COMPOSE_FILE=sqlite-rustfs.yml:compose.override.yml \
    CADENZA_VERSION=v0.3.0 CADENZA_PORT= CADENZA_PUBLIC_URL=http://192.168.1.5: CADENZA_S3_PORT= \
    CADENZA_S3_PUBLIC_ENDPOINT=http://192.168.1.5: S3_ACCESS_KEY=a S3_SECRET_KEY=b "$@" >"$t/empty/.env"
}
for arg in "" update; do
  broken
  PATH="$t/bin:$PATH" sh "$t/empty/up.sh" $arg >"$t/out" 2>&1 || fail "a run with empty ports failed: $(cat "$t/out")"
  for line in CADENZA_PORT=24680 CADENZA_PUBLIC_URL=http://192.168.1.5:24680 CADENZA_S3_PORT=24681 \
    CADENZA_S3_PUBLIC_ENDPOINT=http://192.168.1.5:24681 S3_SECRET_KEY=b; do
    grep -qx "$line" "$t/empty/.env" || fail "empty ports, up.sh $arg: .env lacks $line"
  done
  [ "$(stat -c %a "$t/empty/.env")" = 600 ] || fail "empty ports, up.sh $arg: .env is not mode 600"
done
# An address of your own stays, and so does a port that is set.
broken CADENZA_PUBLIC_URL=https://cadenza.example.com CADENZA_S3_PORT=20009
PATH="$t/bin:$PATH" sh "$t/empty/up.sh" >"$t/out" 2>&1 || fail "a run with an address of your own failed: $(cat "$t/out")"
has "$t/out" "Cadenza is running: https://cadenza.example.com"
grep -qx CADENZA_S3_PORT=20009 "$t/empty/.env" || fail "a port that was set is gone"
lacks "$t/empty/.env" "24681"

# .env holds the passwords: a change of it that breaks off leaves the old one
# whole and no copy others may read. cat and mv stand in for a full disk; the
# mode of the copy is noted before they fail.
mkdir "$t/breaks"
for tool in cat mv; do
  cat >"$t/breaks/$tool" <<EOF
#!/bin/sh
case "\$*" in *.env.new*) stat -c %a .env.new >>"$t/modes"; exit 1 ;; esac
exec /usr/bin/$tool "\$@"
EOF
  chmod +x "$t/breaks/$tool"
done
breaks_off() { # <what> [argument]
  cp "$t/empty/.env" "$t/env-before"
  : >"$t/docker.log"
  rm -f "$t/modes"
  if (umask 022; PATH="$t/breaks:$t/bin:$PATH" sh "$t/empty/up.sh" ${2:+"$2"}) >"$t/out" 2>&1; then fail "$1: a change of .env that broke off went on"; fi
  cmp -s "$t/empty/.env" "$t/env-before" || fail "$1: the settings are damaged: $(wc -c <"$t/empty/.env") bytes left"
  [ ! -e "$t/empty/.env.new" ] || fail "$1: a copy of the settings stays"
  [ "$(cat "$t/modes" 2>/dev/null)" = 600 ] || fail "$1: the copy had the mode $(cat "$t/modes" 2>/dev/null)"
  lacks "$t/docker.log" "compose up" # an update has pulled by then, which starts nothing
}
broken
breaks_off "filling in a port"
broken CADENZA_PORT=20001 CADENZA_S3_PORT=20002 COMPOSE_FILE=sqlite-rustfs.yml COMPOSE_PATH_SEPARATOR=:
breaks_off "adding compose.override.yml"
broken CADENZA_PORT=20001 CADENZA_S3_PORT=20002
echo v0.3.1 >"$t/latest"
breaks_off "an update" update
echo v0.3.0 >"$t/latest"

# A .env that is a link to a file elsewhere stays one.
broken
mv "$t/empty/.env" "$t/shared.env"
ln -s ../shared.env "$t/empty/.env"
PATH="$t/bin:$PATH" sh "$t/empty/up.sh" >"$t/out" 2>&1 || fail "a run with a linked .env failed: $(cat "$t/out")"
[ -L "$t/empty/.env" ] || fail "the link .env was replaced"
grep -qx CADENZA_PORT=24680 "$t/shared.env" || fail "the linked .env was not filled in"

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
echo "services: {}" >"$t/stack/mine.yml"
up || fail "run with files of your own failed: $(cat "$t/out")"
grep -qx "COMPOSE_FILE=sqlite-rustfs.yml:mine.yml" "$env" || fail "files of your own were dropped"

# update in a folder that runs nothing yet refuses.
rm "$env"
echo v0.3.1 >"$t/latest"
if up update; then fail "update with no stack succeeded"; fi
has "$t/out" "start one with ./up.sh first"

# The update check is said before the first start that has it on, and once.
# Off in the shell is saved, says nothing, and stays off later.
said="Update check:" # what follows is up to internal/app/updatecheck_texts_test.go
fresh() { rm -rf "$t/new"; mkdir "$t/new"; cp "$root"/deploy/compose/* "$t/new/"; : >"$t/docker.log"; }
new() { env "$@" PATH="$t/bin:$PATH" sh "$t/new/up.sh" >"$t/out" 2>&1; }
new_update() { env "$@" PATH="$t/bin:$PATH" sh "$t/new/up.sh" update >"$t/out" 2>&1; }
in_env() { printf '%s\n' "$1" >"$t/new/.env"; }
override() { printf 'services:\n%s\n' "$1" >"$t/new/compose.override.yml"; }
# refused <what> <command…>: it stops with code 3 before anything starts.
refused() {
  what=$1; shift
  : >"$t/docker.log"
  code=0
  "$@" || code=$?
  [ "$code" = 3 ] || fail "$what: ended with $code, want 3: $(cat "$t/out")"
  has "$t/out" "turns the update check off, but the server would not see that"
  lacks "$t/out" "Update check:"
  [ ! -s "$t/docker.log" ] || fail "$what: it ran docker $(cat "$t/docker.log")"
}
echo v0.3.7 >"$t/latest" # the last release without it
fresh
new || fail "run before the update check failed: $(cat "$t/out")"
lacks "$t/out" "Update check:"
echo v0.3.8 >"$t/latest"
fresh
new || fail "run with the update check failed: $(cat "$t/out")"
has "$t/out" "$said"
has "$t/out" "add the line CADENZA_UPDATE_CHECK=off to $t/new/.env"
lacks "$t/new/.env" "CADENZA_UPDATE_CHECK="
new || fail "second run with the update check failed"
lacks "$t/out" "Update check:"
# Also when somebody set values in .env before the first run, all of them or
# in other words for on.
all='CADENZA_PORT=24680
CADENZA_PUBLIC_URL=http://cadenza.example
COMPOSE_FILE=sqlite.yml
COMPOSE_PROJECT_NAME=mine
CADENZA_VERSION=v0.3.8'
for preset in "$all" CADENZA_UPDATE_CHECK=ON 'CADENZA_UPDATE_CHECK="on"' DO_NOT_TRACK=FALSE DO_NOT_TRACK=0; do
  fresh
  in_env "$preset"
  new || fail "first run with $preset failed: $(cat "$t/out")"
  has "$t/out" "$said"
  new || fail "second run with $preset failed"
  lacks "$t/out" "Update check:"
done
# In every way the server reads as off, or as only a preview, nothing is said.
for preset in "DO_NOT_TRACK = 1" "export DO_NOT_TRACK=1" "DO_NOT_TRACK: 1" CADENZA_UPDATE_CHECK=OFF "CADENZA_UPDATE_CHECK='off'" CADENZA_UPDATE_CHECK=no 'CADENZA_UPDATE_CHECK=off # mine' DO_NOT_TRACK=True CADENZA_UPDATE_CHECK=Log; do
  fresh
  in_env "$preset"
  new || fail "run with $preset failed: $(cat "$t/out")"
  lacks "$t/out" "Update check:"
done
# A .env edited by hand may end without a newline: what up.sh adds still gets a
# line of its own.
fresh
new || fail "run before a hand edit failed: $(cat "$t/out")"
printf %s "$(cat "$t/new/.env")" >"$t/env" && cp "$t/env" "$t/new/.env"
new CADENZA_UPDATE_CHECK=off || fail "run with no newline at the end of .env failed: $(cat "$t/out")"
printf '\nCADENZA_UPDATE_CHECK=off\n' >>"$t/env"
cmp -s "$t/env" "$t/new/.env" || fail ".env without a newline at its end was damaged: $(tail -2 "$t/new/.env")"
for off in CADENZA_UPDATE_CHECK=off DO_NOT_TRACK=1; do
  fresh
  new "$off" || fail "run with $off failed: $(cat "$t/out")"
  lacks "$t/out" "Update check:"
  new || fail "second run after $off failed"
  grep -qx "$off" "$t/new/.env" || fail ".env does not keep $off"
  [ "$(stat -c %a "$t/new/.env")" = 600 ] || fail "saving $off changed .env's mode"
  # A variable this shell exports with nothing in it hides .env from Compose,
  # which would start the server with the check on.
  new "${off%=*}=" || fail "run with an empty ${off%=*} failed: $(cat "$t/out")"
  lacks "$t/out" "Update check:"
  new "${off%=*}=0" || fail "run with ${off%=*}=0 failed: $(cat "$t/out")"
  new "$off" || fail "third run with $off failed: $(cat "$t/out")"
  [ "$(grep "^${off%=*}=" "$t/new/.env")" = "$off" ] || fail ".env has more than the last ${off%=*}"
done

# Every stack we ship hands both settings to the server, from the shell and
# from .env, as Compose itself reads the files.
mkdir "$t/alone"
for f in "$root"/deploy/compose/*.yml "$root/deploy/docker-compose.yml"; do
  cp "$f" "$t/alone/docker-compose.yml"
  for off in CADENZA_UPDATE_CHECK=off DO_NOT_TRACK=1; do
    printf '%s\n' S3_ACCESS_KEY=a S3_SECRET_KEY=b POSTGRES_PASSWORD=c "$off" >"$t/alone/.env"
    "$real" compose --project-directory "$t/alone" -f "$t/alone/docker-compose.yml" config --format json >"$t/config" 2>"$t/out" \
      || fail "Compose can't read $f: $(cat "$t/out")"
    python3 -c 'import json, sys; name, want = sys.argv[1].split("="); e = json.load(sys.stdin)["services"]["cadenza"]["environment"]
sys.exit(e.get(name) != want or set(e) & {"CADENZA_UPDATE_CHECK", "DO_NOT_TRACK"} != {"CADENZA_UPDATE_CHECK", "DO_NOT_TRACK"})' "$off" <"$t/config" \
      || fail "$f does not give $off to the server"
  done
done
for stack in sqlite postgres sqlite-rustfs postgres-rustfs; do
  fresh
  env CADENZA_UPDATE_CHECK=off PATH="$t/bin:$PATH" sh "$t/new/up.sh" "$stack" >"$t/out" 2>&1 || fail "$stack with the check off: $(cat "$t/out")"
  has "$t/docker.log" "compose up -d --wait"
done

# Off that would not reach the server stops: with a stack file from before the
# check, a name in a comment or in another service, a file of your own that says
# otherwise, and one that Compose does not read.
fresh
new DO_NOT_TRACK=1 || fail "run before the refusals failed: $(cat "$t/out")"
override '  cadenza: {environment: {DO_NOT_TRACK: "0"}}'
refused "an override with DO_NOT_TRACK 0" new
grep -v -e CADENZA_UPDATE_CHECK -e DO_NOT_TRACK "$root/deploy/compose/sqlite.yml" >"$t/new/sqlite.yml"
override '  cadenza: {}'
refused "an old stack file" new
override '  cadenza:
    environment:
      A: "1" # DO_NOT_TRACK: "1"
      # DO_NOT_TRACK: "1"'
refused "a comment" new
override '  other: {image: x, environment: {DO_NOT_TRACK: "1"}}'
refused "another service" new
override '  cadenza: {environment: {DO_NOT_TRACK: "1"}}'
new || fail "DO_NOT_TRACK in compose.override.yml was not seen: $(cat "$t/out")"
sed 's/^COMPOSE_FILE=.*/COMPOSE_FILE=sqlite.yml/' "$t/new/.env" >"$t/env" && cp "$t/env" "$t/new/.env"
refused "an override file that is not in use" new
fresh
new CADENZA_UPDATE_CHECK=off || fail "run before the contradiction failed: $(cat "$t/out")"
override '  cadenza: {environment: {CADENZA_UPDATE_CHECK: "On"}}'
refused "an override with on" new
override '  cadenza: {environment: {CADENZA_UPDATE_CHECK: "off"}}'
sed '/^CADENZA_UPDATE_CHECK=/d' "$t/new/.env" >"$t/env" && cp "$t/env" "$t/new/.env"
new || fail "off in the override alone failed: $(cat "$t/out")"
lacks "$t/out" "Update check:"
# Compose's words hold the passwords: none is shown when it can't read a file.
override '  cadenza: ['
if new; then fail "started a stack that Compose can't read"; fi
has "$t/out" "Docker Compose can't read this stack"

# update: from a release before the check it is said once, and off in the shell
# is saved. When off would not reach the server, the pin stays.
before() { fresh; echo v0.3.7 >"$t/latest"; new || fail "run of v0.3.7 failed: $(cat "$t/out")"; echo v0.3.8 >"$t/latest"; : >"$t/docker.log"; }
before
new_update || fail "update to the update check failed: $(cat "$t/out")"
has "$t/out" "$said"
new_update || fail "second update failed: $(cat "$t/out")"
lacks "$t/out" "Update check:"
before
new_update CADENZA_UPDATE_CHECK=off || fail "update with the check off failed: $(cat "$t/out")"
lacks "$t/out" "Update check:"
grep -qx CADENZA_UPDATE_CHECK=off "$t/new/.env" || fail "update did not save CADENZA_UPDATE_CHECK=off"
before
grep -v -e CADENZA_UPDATE_CHECK -e DO_NOT_TRACK "$root/deploy/compose/sqlite.yml" >"$t/new/sqlite.yml"
refused "an update of an old stack file" new_update CADENZA_UPDATE_CHECK=off
has "$t/new/.env" "CADENZA_VERSION=v0.3.7"
grep -qx CADENZA_UPDATE_CHECK=off "$t/new/.env" || fail "a refused update did not save CADENZA_UPDATE_CHECK=off"
# However .env writes it: Compose reads it, so it counts.
before
grep -v -e CADENZA_UPDATE_CHECK -e DO_NOT_TRACK "$root/deploy/compose/sqlite.yml" >"$t/new/sqlite.yml"
echo "DO_NOT_TRACK = 1" >>"$t/new/.env"
refused "an update of an old stack file with spaces in .env" new_update A=
has "$t/new/.env" "CADENZA_VERSION=v0.3.7"
# What counts is what the new release gets: a file of settings per release may
# turn the check on for the new one alone, whether or not .env says off.
for off in "" DO_NOT_TRACK=1; do
  before
  sed '/^ *DO_NOT_TRACK:/d' "$t/new/sqlite.yml" >"$t/env" && cp "$t/env" "$t/new/sqlite.yml"
  # shellcheck disable=SC2016 # for Compose
  override '  cadenza: {env_file: ["${CADENZA_VERSION}.env"]}'
  echo DO_NOT_TRACK=1 >"$t/new/v0.3.7.env"
  echo DO_NOT_TRACK=0 >"$t/new/v0.3.8.env"
  refused "an update with a file per release and '$off'" new_update "${off:-A=}"
  grep -qx CADENZA_VERSION=v0.3.7 "$t/new/.env" || fail "a refused update with a file per release moved the pin"
  echo DO_NOT_TRACK=1 >"$t/new/v0.3.8.env"
  new_update "${off:-A=}" || fail "update with a file per release that says off failed: $(cat "$t/out")"
  grep -qx CADENZA_VERSION=v0.3.8 "$t/new/.env" || fail "the update with a file per release did not move the pin"
done
# A pull that fails leaves the release from before for the next start, and the
# choice. Once the start was tried, .env names what may run.
for broken in pull up; do
  before
  echo "$broken" >"$t/broken"
  if new_update DO_NOT_TRACK=1; then fail "an update without $broken succeeded"; fi
  rm "$t/broken"
  grep -qx DO_NOT_TRACK=1 "$t/new/.env" || fail "$broken failed, and the choice is lost"
  case "$broken" in pull) want=v0.3.7 ;; *) want=v0.3.8 ;; esac
  grep -qx "CADENZA_VERSION=$want" "$t/new/.env" || fail "$broken failed: .env names $(grep '^CADENZA_VERSION=' "$t/new/.env"), want $want"
done

if [ "$fails" -gt 0 ]; then
  echo "$fails failure(s)" >&2
  exit 1
fi
echo "up.sh: all checks passed"
