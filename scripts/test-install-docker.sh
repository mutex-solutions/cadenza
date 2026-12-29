#!/bin/sh
# Tests install-docker.sh against fake releases on disk, made from the real
# deploy/compose: no network, and a fake docker that records what it was
# asked, so no container starts. Linux only (the CI runner). The releases are
# signed by a stand-in for Sigstore (scripts/test-signing.sh), which the
# tested copy of install-docker.sh trusts.
#   sh scripts/test-install-docker.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
# shellcheck source=scripts/test-guard.sh
. "$root/scripts/test-guard.sh"
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
guard "$t"
fails=0
fail() { printf 'FAIL: %s\n' "$1" >&2; fails=$((fails + 1)); }
has() { grep -qF -- "$2" "$1" || fail "$1 lacks: $2"; }
lacks() { if grep -qF -- "$2" "$1"; then fail "$1 has: $2"; fi; }

# Docker builds get the tag (v1.2.3); GoReleaser gives both binaries the version (1.2.3).
# shellcheck disable=SC2016 # check the build expression, not the test environment
has "$root/Dockerfile" 'main.Version=${VERSION#v}" -o /cadenza-server'

# shellcheck source=scripts/test-signing.sh
. "$root/scripts/test-signing.sh"
make_ca "$t/ca"
trusting "$t/ca" "$root/install-docker.sh" >"$t/install-docker.sh"

# A release holds the stacks as the release workflow archives them.
make_release() {
  rel="$t/release-$1"
  mkdir -p "$rel"
  (cd "$root/deploy/compose" && tar -czf "$rel/cadenza-compose.tar.gz" ./*.yml up.sh README.md)
  (cd "$rel" && sha256sum cadenza-compose.tar.gz >checksums.txt)
  sign_release "$t/ca" "$rel" "$1"
}
make_release 9.9.9
make_release 9.9.10
# 9.9.11 changes every file, so what a rerun does with yours shows.
mkdir "$t/changed"
cp "$root"/deploy/compose/*.yml "$root/deploy/compose/up.sh" "$root/deploy/compose/README.md" "$t/changed/"
for f in "$t/changed"/*; do echo "# from 9.9.11" >>"$f"; done
mkdir "$t/release-9.9.11"
tar -czf "$t/release-9.9.11/cadenza-compose.tar.gz" -C "$t/changed" .
(cd "$t/release-9.9.11" && sha256sum cadenza-compose.tar.gz >checksums.txt)
sign_release "$t/ca" "$t/release-9.9.11" 9.9.11

# up.sh asks the real Compose what it gives the server; that starts nothing.
real=$(command -v docker) || { echo "these tests need docker compose" >&2; exit 1; }
mkdir -p "$t/fakebin" "$t/empty"
cat >"$t/fakebin/docker" <<EOF
#!/bin/sh
echo "\$*" >>"$t/docker.log"
case "\$*" in "compose config"|"compose -f - config") exec "$real" "\$@" ;; esac
[ "\${FAKE_NO_COMPOSE:-}" = 1 ] && [ "\$1 \$2" = "compose version" ] && exit 1
[ "\$1 \$2" != "compose pull" ] || [ ! -e "$t/no-pull" ] || exit 1
exit 0
EOF
chmod +x "$t/fakebin/docker"

home="$t/home"
mkdir -p "$home"
# run installs release $VER (default 9.9.9) into $DIR (default ~/cadenza).
run() {
  env -i PATH="${XPATH:-$t/fakebin:$t/guard:/usr/bin:/bin}" HOME="$home" ${TMPDIR:+TMPDIR=$TMPDIR} \
    CADENZA_VERSION="v${VER:-9.9.9}" CADENZA_RELEASE_URL="file://$t/release-${VER:-9.9.9}" \
    ${DIR:+CADENZA_COMPOSE_DIR=$DIR} ${OPT_OUT:+"$OPT_OUT"} ${FAKE_NO_COMPOSE:+FAKE_NO_COMPOSE=1} \
    /bin/sh "$t/install-docker.sh" "$@" </dev/null >"$t/out" 2>&1
}
dir="$home/cadenza"
get() { sed -n "s/^$1=//p" "$dir/.env"; }

# 1. One command: the stacks land in ~/cadenza, .env pins the release's image
# and is private, sqlite starts, and it says how to set the server up.
run || { cat "$t/out"; fail "first install"; }
has "$t/out" "Signature verified: the release workflow made v9.9.9."
for f in sqlite.yml postgres.yml sqlite-rustfs.yml postgres-rustfs.yml up.sh README.md; do
  [ -f "$dir/$f" ] || fail "$f was not installed"
done
[ -x "$dir/up.sh" ] || fail "up.sh is not executable"
[ "$(get CADENZA_VERSION)" = v9.9.9 ] || fail "the image is not pinned to the release"
[ "$(get COMPOSE_FILE)" = sqlite.yml:compose.override.yml ] || fail "the default stack is not sqlite with your own settings"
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

odd="$t/\$HOME"
DIR="$odd" run || fail "a dollar in the folder's name"
line=$(printed_under 'setup token in the log:' "$t/out")
same_words "$line" cd "$odd" '&&' docker compose logs cadenza || fail "the line for the logs"

# 2. A rerun updates: the new release's image and stacks, the same port and
# stack, and no first-run steps.
port=$(get CADENZA_PORT)
echo "# mine" >>"$dir/compose.override.yml"
: >"$t/docker.log"
VER=9.9.10 run || { cat "$t/out"; fail "update"; }
has "$t/out" "Updating Cadenza v9.9.9 → v9.9.10"
[ "$(get CADENZA_VERSION)" = v9.9.10 ] || fail "the update did not move the image"
[ "$(grep -c '^CADENZA_VERSION=' "$dir/.env")" = 1 ] || fail "the update left two versions in .env"
[ "$(get CADENZA_PORT)" = "$port" ] || fail "the update changed the port"
[ "$(get COMPOSE_FILE)" = sqlite.yml:compose.override.yml ] || fail "the update changed the stack"
[ "$(stat -c %a "$dir/.env")" = 600 ] || fail ".env is not private after an update"
has "$dir/compose.override.yml" "# mine"
lacks "$t/out" "You edited"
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
env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" /bin/sh -s -- --help <"$root/install-docker.sh" >"$t/out" 2>&1 || fail "--help piped"
has "$t/out" "usage: install-docker.sh [sqlite|postgres|sqlite-rustfs|postgres-rustfs]"

# 5. A folder with other files in it is left alone.
mkdir -p "$t/repo"
echo "mine" >"$t/repo/README.md"
if DIR="$t/repo" run; then fail "a folder with other files must be refused"; fi
has "$t/out" "has other files in it"
has "$t/repo/README.md" "mine"

# 6. A release without its signature, or with checksums changed after
# signing, stops before anything is written. So does a bad checksum.
rel="$t/release-9.9.9"
cp "$rel/checksums.txt.sigstore.json" "$t/good-signature"
rm "$rel/checksums.txt.sigstore.json"
if DIR="$t/bad" run; then fail "a release without a signature must fail"; fi
has "$t/out" "release v9.9.9 has no signature (checksums.txt.sigstore.json), so it is not installed."
sign_release "$t/ca" "$rel" 9.9.10
if DIR="$t/bad" run; then fail "the signature of another version must fail"; fi
has "$t/out" "the signature of release v9.9.9 is wrong (it was not made by the release workflow for v9.9.9)"
cp "$t/good-signature" "$rel/checksums.txt.sigstore.json"
cp "$rel/checksums.txt" "$t/sums"
echo >>"$rel/checksums.txt"
if DIR="$t/bad" run; then fail "checksums changed after signing must fail"; fi
has "$t/out" "the signature of release v9.9.9 is wrong (checksums.txt is not the file that was signed)"
cp "$t/sums" "$rel/checksums.txt"
# A signature file that could not be fetched is no unsigned release.
signature_answers "$t/busy" 503
if XPATH="$t/busy:$t/fakebin:$t/guard:/usr/bin:/bin" DIR="$t/bad" run; then fail "a signature that could not be fetched must fail"; fi
has "$t/out" "could not download the signature of release v9.9.9 (checksums.txt.sigstore.json), so it is not installed. Try again later (curl: ("
lacks "$t/out" "has no signature"
cp "$t/release-9.9.11/cadenza-compose.tar.gz" "$rel/"
if DIR="$t/bad" run; then fail "bad checksum must fail"; fi
has "$t/out" "checksum mismatch"
[ ! -e "$t/bad" ] || fail "a release that failed its checks still made the folder"

# 7. Without Docker, or with a Docker that has no Compose, it says so and downloads nothing.
if XPATH="$t/empty" DIR="$t/none" run; then fail "no Docker must fail"; fi
has "$t/out" "Docker is not installed"
if FAKE_NO_COMPOSE=1 DIR="$t/none" run; then fail "no Compose must fail"; fi
has "$t/out" "has no Compose"
lacks "$t/out" "Downloading"

# 8. Files you did not edit move to the new release; the ones you did stay in
# use or are kept, and the script says so, on this update and on the next.
up9="$t/edited"
VER=9.9.10 DIR="$up9" run || fail "install to edit"
echo "# my port" >>"$up9/sqlite.yml"
echo "# my script" >>"$up9/up.sh"
cp "$up9/sqlite.yml" "$t/mine.yml"
for again in 1 2; do
  VER=9.9.11 DIR="$up9" run || { cat "$t/out"; fail "update $again over edited files"; }
  cmp -s "$up9/sqlite.yml" "$t/mine.yml" || fail "update $again changed the edited stack file"
  has "$t/out" "You edited sqlite.yml, so yours stays in use. The new release's is sqlite.yml.new."
  has "$up9/sqlite.yml.new" "# from 9.9.11"
  has "$up9/postgres.yml" "# from 9.9.11"
  has "$up9/up.sh" "# from 9.9.11"
  has "$up9/up.sh.old" "# my script"
  [ "$(find "$up9" -name '*.old*' | wc -l)" = 1 ] || fail "update $again kept an unedited file"
done
echo "# my second change" >>"$up9/up.sh"
VER=9.9.11 DIR="$up9" run || fail "update over a script edited again"
has "$up9/up.sh.old" "# my script"
has "$up9/up.sh.old2" "# my second change"
mv "$up9/sqlite.yml.new" "$up9/sqlite.yml"
VER=9.9.11 DIR="$up9" run || fail "update after taking the new file"
lacks "$t/out" "You edited"

# 9. A folder from v0.3.1, which kept no list of its files: an untouched stack
# file is replaced, one with a local port, Public mode and mail stays in use,
# and .env gains the file for your own settings.
old="$t/old"
mkdir "$old"
cat >"$old/sqlite.yml" <<'YML'
# Cadenza with SQLite and files on disk: one container, one volume.
# The simplest stack; fine for one person or a small team.
#   ./up.sh sqlite        (or: docker compose -f sqlite.yml up -d)
# See README.md for the other stacks and every variable.

services:
  cadenza:
    image: ${CADENZA_IMAGE:-ghcr.io/mutex-solutions/cadenza}:${CADENZA_VERSION:-latest}
    restart: unless-stopped
    ports: ["${CADENZA_PORT:-24680}:8080"]
    environment:
      CADENZA_PUBLIC_URL: ${CADENZA_PUBLIC_URL:-http://localhost:${CADENZA_PORT:-24680}}
    volumes: ["cadenza-data:/data"]
    healthcheck:
      test: ["CMD", "/cadenza-server", "health"]
      interval: 10s
      timeout: 6s
      start_period: 20s
      retries: 3

volumes:
  cadenza-data:
YML
cp "$old/sqlite.yml" "$t/v0.3.1.yml"
printf '#!/bin/sh\n' >"$old/up.sh"
printf '%s\n' COMPOSE_PROJECT_NAME=cadenza-sqlite-abc123 COMPOSE_FILE=sqlite.yml CADENZA_VERSION=v0.3.1 CADENZA_PORT=24999 \
  CADENZA_PUBLIC_URL=https://cadenza.example.com >"$old/.env"
cp -R "$old" "$t/old-edited"
for off in CADENZA_UPDATE_CHECK=off DO_NOT_TRACK=1; do cp -R "$old" "$t/old-$off"; done
VER=9.9.11 DIR="$old" run || { cat "$t/out"; fail "update from v0.3.1"; }
has "$t/out" "Update check:"
has "$old/sqlite.yml" "# from 9.9.11"
[ ! -e "$old/sqlite.yml.new" ] || fail "an untouched v0.3.1 file counted as edited"
has "$old/.env" "COMPOSE_FILE=sqlite.yml:compose.override.yml"
has "$old/.env" "COMPOSE_PROJECT_NAME=cadenza-sqlite-abc123"
has "$old/.env" "CADENZA_PORT=24999"
[ -f "$old/compose.override.yml" ] || fail "no file for your own settings"
old="$t/old-edited"
sed -e 's/ports: .*/ports: ["127.0.0.1:24999:8080"]/' -e 's/^    environment:/&\n      CADENZA_MODE: public\n      CADENZA_SMTP_URL: smtp:\/\/mail/' \
  "$t/v0.3.1.yml" >"$old/sqlite.yml"
cp "$old/sqlite.yml" "$t/mine.yml"
VER=9.9.11 DIR="$old" run || { cat "$t/out"; fail "update from an edited v0.3.1"; }
cmp -s "$old/sqlite.yml" "$t/mine.yml" || fail "the update lost the port, mode or mail of a v0.3.1 server"
has "$t/out" "You edited sqlite.yml, so yours stays in use."
VER=9.9.11 DIR="$t/old" run || { cat "$t/out"; fail "second update from v0.3.1"; }
lacks "$t/out" "Update check:"

# 10. The documented way to update a folder from before the update check with it
# off: the choice is saved, and the new stack file passes it to the server.
for off in CADENZA_UPDATE_CHECK=off DO_NOT_TRACK=1; do
  old="$t/old-$off"
  VER=9.9.10 OPT_OUT="$off" DIR="$old" run || { cat "$t/out"; fail "update from v0.3.1 with $off"; }
  lacks "$t/out" "Update check:"
  grep -qx "$off" "$old/.env" || fail "the update did not save $off"
  has "$old/sqlite.yml" "${off%=*}: \${${off%=*}:-"
  # An edited stack file would drop it: up.sh stops before the server starts,
  # and a later start stays with the version from before.
  cp "$t/mine.yml" "$old/sqlite.yml"
  sed -e 's/^CADENZA_VERSION=.*/CADENZA_VERSION=v0.3.1/' -e "/^${off%=*}=/d" "$old/.env" >"$t/env" && cp "$t/env" "$old/.env"
  : >"$t/docker.log"
  if VER=9.9.10 OPT_OUT="$off" DIR="$old" run; then fail "started an edited old stack file that ignores $off"; fi
  has "$t/out" "Still Cadenza v0.3.1"
  has "$t/out" "turns the update check off, but the server would not see that"
  lacks "$t/docker.log" "compose up"
  [ "$(sed -n 's/^CADENZA_VERSION=//p' "$old/.env")" = v0.3.1 ] || fail "the refused update with $off moved the pin"
  grep -qx "$off" "$old/.env" || fail "the refused update did not save $off"
  [ "$(stat -c %a "$old/.env")" = 600 ] || fail "the refused update changed .env's mode"
done

# 11. Whatever goes wrong before the start, .env keeps the release from before
# and the choice, also with an edited stack file that would drop it: a plain
# `docker compose up` later must not start the new release with the check on.
mkdir "$t/breaking"
# shellcheck disable=SC2016 # the stand-in expands it
printf '#!/bin/sh\n[ "$1 $2" = "compose version" ] || exit 1\n' >"$t/breaking/docker"
chmod +x "$t/breaking/docker"
for stack in "$t/v0.3.1.yml" "$t/mine.yml"; do
  old="$t/old-broken"
  rm -rf "$old"
  cp -R "$t/old-edited" "$old"
  cp "$stack" "$old/sqlite.yml"
  sed 's/^CADENZA_VERSION=.*/CADENZA_VERSION=v0.3.1/' "$old/.env" >"$t/env" && cp "$t/env" "$old/.env"
  if XPATH="$t/breaking:$t/guard:/usr/bin:/bin" VER=9.9.10 OPT_OUT=DO_NOT_TRACK=1 DIR="$old" run; then fail "a run without docker went on"; fi
  [ "$(grep '^CADENZA_VERSION=' "$old/.env")" = CADENZA_VERSION=v0.3.1 ] || fail "$stack: a run that failed before the start moved the pin"
  has "$t/out" "Still Cadenza v0.3.1"
  grep -qx DO_NOT_TRACK=1 "$old/.env" || fail "$stack: a run that failed before the start lost DO_NOT_TRACK"
done

# So does an image that can't be pulled, which is found before the start.
sed '/^DO_NOT_TRACK=/d' "$old/.env" >"$t/env" && cp "$t/env" "$old/.env"
cp "$t/v0.3.1.yml" "$old/sqlite.yml"
: >"$t/no-pull"
: >"$t/docker.log"
if VER=9.9.10 OPT_OUT=DO_NOT_TRACK=1 DIR="$old" run; then fail "a run without the image went on"; fi
rm "$t/no-pull"
grep -qx CADENZA_VERSION=v0.3.1 "$old/.env" || fail "a failed pull moved the pin"
grep -qx DO_NOT_TRACK=1 "$old/.env" || fail "a failed pull lost DO_NOT_TRACK"
lacks "$t/docker.log" "compose up"

# 12. The up.sh of a release before the update check reads the release from
# .env, so it is there before up.sh runs.
mkdir "$t/earlier" "$t/release-9.9.12"
cp "$root"/deploy/compose/*.yml "$root/deploy/compose/README.md" "$t/earlier/"
# shellcheck disable=SC2016 # the stand-in expands it
printf '#!/bin/sh\ncd "$(dirname "$0")" && grep "^CADENZA_VERSION=" .env\n' >"$t/earlier/up.sh"
tar -czf "$t/release-9.9.12/cadenza-compose.tar.gz" -C "$t/earlier" .
(cd "$t/release-9.9.12" && sha256sum cadenza-compose.tar.gz >checksums.txt)
sign_release "$t/ca" "$t/release-9.9.12" 9.9.12
VER=9.9.12 DIR="$t/earlier-dir" run || { cat "$t/out"; fail "install of a release with the earlier up.sh"; }
has "$t/out" "CADENZA_VERSION=v9.9.12"

if nothing_refused || fail "outside of the test's folder: $(cat "$t/guard/refused")"
[ "$fails" -gt 0 ]; then
  echo "$fails install-docker.sh test(s) failed" >&2
  exit 1
fi
echo "install-docker.sh: all tests pass"
