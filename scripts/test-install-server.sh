#!/bin/sh
# Tests install-server.sh against a fake release on disk: no network, and a
# fake systemctl so no real service is touched. Linux only (the CI runner).
# Releases from 0.3.5 on are signed by a stand-in for Sigstore
# (scripts/test-signing.sh), which the tested copy of install-server.sh trusts.
#   sh scripts/test-install-server.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
python3 -I "$root/scripts/launchd_test.py"
# shellcheck source=scripts/test-guard.sh
. "$root/scripts/test-guard.sh"
t=$(mktemp -d)
# The stand-in servers of section 16 end with the test.
ended() {
  touch "$t/served"
  while read -r pid; do
    if grep -q "$t" "/proc/$pid/cmdline" 2>/dev/null; then kill "$pid"; fi
  done <"$t/served"
  rm -rf "$t"
}
trap ended EXIT
guard "$t"
fails=0
fail() { printf 'FAIL: %s\n' "$1" >&2; fails=$((fails + 1)); }
has() { grep -qF -- "$2" "$1" || fail "$1 lacks: $2"; }
lacks() { if [ -e "$1" ] && grep -qF -- "$2" "$1"; then fail "$1 has: $2"; fi; }

# shellcheck source=scripts/test-signing.sh
. "$root/scripts/test-signing.sh"
make_ca "$t/ca"
trusting "$t/ca" "$root/install-server.sh" >"$t/install-server.sh"

arch=$(uname -m)
case "$arch" in x86_64|amd64) arch=amd64 ;; *) arch=arm64 ;; esac

# Fake releases: archives holding stand-in binaries, and their checksums.
# The stand-in server's address command reports how it was called, and fails
# while $t/address-fails exists; its health command fails while $t/no-answer
# exists, after five seconds while $t/slow does, and answers for another
# server when CADENZA_ADDR is :11111. Without a user session it answers only
# while its serve command runs, which notes its process in $t/served and stays
# until it is ended, or stops at once while $t/serve-fails exists. The stand-in cadenza CLI records how it was
# run and fails login when FAKE_LOGIN=fail. 0.2.11 prints its version as
# plain text, as old releases did; 9.9.9 prints JSON.
make_release() {
  rel="$t/release-$1"
  mkdir -p "$rel/pkg"
  cat >"$rel/pkg/cadenza-server" <<EOF
#!/bin/sh
if [ "\$1" = address ]; then
  [ -e "$t/address-fails" ] && exit 1
  echo "fake address \$* data=\$CADENZA_DATA_DIR"
  [ -z "\$CADENZA_ADDR" ] || echo "address of \$CADENZA_ADDR"
  exit 0
fi
if [ "\$1" = serve ]; then
  [ ! -e "$t/serve-fails" ] || { echo "no room"; exit 1; }
  echo "data=\$CADENZA_DATA_DIR database=\$CADENZA_DATABASE"
  echo \$\$ >>"$t/served"
  read -r _ <"$t/never"
fi
[ "\$1" != health ] || [ "\$CADENZA_ADDR" != :11111 ] || exit 0
[ "\$1" != health ] || [ ! -e "$t/no-session" ] || grep -q serve "/proc/\$(tail -1 "$t/served" 2>/dev/null || echo none)/cmdline" 2>/dev/null || exit 1
[ "\$*" != "version --schema" ] || [ ! -e "$t/schema-$1" ] || { cat "$t/schema-$1"; exit 0; }
[ "\$1" != health ] || [ ! -e "$t/slow" ] || sleep 5
[ "\$1" != health ] || [ ! -e "$t/no-answer" ] || exit 1
echo cadenza-server $1
EOF
  cat >"$rel/pkg/cadenza" <<EOF
#!/bin/sh
echo "\$*" >>"$t/cadenza.log"
[ "\$1" = login ] && [ "\${FAKE_LOGIN:-}" = fail ] && exit 1
[ "\$1" = version ] && echo '$2'
exit 0
EOF
  chmod +x "$rel/pkg/cadenza-server" "$rel/pkg/cadenza"
  tar -czf "$rel/cadenza-server_linux_$arch.tar.gz" -C "$rel/pkg" cadenza-server
  tar -czf "$rel/cadenza_linux_$arch.tar.gz" -C "$rel/pkg" cadenza
  cp "$rel/cadenza-server_linux_$arch.tar.gz" "$rel/cadenza-server_darwin_universal.tar.gz"
  cp "$rel/cadenza_linux_$arch.tar.gz" "$rel/cadenza_darwin_universal.tar.gz"
  (cd "$rel" && sha256sum ./*.tar.gz | sed 's|\./||' >checksums.txt)
  case "$1" in 0.2.*) ;; *) sign_release "$t/ca" "$rel" "$1" ;; esac
}
make_release 0.2.11 'cadenza 0.2.11'
make_release 9.9.9 '{"cadenza":"9.9.9"}'
rel="$t/release-9.9.9"
mkdir -p "$t/fakebin"
mkfifo "$t/never"

# A systemctl that records what it was asked, and fails as one with no user
# session does while $t/no-session exists. The service is down while $t/down
# exists; while $t/crashing exists it stops at once, again and again, and is
# active for a moment every five seconds, each time as another process. While
# $t/restart-fails exists the old process stays. No wait takes time: sleep
# and a slow health check ($t/slow) only move the clock in $t/clock.
cat >"$t/fakebin/systemctl" <<EOF
#!/bin/sh
echo "\$*" >>"$t/systemctl.log"
case "\$*" in
  *MainPID*|*is-active*)
    pid=\$(sh "$t/process")
    case "\$*" in *MainPID*) echo "MainPID=\$pid"; exit 0 ;; esac
    [ "\$pid" != 0 ]; exit ;;
  *" enable "*) [ ! -e "$t/enable-fails" ] || { echo 'Failed to enable unit' >&2; exit 1; } ;;
  *" restart "*) [ ! -e "$t/restart-fails" ] || exit 1 ;;
esac
[ ! -e "$t/no-session" ]
EOF
cat >"$t/process" <<EOF
now=\$(cat "$t/clock")
if [ -e "$t/down" ]; then echo 0
elif [ ! -e "$t/crashing" ]; then echo 100
elif [ \$((now % 5)) = 0 ]; then echo \$((100 + now))
else echo 0; fi
EOF
cat >"$t/fakebin/sleep" <<EOF
#!/bin/sh
case "\$1" in *.*) exit 0 ;; esac
echo \$((\$(cat "$t/clock") + \$1)) >"$t/clock"
EOF
cat >"$t/fakebin/date" <<EOF
#!/bin/sh
[ "\$*" = +%s ] || exec /usr/bin/date "\$@"
cat "$t/clock"
EOF
echo 0 >"$t/clock"
printf '#!/bin/sh\nexit 0\n' >"$t/fakebin/loginctl"
chmod +x "$t/fakebin/systemctl" "$t/fakebin/loginctl" "$t/fakebin/sleep" "$t/fakebin/date"

# A Mac: its uname, and a launchctl that says what the real one says of a job.
mkdir -p "$t/macbin"
cat >"$t/macbin/uname" <<EOF
#!/bin/sh
case "\${1:-}" in -m) exec /usr/bin/uname -m ;; *) echo Darwin ;; esac
EOF
cat >"$t/macbin/launchctl" <<EOF
#!/bin/sh
echo "\$*" >>"$t/launchctl.log"
[ "\$1" != bootstrap ] || [ ! -e "$t/restart-fails" ] || exit 5
[ "\$1" = print ] || exit 0
pid=\$(sh "$t/process")
if [ "\$pid" = 0 ]; then printf '\tstate = spawn scheduled\n\tlast exit code = 1\n'; else printf '\tstate = running\n\n\tprogram = /bin/sh\n\tpid = %s\n' "\$pid"; fi
EOF
chmod +x "$t/macbin/uname" "$t/macbin/launchctl"

home="$t/home"
mkdir -p "$home"
run() {
  env -i PATH="${XPATH:-}${MAC:+$t/macbin:}$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" ${TMPDIR:+TMPDIR=$TMPDIR} \
    CADENZA_VERSION="v${VER:-9.9.9}" CADENZA_RELEASE_URL="file://$t/release-${VER:-9.9.9}" CADENZA_INSTALL_DIR="$t/bin" \
    ${OPT_OUT:+"$OPT_OUT"} ${S3_KEYS:+CADENZA_S3_ACCESS_KEY=ak CADENZA_S3_SECRET_KEY=s3-secret-42} ${FAKE_LOGIN:+FAKE_LOGIN=$FAKE_LOGIN} \
    ${SHELL_ADDR:+CADENZA_ADDR=$SHELL_ADDR} \
    sh "$t/install-server.sh" "$@" </dev/null >"$t/out" 2>&1
}
envf="$home/.config/cadenza-server/env"

# Record questions and take the defaults, even when the test has a terminal.
# With the folder, service and CLI chosen, storage needs no more answers.
# shellcheck disable=SC2016 # sed and the stand-in read the $ signs
sed '/^ask() {$/,/^}$/c\
ask() { printf "%s\\n" "$1" >>"$HOME/questions"; printf "%s" "$2"; }
' "$t/install-server.sh" >"$t/record-questions.sh"
env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_VERSION=v9.9.9 CADENZA_RELEASE_URL="file://$rel" \
  CADENZA_INSTALL_DIR="$t/check-bin" CADENZA_CONFIG_DIR="$t/check-config" \
  sh "$t/record-questions.sh" --no-cli --no-service --data-dir "$t/check-data" </dev/null >"$t/out" 2>&1 || fail "defaults without --yes"
[ ! -s "$home/questions" ] || fail "unexpected questions: $(cat "$home/questions")"

# 1. The defaults: SQLite and files on disk, no service.
run --yes --no-service || { cat "$t/out"; fail "default install"; }
[ -x "$t/bin/cadenza-server" ] || fail "binary not installed"
has "$envf" "CADENZA_DATA_DIR='$home/.local/share/cadenza-server'"
has "$envf" "CADENZA_AUTO_SECRET_KEY='1'"
has "$root/Dockerfile" "CADENZA_AUTO_SECRET_KEY=1"
lacks "$envf" "CADENZA_DATABASE="
lacks "$envf" "CADENZA_S3_BUCKET="
lacks "$envf" "CADENZA_ADDR="
[ "$(stat -c %a "$envf")" = 600 ] || fail "env file is not private"
# Without a service it still shows the addresses, with the server's settings and no wait.
has "$t/out" "fake address address --wait 0 data=$home/.local/share/cadenza-server"
has "$t/out" "cadenza-server' address"
[ "$(tail -1 "$t/out")" = "    export PATH=\"$t/bin:\$PATH\"" ] || fail "PATH fix must come last"

# The lines it gives are right, whatever the folders are called.
# shellcheck disable=SC2016 # the $ is part of the folder's name
odd="$t/my \$(touch pwd) it's"
env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_VERSION=v9.9.9 CADENZA_RELEASE_URL="file://$t/release-9.9.9" \
  CADENZA_INSTALL_DIR="$odd/bin" CADENZA_CONFIG_DIR="$odd/config" \
  sh "$t/install-server.sh" --yes --no-cli --no-service --data-dir "$t/odd data" </dev/null >"$t/odd" 2>&1 || { cat "$t/odd"; fail "folders with odd names"; }
line=$(printed_under 'QR code again any time:' "$t/odd")
same_words "$line" set -a ';' . "$odd/config/env" ';' set +a ';' "$odd/bin/cadenza-server" address || fail "the line for the addresses"
# The test's own command with those settings and that program.
# shellcheck disable=SC2016 # the inner sh expands them
got=$(env -i PATH="$t/guard:/usr/bin:/bin" HOME="$home" sh -c 'set -a; . "$1"; set +a; "$2" address' sh "$odd/config/env" "$odd/bin/cadenza-server" 2>&1) ||
  fail "the settings for the addresses: $got"
case "$got" in *"fake address address data=$t/odd data"*) ;; *) fail "the settings for the addresses give: $got" ;; esac
line=$(printed_under 'in this terminal, run this first:' "$t/odd")
same_words "$line" export "PATH=$odd/bin:$path_here" || fail "the line for the PATH"

# It says which database and storage it takes, and how to choose others.
has "$t/out" "Database: SQLite, in the data folder. For Postgres, run this with --db postgres."
has "$t/out" "Files: on disk, in the data folder. For S3 object storage, run this with --storage s3."

# 2. Postgres + S3, keys from the environment; the old file is kept as .bak.
S3_KEYS=1 run --yes --no-service --db postgres --postgres-url 'postgres://u:p@db:5432/c?sslmode=disable&x=1' \
  --storage s3 --s3-endpoint http://localhost:9000 --s3-bucket cadenza || { cat "$t/out"; fail "postgres+s3 install"; }
has "$envf" "CADENZA_DATABASE='postgres://u:p@db:5432/c?sslmode=disable&x=1'"
has "$envf" "CADENZA_S3_BUCKET='cadenza'"
has "$envf" "CADENZA_S3_SECRET_KEY='s3-secret-42'"
[ -f "$envf.bak" ] || fail "old settings not kept"
lacks "$t/out" "s3-secret-42"
got=$(sh -c 'set -a; . "$1"; printf %s "$CADENZA_DATABASE"' sh "$envf")
[ "$got" = 'postgres://u:p@db:5432/c?sslmode=disable&x=1' ] || fail "env file does not source: $got"

# 3. A rerun with no settings flags keeps the file.
cp "$envf" "$t/before"
run --yes --no-service || fail "upgrade"
has "$t/out" "Signature verified: the release workflow made v9.9.9."
cmp -s "$envf" "$t/before" || fail "upgrade rewrote the settings"

printf '%s\n' '# hand written' 'CADENZA_LOG_LEVEL=debug' >>"$envf"
cp "$envf" "$t/before"
run --yes --no-service --public-url https://example.org || fail "change only public URL"
cmp -s "$envf.bak" "$t/before" || fail "backup lost settings"
run --yes --no-service --data-dir "$home/new data" || fail "change only data directory"
has "$envf" "CADENZA_PUBLIC_URL='https://example.org'"
has "$envf" "CADENZA_DATA_DIR='$home/new data'"
[ "$(grep -c '^CADENZA_DATA_DIR=' "$envf")" = 1 ] || fail "duplicate data directory"
has "$envf" "CADENZA_DATABASE='postgres://u:p@db:5432/c?sslmode=disable&x=1'"
has "$envf" "CADENZA_S3_BUCKET='cadenza'"
has "$envf" "CADENZA_S3_SECRET_KEY='s3-secret-42'"
has "$envf" "# hand written"
has "$envf" "CADENZA_LOG_LEVEL=debug"
run --yes --no-service --s3-region eu-west-1 || fail "change only region"
has "$envf" "CADENZA_S3_REGION='eu-west-1'"
has "$envf" "CADENZA_S3_ENDPOINT='http://localhost:9000'"
lacks "$t/out" "s3-secret-42"
run --yes --no-service --db sqlite --storage disk --data-dir "$home/.local/share/cadenza-server" || fail "switch storage"
has "$envf" "CADENZA_LOG_LEVEL=debug"
lacks "$envf" "CADENZA_DATABASE="
lacks "$envf" "CADENZA_S3_BUCKET="
lacks "$envf" "CADENZA_S3_SECRET_KEY="

# 4. Missing values fail instead of guessing, before anything is downloaded.
if run --yes --no-service --db postgres; then fail "postgres without a URL must fail"; fi
lacks "$t/out" "Downloading"
if run --yes --no-service --storage s3; then fail "s3 without keys must fail"; fi
lacks "$t/out" "Downloading"
if run --yes --db mysql; then fail "unknown database must fail"; fi
lacks "$t/out" "Downloading"

# 5. A bad checksum stops the install.
cp "$rel/cadenza-server_linux_$arch.tar.gz" "$t/archive"
cp "$t/release-0.2.11/cadenza-server_linux_$arch.tar.gz" "$rel/"
if run --yes --no-service --db sqlite; then fail "bad checksum must fail"; fi
has "$t/out" "checksum mismatch"
cp "$t/archive" "$rel/cadenza-server_linux_$arch.tar.gz"

# 5a. So does a release without its signature, one signed for another
# version, and checksums changed after signing; nothing is installed.
echo "# untouched" >>"$t/bin/cadenza-server"
cp "$rel/checksums.txt.sigstore.json" "$t/good-signature"
rm "$rel/checksums.txt.sigstore.json"
if run --yes --no-service --db sqlite; then fail "a release without a signature must fail"; fi
has "$t/out" "release v9.9.9 has no signature (checksums.txt.sigstore.json), so it is not installed."
sign_release "$t/ca" "$rel" 9.9.8
if run --yes --no-service --db sqlite; then fail "the signature of another version must fail"; fi
has "$t/out" "the signature of release v9.9.9 is wrong (it was not made by the release workflow for v9.9.9)"
cp "$t/good-signature" "$rel/checksums.txt.sigstore.json"
cp "$rel/checksums.txt" "$t/sums"
echo >>"$rel/checksums.txt"
if run --yes --no-service --db sqlite; then fail "checksums changed after signing must fail"; fi
has "$t/out" "the signature of release v9.9.9 is wrong (checksums.txt is not the file that was signed)"
cp "$t/sums" "$rel/checksums.txt"
# A signature file that could not be fetched is no unsigned release.
signature_answers "$t/busy" 503
if XPATH="$t/busy:" run --yes --no-service --db sqlite; then fail "a signature that could not be fetched must fail"; fi
has "$t/out" "could not download the signature of release v9.9.9 (checksums.txt.sigstore.json), so it is not installed. Try again later (curl: ("
lacks "$t/out" "has no signature"
has "$t/bin/cadenza-server" "# untouched"

# 6. The systemd user service reads the env file; the address is shown.
data="$home/.local/share/cadenza-server"
mkdir -p "$data"
echo '{"port": 24411}' >"$data/server.json"
echo 'cz_ck_test' >"$data/console.key"
run --yes --service --no-cli --db sqlite --storage disk || { cat "$t/out"; fail "service install"; }
unit="$home/.config/systemd/user/cadenza-server.service"
has "$unit" "EnvironmentFile=$envf"
has "$unit" "ExecStart=\"$t/bin/cadenza-server\" serve"
has "$t/systemctl.log" "--user restart cadenza-server.service"
has "$t/out" "fake address address --wait 15"
# An address command that fails still leaves the localhost link.
touch "$t/address-fails"
run --yes --service --no-cli || { cat "$t/out"; fail "service reinstall"; }
has "$t/out" "http://localhost:24411"
rm "$t/address-fails"
[ ! -e "$t/bin/cadenza" ] || fail "--no-cli installed the CLI"
[ ! -e "$t/cadenza.log" ] || fail "--no-cli ran the CLI"

# 7. On a first install with --yes the CLI is installed, paired with the
# console key over localhost, and cadenza setup runs.
rm "$t/bin/cadenza-server"
run --yes --service || { cat "$t/out"; fail "install with the CLI"; }
[ -x "$t/bin/cadenza" ] || fail "the CLI was not installed"
has "$t/cadenza.log" "login http://localhost:24411 --console-key $data/console.key"
has "$t/cadenza.log" "setup"
has "$t/out" "Paired: agents on this computer can use this server now."
has "$t/out" "Next:"
has "$t/out" "Ask your agent:"
has "$t/out" "https://mutex.solutions/docs/cadenza/self-host/tailscale/"
has "$t/out" "https://mutex.solutions/docs/cadenza/start/own-server/"
has "$t/out" "Other computers:"
lacks "$t/out" "cz_ck_test"

# 8. A failed pairing doesn't fail the install: it says how to pair later,
# and setup doesn't run. A CLI already installed is used, not downloaded.
rm -f "$t/cadenza.log" "$t/bin/cadenza-server"
FAKE_LOGIN=fail run --yes --service || { cat "$t/out"; fail "install with a failing login"; }
has "$t/out" "cadenza login http://localhost:24411 --console-key \"$data/console.key\""
lacks "$t/cadenza.log" "setup"
lacks "$t/out" "Downloading cadenza v9.9.9"

# 9. Uninstall keeps settings and data; --purge deletes them.
run --uninstall || fail "uninstall"
[ ! -e "$t/bin/cadenza-server" ] || fail "binary not removed"
[ ! -e "$unit" ] || fail "unit not removed"
[ -f "$envf" ] || fail "uninstall deleted the settings"
run --uninstall --purge --yes || fail "purge"
[ ! -e "$envf" ] || fail "purge kept the settings"
[ ! -e "$home/.local/share/cadenza-server" ] || fail "purge kept the data"
run --uninstall || fail "uninstall with nothing installed"
has "$t/out" "Nothing to uninstall"
lacks "$t/out" "Kept your settings"

# 10. A rerun over an older install updates the server and the CLI in place,
# says so, reminds about backups, keeps the settings and the pairing, and
# restarts the service.
rm -rf "${home:?}" "${t:?}/bin" "${t:?}/cadenza.log" "${t:?}/systemctl.log"
mkdir -p "$data"
echo '{"port": 24411}' >"$data/server.json"
echo 'cz_ck_test' >"$data/console.key"
VER=0.2.11 run --yes --service || { cat "$t/out"; fail "install 0.2.11"; }
has "$t/out" "v0.2.11 is from before releases were signed: only its checksum is checked."
has "$t/out" "Installed $t/bin/cadenza-server"
cp "$envf" "$t/before"
rm -f "$t/cadenza.log" "$t/systemctl.log"
run || { cat "$t/out"; fail "update to 9.9.9"; }
has "$t/out" "Updated cadenza-server v0.2.11 → v9.9.9"
has "$t/out" "Updated cadenza v0.2.11 → v9.9.9"
has "$t/out" "cadenza-server backup <file>"
has "$t/bin/cadenza-server" "cadenza-server 9.9.9"
has "$t/systemctl.log" "--user restart cadenza-server.service"
lacks "$t/cadenza.log" "login"
cmp -s "$envf" "$t/before" || fail "the update rewrote the settings"
# The same version again is a reinstall, said as such.
run || { cat "$t/out"; fail "rerun 9.9.9"; }
has "$t/out" "cadenza-server v9.9.9 was already installed"

# An older release is refused before anything changes; so is a prerelease of
# the version installed.
make_release 9.9.9-rc.1 '{"cadenza":"9.9.9-rc.1"}'
rm -f "$t/systemctl.log"
for older in 0.2.11 9.9.9-rc.1; do
  if VER=$older run --yes --port 8123; then fail "the downgrade to $older must fail"; fi
  has "$t/out" "keeping cadenza-server v9.9.9; refusing to downgrade to v$older"
  lacks "$t/out" "Downloading"
done
has "$t/bin/cadenza-server" "cadenza-server 9.9.9"
cmp -s "$envf" "$t/before" || fail "a refused downgrade changed the settings"
[ ! -e "$t/systemctl.log" ] || fail "a refused downgrade restarted the service"
# A newer CLI stays when the server beside it is updated.
cp "$t/release-0.2.11/pkg/cadenza-server" "$t/bin/"
printf '#!/bin/sh\necho cadenza 10.0.0\n' >"$t/bin/cadenza"
run || { cat "$t/out"; fail "update beside a newer CLI"; }
has "$t/out" "Keeping cadenza v10.0.0: it is newer than v9.9.9."
has "$t/bin/cadenza" "10.0.0"

# 11. A server Homebrew installed is left to Homebrew.
mkdir -p "$t/opt/homebrew/bin"
cp "$t/bin/cadenza-server" "$t/opt/homebrew/bin/"
if env -i PATH="$t/opt/homebrew/bin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_VERSION=v9.9.9 CADENZA_RELEASE_URL="file://$rel" \
  sh "$t/install-server.sh" --yes </dev/null >"$t/out" 2>&1; then fail "a Homebrew install must be left to brew"; fi
has "$t/out" "brew upgrade cadenza-server"

# 12. --port sets the port on a new install: the settings carry it, the
# address needs no saved port, and the CLI pairs at it.
rm -rf "${home:?}" "${t:?}/bin" "${t:?}/cadenza.log" "${t:?}/systemctl.log"
mkdir -p "$data"
echo 'cz_ck_test' >"$data/console.key"
run --yes --service --port 8123 || { cat "$t/out"; fail "install with --port"; }
has "$envf" "CADENZA_ADDR=':8123'"
lacks "$envf" "CADENZA_ADDR is left unset"
[ "$(stat -c %a "$envf")" = 600 ] || fail "env file with a port is not private"
has "$t/out" "fake address address --wait 15"
has "$t/cadenza.log" "login http://localhost:8123 --console-key $data/console.key"

# 13. On an existing install --port changes only the port; new settings
# without --port keep it.
S3_KEYS=1 run --yes --service --no-cli --db postgres --postgres-url 'postgres://u:p@db:5432/c' \
  --storage s3 --s3-bucket cadenza || { cat "$t/out"; fail "new settings over a set port"; }
has "$envf" "CADENZA_ADDR=':8123'"
grep -v '^CADENZA_ADDR=' "$envf" >"$t/before"
run --port 9001 || { cat "$t/out"; fail "change the port"; }
has "$envf" "CADENZA_ADDR=':9001'"
lacks "$envf" ":8123"
grep -v '^CADENZA_ADDR=' "$envf" >"$t/after"
cmp -s "$t/before" "$t/after" || fail "--port alone rewrote other settings"
[ "$(stat -c %a "$envf")" = 600 ] || fail "env file is not private after --port"
has "$t/out" "The server now listens on port 9001."
has "$t/systemctl.log" "--user restart cadenza-server.service"
# A port over an automatic one drops the note that says there is none.
rm -f "$envf"
run --yes --no-service || fail "install with an automatic port"
has "$envf" "CADENZA_ADDR is left unset"
run --no-service --port 9002 || fail "set a port over an automatic one"
has "$envf" "CADENZA_ADDR=':9002'"
lacks "$envf" "CADENZA_ADDR is left unset"

# 14. A port that is not one fails before anything is downloaded.
for bad in 0 70000 80a 08 -1 ""; do
  if run --yes --no-service --port "$bad"; then fail "--port '$bad' must fail"; fi
  lacks "$t/out" "Downloading"
done

# 15. Wrong settings on a new computer leave no binary behind.
rm -rf "${home:?}" "${t:?}/bin" "${t:?}/cadenza.log" "${t:?}/systemctl.log"
if run --yes --no-service --db postgres; then fail "postgres without a URL must fail on a new install"; fi
[ ! -e "$t/bin/cadenza-server" ] || fail "wrong settings still installed the binary"
[ ! -e "$envf" ] || fail "wrong settings still wrote the settings file"

# 16. Without a systemd user session the server runs in the background and
# the CLI is paired with it, as with a service.
touch "$t/no-session"
runs() { [ -s "$t/served" ] && grep -qx -- "$1" "$t/served" && grep -q serve "/proc/$1/cmdline" 2>/dev/null; }
mkdir -p "$data"
echo '{"port": 24411}' >"$data/server.json"
run --yes --service || { cat "$t/out"; fail "install without a user session"; }
state="$home/.config/cadenza-server"
bg="$state/background"
noted() { cut -d' ' -f1 "$bg/process" 2>/dev/null || echo none; }
by_hand() { env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_DATA_DIR="$data" "$t/bin/cadenza-server" serve >/dev/null 2>&1 & hand=$!; until runs "$hand"; do /usr/bin/sleep 0.1; done; }
first=$(noted)
runs "$first" || fail "the server does not run without a user session"
has "$bg/log" "data=$data"
[ "$(stat -c %a "$bg")" = 700 ] || fail "the folder with the server's log is not private"
[ "$(stat -c %a "$bg/log")" = 600 ] || fail "the server's log is not private"
has "$t/out" "Started the server in the background (logs: $bg/log)."
has "$t/out" "After a restart of this computer or container, or a change of the settings, start it again:"
has "$t/out" "fake address address --wait 15"
has "$t/cadenza.log" "login http://localhost:24411 --console-key $data/console.key"
has "$t/cadenza.log" "setup"
lacks "$t/out" "not paired yet"
lacks "$t/out" "<port>"
[ ! -e "$unit" ] || fail "a unit was written without a user session"
# An update ends that process and starts the new version; the pairing stays.
rm "$t/cadenza.log"
run || { cat "$t/out"; fail "update without a user session"; }
second=$(noted)
if runs "$first"; then fail "the old server still runs after an update"; fi
runs "$second" || fail "the new server does not run after an update"
lacks "$t/cadenza.log" "login"
# The command it gives names server.sh, which restarts the server, also while
# it runs, as after a change of the settings. The server gets its own settings,
# not the shell's, and the next update knows it.
line=$(sed -n 's/.*start it again: //p' "$t/out")
same_words "$line" sh "$bg/server.sh" restart || fail "the command that starts the server again"
grep -A 1 'start it again: ' "$t/out" | tail -1 | grep -q '^fake address address ' || fail "more follows the command that starts the server again"
again() { env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_DATABASE=sqlite:/different.db sh "$bg/server.sh" restart; }
again || fail "the command that starts the server again"
third=$(noted)
if runs "$second"; then fail "the restart left the old server running"; fi
runs "$third" || fail "the restart lost the server"
kill "$third"
again || fail "the command that starts a stopped server"
second=$(noted)
runs "$second" || fail "the command did not start a stopped server"
lacks "$bg/log" "different.db"
run || { cat "$t/out"; fail "update of a server started again"; }
if runs "$second"; then fail "an update left the server that was started again"; fi
# After a restart of the computer another process may have the noted number,
# even the same program started by hand. It is not ended, nothing is started
# beside it, and the CLI is not paired with it.
second=$(noted)
started=$(cut -d' ' -f2 "$bg/process")
kill "$second"
by_hand
echo "$hand $started" >"$bg/process"
if run --cli; then fail "an update beside a server started by hand must say that it did not start the new one"; fi
runs "$hand" || fail "the update ended a server it did not start"
[ "$(tail -1 "$t/served")" = "$hand" ] || fail "a second server was started beside one that runs"
has "$t/out" "something else answers at this server's address already"
has "$t/out" "The cadenza CLI is not paired yet: what answers at its address was not started by this script."
lacks "$t/cadenza.log" "login"
run --uninstall || { cat "$t/out"; fail "uninstall beside a server started by hand"; }
runs "$hand" || fail "--uninstall ended a server it did not start"
kill "$hand"
# Once there is a session, the service takes over from the background.
run || { cat "$t/out"; fail "back in the background"; }
third=$(noted)
runs "$third" || fail "the server is not back in the background"
rm "$t/no-session"
run || { cat "$t/out"; fail "update once there is a session"; }
if runs "$third"; then fail "the server runs beside the service"; fi
# From a shell without that session, such as su or cron, nothing is started
# beside the service, and it is said how to restart it.
touch "$t/no-session"
: >"$t/served"
if run; then fail "an update that can't restart the service must say so"; fi
has "$t/out" "systemctl --user restart cadenza-server"
lacks "$t/out" "by hand"
[ ! -s "$t/served" ] || fail "a server was started beside the service"
rm "$unit"
run || { cat "$t/out"; fail "back to no session"; }
third=$(noted)
# --uninstall ends it. Other files beside the settings stay, whatever their names.
echo mine >"$state/server.pid"
echo mine >"$state/server.log"
run --uninstall --purge --yes || { cat "$t/out"; fail "uninstall without a user session"; }
if runs "$third"; then fail "the server still runs after --uninstall"; fi
if [ "$(cat "$state/server.pid" "$state/server.log" 2>/dev/null | grep -c mine)" != 2 ]; then fail "--purge removed files that are not the server's"; fi
[ "$(ls -A "$state")" = "$(printf 'server.log\nserver.pid')" ] || fail "--purge left $(ls -A "$state")"
rm -r "$state"
# A folder of that name that somebody else made is not used.
mkdir -p "$bg"
echo mine >"$bg/log"
if run --yes --service; then fail "a folder that is not the server's must stop the install"; fi
has "$t/out" "$bg is there already and is not this script's"
run --uninstall --purge --yes || { cat "$t/out"; fail "uninstall beside a folder that is not the server's"; }
[ "$(cat "$bg/log")" = mine ] || fail "somebody else's log was changed"
rm -r "$state"
# Another program at the server's port is not taken for the server.
: >"$t/served"
rm -f "$t/cadenza.log"
if run --yes --service --cli --port 11111; then fail "another program at the port must fail the install"; fi
has "$t/out" "something else answers at this server's address already"
[ ! -s "$t/served" ] || fail "a server was started at a port that is in use"
lacks "$t/cadenza.log" "login"
run --uninstall --purge --yes || { cat "$t/out"; fail "uninstall of a server that never started"; }
# A server that stops at once is an error that names the log.
touch "$t/serve-fails"
if run --yes --service; then fail "a background server that stops must fail the install"; fi
has "$t/out" "error: the server did not start. Its log says why: $bg/log"
has "$t/out" "The cadenza CLI is not paired yet: the server is not running."
rm "$t/serve-fails"
rm "$t/no-session"

# 17. --no-service with --cli says the same; without --cli it stays quiet.
rm -rf "${home:?}" "${t:?}/bin" "${t:?}/cadenza.log" "${t:?}/systemctl.log"
run --yes --no-service --cli --port 8123 || { cat "$t/out"; fail "--no-service --cli"; }
[ -x "$t/bin/cadenza" ] || fail "--no-service --cli did not install the CLI"
has "$t/out" "The cadenza CLI is not paired yet: the server is not running."
has "$t/out" "$t/bin/cadenza login http://localhost:8123 --console-key \"$data/console.key\""
[ ! -e "$t/cadenza.log" ] || fail "--no-service --cli ran the CLI"
run --yes --no-service --db sqlite || { cat "$t/out"; fail "--no-service alone"; }
lacks "$t/out" "not paired yet"

# The commands that pair later are right, whatever the folders are called:
# before the server has a port, with one, and after a failed pairing.
# shellcheck disable=SC2016 # the $ is part of the folder's name
odd="$t/pair \$(touch ran) \`touch ran\`; touch ran; "
# pairs_later NAME ADDRESS: the two commands for when no server answers yet.
pairs_later() {
  printed_under "teach your agents" "$t/odd" >"$t/lines"
  same_words "$(sed -n 1p "$t/lines")" "$odd/it's/bin/cadenza" login "$2" --console-key "$odd/data/console.key" || fail "$1: the command that pairs"
  same_words "$(sed -n '2,$p' "$t/lines")" "$odd/it's/bin/cadenza" setup || fail "$1: the command after it"
}
odd_run() {
  env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_VERSION=v9.9.9 CADENZA_RELEASE_URL="file://$t/release-9.9.9" \
    CADENZA_INSTALL_DIR="$odd/it's/bin" CADENZA_CONFIG_DIR="$t/pair-config" ${FAKE_LOGIN:+FAKE_LOGIN=$FAKE_LOGIN} \
    sh "$t/install-server.sh" --yes --cli --data-dir "$odd/data" "$@" </dev/null >"$t/odd" 2>&1 || { cat "$t/odd"; fail "pairing with odd folders: $*"; }
}
odd_run --no-service
pairs_later "without a port" "http://localhost:<port>"
odd_run --no-service --port 8123
pairs_later "with a port" "http://localhost:8123"
FAKE_LOGIN=fail odd_run --service --port 8123
same_words "$(printed_under 'Pair it later with:' "$t/odd")" "$odd/it's/bin/cadenza" login http://localhost:8123 --console-key "$odd/data/console.key" ||
  fail "after a failed pairing: the command that pairs"

# 18. A relative --data-dir is stored in full: the service and the console
# commands start in other folders.
rm -rf "${home:?}" "${t:?}/bin"
mkdir -p "$home" "$t/here"
cd "$t/here"
run --yes --no-service --data-dir './my data' || { cat "$t/out"; fail "a relative data folder"; }
has "$envf" "CADENZA_DATA_DIR='$t/here/my data'"
# shellcheck disable=SC2088 # the script expands this one
run --yes --no-service --data-dir '~/data' || { cat "$t/out"; fail "a data folder under ~"; }
has "$envf" "CADENZA_DATA_DIR='$home/data'"

# 19. Settings an older installer left relative: with the service, a rerun
# writes the folder the service uses; without one it stops before it changes
# anything. --purge never deletes a folder of that name where it runs.
relative() { sed "s|^CADENZA_DATA_DIR=.*|CADENZA_DATA_DIR='data'|" "$envf" >"$t/env" && cat "$t/env" >"$envf"; }
mkdir -p "$t/here/data" "$home/data"
relative
cp "$envf" "$t/before"
if run --port 9001; then fail "a relative data folder with no service must stop the update"; fi
has "$t/out" "run this again with --data-dir and the full path"
cmp -s "$envf" "$t/before" || fail "a stopped update changed the settings"
if run --uninstall --purge --yes; then fail "--purge of a relative folder with no service must fail"; fi
[ -x "$t/bin/cadenza-server" ] || fail "a refused --purge removed the server"
[ -d "$t/here/data" ] || fail "--purge deleted a folder of the same name"
run --yes --service --no-cli --data-dir "$home/data" || { cat "$t/out"; fail "service with a data folder"; }
relative
run || { cat "$t/out"; fail "update with a relative data folder"; }
has "$envf" "CADENZA_DATA_DIR='$home/data'"
has "$t/out" "Your data folder is $home/data"
[ "$(stat -c %a "$envf")" = 600 ] || fail "env file is not private after the data folder"
relative
run --uninstall --purge --yes || { cat "$t/out"; fail "--purge of a relative folder"; }
[ ! -e "$home/data" ] || fail "--purge kept the service's data"
[ -d "$t/here/data" ] || fail "--purge deleted the folder of the same name"
cd "$root"

# 20. All three installers put versions in the same order, pre-releases too.
for script in install-server.sh install-docker.sh deploy/compose/up.sh; do
  sed -n '/^newer_than() {/,/^}/p; /^check_version() {/,/^}/p' "$root/$script" >"$t/order.sh"
  while read -r old new; do
    # shellcheck source=/dev/null
    order() { (. "$t/order.sh"; "$@") 2>/dev/null; }
    order newer_than "v$new" "v$old" || fail "$script: $new is not newer than $old"
    if order newer_than "v$old" "v$new"; then fail "$script: $old is newer than $new"; fi
    if order newer_than "v$old" "v$old"; then fail "$script: $old is newer than itself"; fi
    grep -q '^check_version' "$t/order.sh" || continue
    order check_version "v$old" "v$new" || fail "$script refuses $old to $new"
    if order check_version "v$new" "v$old"; then fail "$script takes $new back to $old"; fi
  done <<EOF
0.3.9 0.4.0-rc.1
0.4.0-alpha 0.4.0-alpha.1
0.4.0-alpha.1 0.4.0-beta
0.4.0-rc.1 0.4.0-rc.2
0.4.0-rc.9 0.4.0-rc.10
0.4.0-rc.2 0.4.0
0.4.0 0.4.1-rc.1
0.9.0 0.10.0
EOF
done

# 21. Relative folders for the settings and the programs are used in full, and
# a % in one is written as systemd reads it.
rm -rf "${home:?}" "${t:?}/bin" "${t:?}/here"
mkdir -p "$home" "$t/here"
(cd "$t/here" && env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_VERSION=v9.9.9 \
  CADENZA_RELEASE_URL="file://$t/release-9.9.9" CADENZA_CONFIG_DIR=./conf CADENZA_INSTALL_DIR=./50%here \
  sh "$t/install-server.sh" --yes --service --no-cli </dev/null >"$t/out" 2>&1) || { cat "$t/out"; fail "relative folders"; }
has "$unit" "EnvironmentFile=$t/here/conf/env"
has "$unit" "ExecStart=\"$t/here/50%%here/cadenza-server\" serve"

# 22. A data folder the settings file can't hold installs nothing.
rm -rf "${home:?}" "${t:?}/bin"
mkdir -p "$home"
if run --yes --no-service --data-dir "$home/it's"; then fail "a data folder with a quote must fail"; fi
has "$t/out" "must not contain a quote"
[ ! -e "$t/bin/cadenza-server" ] || fail "a data folder with a quote still installed the program"
[ ! -e "$home/it's" ] || fail "a data folder with a quote was still made"

# 23. --purge deletes what is the server's and nothing else, also when the
# settings and the data are in a folder with other work.
rm -rf "${home:?}" "${t:?}/bin" "${t:?}/work"
mkdir -p "$home" "$t/work/src"
echo mine >"$t/work/notes.txt"
echo mine >"$t/work/src/main.go"
in_work() {
  (cd "$t/work" && env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_VERSION=v9.9.9 \
    CADENZA_RELEASE_URL="file://$t/release-9.9.9" CADENZA_CONFIG_DIR=./ CADENZA_INSTALL_DIR="$t/bin" \
    sh "$t/install-server.sh" "$@" </dev/null >"$t/out" 2>&1)
}
in_work --yes --no-service --no-cli --data-dir ./ || { cat "$t/out"; fail "install in a work folder"; }
[ -f "$t/work/env" ] || fail "the settings are not in the work folder"
mkdir -p "$t/work/blobs/sha256" "$t/work/.cadenza-backup-1"
mkdir -p "$t/work/blobs/tmp" "$t/work/blobs/damaged-before-restore/ab" "$t/work/.cadenza-restore-22"
for kept in cadenza.db.before-restore cadenza.db.before-restore.1 cadenza.db.before-restore.12; do
  touch "$t/work/$kept" "$t/work/$kept-wal" "$t/work/$kept-shm"
done
touch "$t/work/secret.key" "$t/work/cadenza.db.restoring" "$t/work/console.key.tmp" "$t/work/setup-token"
# Names close to the server's, and a backup, are not the server's.
for mine in backup.tar.gz cadenza.db.before-restore.1.gz my-secret.key .cadenza-backup-notes; do echo mine >"$t/work/$mine"; done
echo mine >"$t/work/blobs/readme"
touch "$t/work/cadenza.db" "$t/work/cadenza.db-wal" "$t/work/cadenza.db.lock" "$t/work/server.json" "$t/work/console.key" "$t/work/env.bak"
in_work --uninstall --purge --yes || { cat "$t/out"; fail "--purge in a work folder"; }
[ "$(cd "$t/work" 2>/dev/null && find . -type f | sort | tr '\n' ' ')" = "./.cadenza-backup-notes ./backup.tar.gz ./blobs/readme ./cadenza.db.before-restore.1.gz ./my-secret.key ./notes.txt ./src/main.go " ] \
  || fail "--purge in a work folder left: $(find "$t/work" 2>&1)"
has "$t/out" "Kept the folder $t/work. In it is what is not the server's: .cadenza-backup-notes, backup.tar.gz, blobs, cadenza.db.before-restore.1.gz, my-secret.key, notes.txt, src"
# Before it starts it says what goes, the key too, and what stays.
has "$t/out" "This deletes for good:"
has "$t/out" "- the server's data in $t/work: "
has "$t/out" "cadenza.db.before-restore,"
has "$t/out" "The server key goes too ($t/work/secret.key). Without it no backup of this server can be restored"
has "$t/out" "Backups and other files you keep elsewhere stay."
said=$(grep -n 'This deletes for good' "$t/out" | cut -d: -f1)
gone=$(grep -n "Removed $t/bin/cadenza-server" "$t/out" | cut -d: -f1)
[ "${said:-99}" -lt "${gone:-0}" ] || fail "--purge says what goes only after it started"

# 23a. On a terminal --purge asks first, and only a yes deletes. --yes and a
# script without a terminal go on. What the settings keep elsewhere is named.
fresh_purge() {
  rm -rf "${home:?}" "${t:?}/bin"
  mkdir -p "$home"
  run --yes --no-service "$@" || { cat "$t/out"; fail "install before --purge"; }
  touch "$home/.local/share/cadenza-server/cadenza.db"
}
answer() { # what is typed
  printf '%s\n' "$1" | env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_INSTALL_DIR="$t/bin" \
    script -qec "sh '$t/install-server.sh' --uninstall --purge" /dev/null >"$t/out" 2>&1 || true
}
for no in "" n; do
  fresh_purge
  answer "$no"
  has "$t/out" "Uninstall and delete this? [y/N]"
  has "$t/out" "Nothing was changed."
  { [ -x "$t/bin/cadenza-server" ] && [ -f "$envf" ] && [ -f "$home/.local/share/cadenza-server/cadenza.db" ]; } || fail "the answer '$no' deleted something"
done
answer y
[ ! -e "$envf" ] || fail "the answer y kept the settings"
[ ! -e "$home/.local/share/cadenza-server" ] || fail "the answer y kept the data"
S3_KEYS=1 fresh_purge --db postgres --postgres-url 'postgres://u:pw-42@db:5432/c' --storage s3 --s3-bucket pictures
setsid -w env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_INSTALL_DIR="$t/bin" sh "$t/install-server.sh" --uninstall --purge </dev/null >"$t/out" 2>&1 \
  || { cat "$t/out"; fail "--purge without a terminal"; }
[ ! -e "$envf" ] || fail "--purge without a terminal kept the settings"
has "$t/out" "The Postgres database stays."
has "$t/out" "The files in the bucket pictures stay."
lacks "$t/out" "pw-42"
# The home folder is never the server's own: its files stay, and it says so.
rm -rf "${home:?}" "${t:?}/bin"
mkdir -p "$home"
run --yes --no-service --data-dir "$home" || fail "install with the data in the home folder"
touch "$home/cadenza.db"
run --uninstall --purge --yes || { cat "$t/out"; fail "--purge with the data in the home folder"; }
has "$t/out" "The server's files in $home stay"
[ -e "$home/cadenza.db" ] || fail "--purge deleted from the home folder"
# Nor is it under another spelling of its path.
for spelled in "$home/." "$home//" "$home/../$(basename "$home")" "/$home" "$t/home-link" "$t/home-link/."; do
  rm -rf "${home:?}" "${t:?}/bin" "${t:?}/home-link"
  mkdir -p "$home"
  ln -s "$home" "$t/home-link"
  run --yes --no-service --data-dir "$spelled" || fail "install with the data in the home folder, written $spelled"
  touch "$home/cadenza.db"
  run --uninstall --purge --yes || { cat "$t/out"; fail "--purge with the data in the home folder, written $spelled"; }
  [ -e "$home/cadenza.db" ] || fail "--purge deleted from the home folder, written $spelled"
done
# A link to a folder elsewhere stays with all that is in it, also when the link is the folder of the files.
rm -rf "${home:?}" "${t:?}/bin" "${t:?}/elsewhere"
mkdir -p "$home" "$t/elsewhere/tmp" "$t/elsewhere/sha256"
echo mine >"$t/elsewhere/tmp/notes.txt"
echo mine >"$t/elsewhere/sha256/list"
run --yes --no-service || fail "install before --purge with a link"
ln -s "$t/elsewhere" "$home/.local/share/cadenza-server/blobs"
run --uninstall --purge --yes || { cat "$t/out"; fail "--purge with a link to a folder elsewhere"; }
[ "$(cat "$t/elsewhere/tmp/notes.txt" "$t/elsewhere/sha256/list" 2>/dev/null | grep -c mine)" = 2 ] \
  || fail "--purge deleted in a folder elsewhere that a link leads to: left $(cd "$t/elsewhere" && find . | sort | tr '\n' ' ')"
has "$t/out" "The link $home/.local/share/cadenza-server/blobs stays, with all that is in the folder it leads to."
# So does one further in, beside what is the server's, and the folder of a server without a service manager.
rm -rf "${home:?}" "${t:?}/bin" "${t:?}/elsewhere"
data="$home/.local/share/cadenza-server"
mkdir -p "$home" "$t/elsewhere"
run --yes --no-service || fail "install before --purge with links further in"
mkdir -p "$data/blobs/tmp"
touch "$data/cadenza.db" "$data/blobs/tmp/part"
echo mine >"$t/elsewhere/log"
grep -m1 '^BACKGROUND_MARK=' "$root/install-server.sh" | cut -d'"' -f2 >"$t/elsewhere/server.sh"
for link in "$data/blobs/sha256" "$data/.cadenza-backup-7" "$home/.config/cadenza-server/background"; do ln -s "$t/elsewhere" "$link"; done
run --uninstall --purge --yes || { cat "$t/out"; fail "--purge with links further in"; }
{ [ -f "$t/elsewhere/log" ] && [ -f "$t/elsewhere/server.sh" ]; } || fail "--purge deleted behind a link further in: left $(ls "$t/elsewhere")"
{ [ ! -e "$data/cadenza.db" ] && [ ! -e "$data/blobs/tmp" ]; } || fail "--purge beside links kept the server's files"
for link in "$data/blobs/sha256" "$data/.cadenza-backup-7" "$home/.config/cadenza-server/background"; do
  [ -L "$link" ] || fail "--purge removed the link $link"
  has "$t/out" "The link $link stays"
done
# A data folder that is itself a link loses the server's files, and the link stays.
rm -rf "${home:?}" "${t:?}/bin" "${t:?}/elsewhere" "${t:?}/data-link"
mkdir -p "$home" "$t/elsewhere"
ln -s "$t/elsewhere" "$t/data-link"
run --yes --no-service --data-dir "$t/data-link/" || fail "install with a link as the data folder"
touch "$t/elsewhere/cadenza.db"
run --uninstall --purge --yes || { cat "$t/out"; fail "--purge with a link as the data folder"; }
{ [ ! -e "$t/elsewhere/cadenza.db" ] && [ -d "$t/elsewhere" ] && [ -L "$t/data-link" ]; } || fail "--purge of a data folder that is a link"
has "$t/out" "Kept the link $t/data-link."
# A data folder that can't be found, as on a disk that is not there now, stops it before anything goes.
rm -rf "${home:?}" "${t:?}/bin" "${t:?}/data-link"
mkdir -p "$home"
run --yes --no-service --data-dir "$t/elsewhere" || fail "install before the data folder is gone"
sed "s|^CADENZA_DATA_DIR=.*|CADENZA_DATA_DIR='$t/data-link'|" "$envf" >"$t/env" && cp "$t/env" "$envf"
ln -s "$t/no-disk" "$t/data-link"
if run --uninstall --purge --yes; then fail "--purge went on without knowing the data folder"; fi
has "$t/out" "can't tell which folder $t/data-link is, so nothing was deleted"
{ [ -e "$envf" ] && [ -x "$t/bin/cadenza-server" ]; } || fail "--purge without knowing the data folder removed something"
# / is never the server's own either. The two scripts ask the same way.
for script in install-server.sh install.sh; do
  { echo 'err() { exit 3; }'; sed -n '/^real_path() {/p; /^is_absent() {/,/^}/p; /^never_ours() {/,/^}/p' "$root/$script"; } >"$t/ours.sh"
  # shellcheck source=/dev/null
  ours() { (set -eu; HOME=$home; . "$t/ours.sh"; if never_ours "$1"; then echo no; else echo yes; fi); }
  for shared in / // /. /usr/.. "$home" "$home/./"; do [ "$(ours "$shared")" = no ] || fail "$script takes $shared for its own"; done
  for own in "$t/bin" "$home/not/there" "$t"; do [ "$(ours "$own")" = yes ] || fail "$script does not take $own for its own"; done
done

# 23b. The installer names the file of the server key and why to keep it.
rm -rf "${home:?}" "${t:?}/bin"
mkdir -p "$home"
key="$home/.local/share/cadenza-server/secret.key"
run --yes --no-service || { cat "$t/out"; fail "install before the first start"; }
has "$t/out" "The server key: $key (the first start makes it)"
has "$t/out" "Without it no backup of this server can be restored"
touch "$key"
run --yes --service || { cat "$t/out"; fail "install with a key"; }
has "$t/out" "The server key: $key"
lacks "$t/out" "the first start makes it"
echo "CADENZA_SECRET_KEY='key-42'" >>"$envf"
run || { cat "$t/out"; fail "update with a key in the settings"; }
has "$t/out" "The server key: CADENZA_SECRET_KEY in $envf"
lacks "$t/out" "key-42"
# A server that has data and no key gets none, so nothing is said of one.
rm -rf "${home:?}" "${t:?}/bin"
mkdir -p "$home/.local/share/cadenza-server"
touch "$home/.local/share/cadenza-server/cadenza.db"
run --yes --no-service || { cat "$t/out"; fail "install over data without a key"; }
lacks "$t/out" "The server key"

# 23c. An update says that the database changes only when it does. Releases
# that don't tell may change it.
for schemas in "76 76 makes no database changes since v0.2.11" "76 77 updates the database when it starts" "- 77 -"; do
  read -r before after says <<EOF
$schemas
EOF
  rm -rf "${home:?}" "${t:?}/bin" "$t/schema-0.2.11"
  mkdir -p "$home"
  VER=0.2.11 run --yes --no-service --no-cli || { cat "$t/out"; fail "install 0.2.11 before schema $after"; }
  [ "$before" = - ] || echo "sqlite $before postgres $before" >"$t/schema-0.2.11"
  echo "sqlite $after postgres $after" >"$t/schema-9.9.9"
  run --no-service || { cat "$t/out"; fail "update to schema $after"; }
  lacks "$t/out" "The new version updates the database when it starts"
  has "$t/out" "A new version may update the database when it starts"
  if [ "$says" = - ]; then lacks "$t/out" "v9.9.9 updates the database"; lacks "$t/out" "makes no database changes"; else has "$t/out" "v9.9.9 $says"; fi
done
rm -f "$t/schema-0.2.11" "$t/schema-9.9.9"

# 24. "Started" is said only of a server that answers. One whose service is
# down is an error that names the log; the CLI is installed, not paired. One
# that runs but doesn't answer yet is reported as that. On Linux and a Mac.
for MAC in "" 1; do
  on=${MAC:+ on a Mac}
  log="journalctl --user -u cadenza-server"
  again="systemctl --user restart cadenza-server"
  if [ -n "$MAC" ]; then
    log="$home/Library/Logs/cadenza-server.log"
    again="launchctl kickstart -k gui/$(id -u)/solutions.mutex.cadenza-server"
  fi
  fresh() { rm -rf "${home:?}" "${t:?}/bin" "$t/cadenza.log"; mkdir -p "$home"; }
  fresh
  run --yes --service --port 8123 || { cat "$t/out"; fail "service install$on"; }
  has "$t/out" "Started the "
  has "$t/out" "$log"
  has "$t/cadenza.log" "login http://localhost:8123"

  # Down, and another program answers at its port.
  fresh
  touch "$t/down"
  if run --yes --service --port 8123; then fail "a server that is down must fail the install$on"; fi
  lacks "$t/out" "Started the"
  lacks "$t/out" "Listening on"
  has "$t/out" "error: the server did not start"
  has "$t/out" "$log"
  has "$t/out" "$again"
  has "$t/out" "The cadenza CLI is not paired yet: the server is not running."
  lacks "$t/cadenza.log" "login"
  rm "$t/down"

  fresh
  touch "$t/no-answer"
  run --yes --service --port 8123 || { cat "$t/out"; fail "a slow server failed the install$on"; }
  lacks "$t/out" "Started the"
  lacks "$t/out" "Listening on"
  has "$t/out" "does not answer yet"
  has "$t/out" "$log"
  has "$t/out" "The cadenza CLI is not paired yet: the server did not come up in time (its logs say why)."
  lacks "$t/cadenza.log" "login"

  # A slow check counts too: about 20 seconds in all, not 20 checks.
  fresh
  touch "$t/slow"
  before=$(cat "$t/clock")
  run --yes --service --port 8123 || { cat "$t/out"; fail "a server with slow checks failed the install$on"; }
  has "$t/out" "does not answer yet"
  took=$(($(cat "$t/clock") - before))
  [ "$took" -le 27 ] || fail "the installer waited $took seconds$on"
  rm "$t/slow"

  # CADENZA_ADDR in this shell is another server's, which answers.
  fresh
  SHELL_ADDR=:11111 run --yes --service || { cat "$t/out"; fail "a slow server failed the install beside another$on"; }
  lacks "$t/out" "Started the"
  has "$t/out" "does not answer yet"
  lacks "$t/cadenza.log" "login"
  rm "$t/no-answer"
  data=$(sed -n "s/^CADENZA_DATA_DIR='\(.*\)'$/\1/p" "$envf")
  mkdir -p "$data"
  echo '{"port": 8124}' >"$data/server.json"
  SHELL_ADDR=:11111 run --yes --service || { cat "$t/out"; fail "update beside another server$on"; }
  has "$t/out" "Started the "
  has "$t/out" "fake address address --wait 15"
  lacks "$t/out" "address of :11111"

  # A server that stops at once, again and again, is down, also when the
  # last look finds it just started.
  fresh
  touch "$t/no-answer" "$t/crashing"
  for start in 0 1 2 3 4; do
    echo "$start" >"$t/clock"
    if run --yes --service --port 8123; then fail "a server that stops again and again must fail the install$on (second $start)"; fi
    has "$t/out" "error: the server did not start"
    lacks "$t/out" "does not answer yet"
  done
  rm "$t/no-answer" "$t/crashing"

  # The restart fails and the old server still answers.
  fresh
  touch "$t/restart-fails"
  if run --yes --service --port 8123; then fail "a failed restart must fail the install$on"; fi
  lacks "$t/out" "Started the"
  lacks "$t/cadenza.log" "login"
  has "$t/out" "could not be restarted"
  has "$t/out" "$log"
  has "$t/out" "$again"
  rm "$t/restart-fails"

  # --purge takes the log launchd kept for the server on a Mac.
  fresh
  run --yes --service --no-cli --port 8123 || { cat "$t/out"; fail "install before --purge$on"; }
  [ -z "$MAC" ] || echo said >"$log"
  run --uninstall --purge --yes || { cat "$t/out"; fail "--purge$on"; }
  [ -z "$MAC" ] || [ ! -e "$log" ] || fail "--purge kept the server's log$on"
done
MAC=""

# systemd refuses the service: its words are shown.
fresh
touch "$t/enable-fails"
if run --yes --service --port 8123; then fail "a service systemd refuses must fail the install"; fi
has "$t/out" "error: systemd refused the service"
has "$t/out" "Failed to enable unit"
rm "$t/enable-fails"

# 25. A new install says what the update check does before the server starts,
# once. Turned off in the shell it is saved, since a service has no shell, and
# also when an existing install is updated.
rm -rf "$home/.config" "${t:?}/bin"
run --yes --service --no-cli || { cat "$t/out"; fail "install with the update check"; }
has "$t/out" "Update check:"
has "$t/out" "add the line CADENZA_UPDATE_CHECK=off to $envf"
[ "$(grep -n 'Update check:' "$t/out" | cut -d: -f1)" -lt "$(grep -n 'Started the systemd' "$t/out" | cut -d: -f1)" ] \
  || fail "the update check is said after the start"
lacks "$envf" "CADENZA_UPDATE_CHECK"
OPT_OUT=CADENZA_UPDATE_CHECK=off run || { cat "$t/out"; fail "update with the update check off"; }
lacks "$t/out" "Update check:"
has "$envf" "CADENZA_UPDATE_CHECK='off'"
has "$envf" "CADENZA_DATA_DIR="
[ "$(stat -c %a "$envf")" = 600 ] || fail "saving the choice changed the env file's mode"
rm -rf "$home/.config" "${t:?}/bin"
OPT_OUT=DO_NOT_TRACK=1 run --yes --no-service || { cat "$t/out"; fail "install with DO_NOT_TRACK"; }
lacks "$t/out" "Update check:"
has "$envf" "DO_NOT_TRACK='1'"
rm -rf "$home/.config" "${t:?}/bin"
mkdir -p "$home/.config/cadenza-server"
echo "CADENZA_ADDR='127.0.0.1:24999'" >"$envf"
run --yes --no-service || { cat "$t/out"; fail "install with settings made by hand"; }
has "$t/out" "Update check:"
rm -rf "$home/.config" "${t:?}/bin"
VER=0.2.11 run --yes --no-service || { cat "$t/out"; fail "install a release without the update check"; }
lacks "$t/out" "Update check:"
# The update that brings the check says it, the next one does not.
run --no-service || { cat "$t/out"; fail "update to a release with the update check"; }
has "$t/out" "Update check:"
run --no-service || { cat "$t/out"; fail "second update with the update check"; }
lacks "$t/out" "Update check:"
# The settings are read as the server reads them, whatever their case.
for line in "CADENZA_UPDATE_CHECK='ON'" 'CADENZA_UPDATE_CHECK="on"' "DO_NOT_TRACK='FALSE'"; do
  rm -rf "$home/.config" "${t:?}/bin"
  mkdir -p "$home/.config/cadenza-server"
  echo "$line" >"$envf"
  run --yes --no-service || { cat "$t/out"; fail "install with $line"; }
  has "$t/out" "Update check:"
done
for line in "CADENZA_UPDATE_CHECK='OFF'" "CADENZA_UPDATE_CHECK='Log'" "DO_NOT_TRACK='True'"; do
  rm -rf "$home/.config" "${t:?}/bin"
  mkdir -p "$home/.config/cadenza-server"
  echo "$line" >"$envf"
  run --yes --no-service || { cat "$t/out"; fail "install with $line"; }
  lacks "$t/out" "Update check:"
done
# An update that breaks off after the new server is in place has saved the
# choice before: here the CLI beside it can't be downloaded.
rm -rf "$home/.config" "${t:?}/bin"
VER=0.2.11 run --yes --no-service || { cat "$t/out"; fail "install before the broken update"; }
printf 'old cli\n' >"$t/bin/cadenza"
chmod +x "$t/bin/cadenza"
mv "$t/release-9.9.9/cadenza_linux_$arch.tar.gz" "$t/cli.tar.gz"
if OPT_OUT=DO_NOT_TRACK=1 run --no-service; then fail "an update without the CLI's archive went on"; fi
mv "$t/cli.tar.gz" "$t/release-9.9.9/cadenza_linux_$arch.tar.gz"
has "$envf" "DO_NOT_TRACK='1'"
# --purge takes the note that it was said, too.
rm -rf "$home/.config" "${t:?}/bin"
run --yes --no-service || { cat "$t/out"; fail "install before --purge"; }
run --uninstall --purge --yes || { cat "$t/out"; fail "--purge after the update check"; }
[ ! -d "$home/.config/cadenza-server" ] || fail "--purge left $(ls -A "$home/.config/cadenza-server")"

# 26. The lines that pair the CLI later are right, whatever the folders
# are called; section 17 has the ones for plain folders.
# shellcheck disable=SC2016 # the signs are part of the folder's name
for odd in "$t/my folder" "$t/a \$(touch pwd) \"b\" it's!"; do
  rm -rf "${home:?}" "$t/cadenza.log"
  mkdir -p "$home"
  case "$odd" in *"'"*) odd_data="$t/x \$(touch pwd) \"y\"!" ;; *) odd_data="$t/Application Support" ;; esac
  env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_VERSION=v9.9.9 CADENZA_RELEASE_URL="file://$t/release-9.9.9" \
    CADENZA_INSTALL_DIR="$odd" sh "$t/install-server.sh" --yes --cli --no-service --port 8123 --data-dir "$odd_data" </dev/null >"$t/out" 2>&1 \
    || { cat "$t/out"; fail "install in $odd"; }
  printed_under 'teach your agents' "$t/out" >"$t/lines"
  same_words "$(sed -n 1p "$t/lines")" "$odd/cadenza" login http://localhost:8123 --console-key "$odd_data/console.key" || fail "$odd: the command that pairs"
  same_words "$(sed -n '2,$p' "$t/lines")" "$odd/cadenza" setup || fail "$odd: the command after it"
done
# The same after a login that failed: with the CLI's whole path when its folder
# is not in PATH. A space alone keeps the double quotes.
rm -rf "${home:?}" "${t:?}/bin"
mkdir -p "$home" "$odd_data"
echo 'cz_ck_test' >"$odd_data/console.key"
FAKE_LOGIN=fail run --yes --service --cli --port 8123 --data-dir "$odd_data" || { cat "$t/out"; fail "a failing login in a folder with an odd name"; }
key_word="'$odd_data/console.key'" # as one word: this name has no single quote
[ "$(grep ' login http.* --console-key ' "$t/out")" = "    $t/bin/cadenza login http://localhost:8123 --console-key $key_word" ] \
  || fail "the line after a failed login: $(grep ' login ' "$t/out")"
rm -f "$t/bin/cadenza-server"
XPATH="$t/bin:" FAKE_LOGIN=fail run --yes --service --cli --port 8123 --data-dir "$odd_data" || { cat "$t/out"; fail "a failing login with the folder in PATH"; }
has "$t/out" "    cadenza login http://localhost:8123 --console-key $key_word"
rm -rf "${home:?}" "$t/my bin"
mkdir -p "$home"
env -i PATH="$t/fakebin:$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_VERSION=v9.9.9 CADENZA_RELEASE_URL="file://$t/release-9.9.9" FAKE_LOGIN=fail \
  CADENZA_INSTALL_DIR="$t/my bin" sh "$t/install-server.sh" --yes --service --cli --port 8123 --data-dir "$odd_data" </dev/null >"$t/out" 2>&1 \
  || { cat "$t/out"; fail "a failing login in an install folder with a space"; }
has "$t/out" "    '$t/my bin/cadenza' login http://localhost:8123 --console-key $key_word"
rm -rf "${home:?}" "${t:?}/bin"
mkdir -p "$home"
run --yes --no-service --cli --data-dir "$t/Application Support" || fail "a data folder with a space"
has "$t/out" "--console-key \"$t/Application Support/console.key\""

# 27. When only the CLI's download breaks off, it says that the server's
# program is new already and what finishes the job, and that does.
# A curl whose download of the file named $2 breaks off, in the folder $1.
breaks_off() {
  mkdir -p "$1"
  cat >"$1/curl" <<EOF
#!/bin/sh
case "\$*" in */"$2 "*) ;; *) exec /usr/bin/curl "\$@" ;; esac
case "\$*" in *'%{http_code}'*) printf 200 ;; esac
echo 'curl: (18) transfer closed with 42 bytes remaining to read' >&2
exit 18
EOF
  chmod +x "$1/curl"
}
new_already="The server's program is new already ($t/bin/cadenza-server, v9.9.9), only the cadenza CLI is not: run this again"
breaks_off "$t/broken" "cadenza_linux_$arch.tar.gz"
fresh
VER=0.2.11 run --yes --service || { cat "$t/out"; fail "install before a broken download"; }
if XPATH="$t/broken:" run; then fail "a broken download of the CLI must fail the update"; fi
has "$t/out" "error: download failed: file://$t/release-9.9.9/cadenza_linux_$arch.tar.gz"
has "$t/out" "$new_already to finish"
has "$t/bin/cadenza-server" "cadenza-server 9.9.9"
run || { cat "$t/out"; fail "the update again"; }
has "$t/bin/cadenza" '{"cadenza":"9.9.9"}'
for how in --service --no-service; do
  fresh
  with="--cli"
  [ "$how" = --service ] || with="--cli --no-service"
  if XPATH="$t/broken:" run --yes "$how" --cli --port 8123; then fail "a broken download of the CLI must fail the install with $how"; fi
  has "$t/out" "$new_already with $with to finish"
  # shellcheck disable=SC2086 # the options it names
  run $with || { cat "$t/out"; fail "the install again $with"; }
  [ -x "$t/bin/cadenza" ] || fail "running it again $with did not install the CLI"
done
# Nothing is new when the server's own download breaks off.
fresh
breaks_off "$t/broken" "cadenza-server_linux_$arch.tar.gz"
if XPATH="$t/broken:" run --yes --no-service; then fail "a broken download must fail the install"; fi
lacks "$t/out" "new already"

# 28. An update and --uninstall take what stopped upgrades left hidden beside
# the program. The file of a process that runs, however old the file is and
# whoever runs the process (1), names an upgrade can't give and the CLI's stay.
# shellcheck disable=SC2086 # the names are words
left_behind() {
  mkdir -p "$t/bin"
  rm -f "$t/bin"/.cadenza*-new-*
  /usr/bin/sleep 0 & over=$!
  wait "$over"
  stay="$$-7 1-7 0012 202612300101 4294967296 $over-07 $over-4294967296 0$over-7 4294967295-7 notes"
  for name in 12 "$over-7" $stay; do echo x >"$t/bin/.cadenza-server-new-$name"; done
  echo x >"$t/bin/.cadenza-new-12"
  for name in 12 $stay; do touch -t 202601010000 "$t/bin/.cadenza-server-new-$name"; done
  touch -t 202601010000 "$t/bin/.cadenza-new-12"
  kept=$({ printf './.cadenza-server-new-%s\n' $stay; echo ./.cadenza-new-12; } | LC_ALL=C sort | tr '\n' ' ')
}
beside() { (cd "$t/bin" && find . -name '.?*' | LC_ALL=C sort | tr '\n' ' '); }
fresh
left_behind
run --yes --no-service --no-cli || { cat "$t/out"; fail "install beside what a stopped upgrade left"; }
[ "$(beside)" = "$kept" ] || fail "an install left: $(beside)"
left_behind
run --uninstall --purge --yes || { cat "$t/out"; fail "--uninstall beside what a stopped upgrade left"; }
[ "$(beside)" = "$kept" ] || fail "--uninstall left: $(beside)"
has "$t/out" "Removed what stopped upgrades left in $t/bin."

if nothing_refused || fail "outside of the test's folder: $(cat "$t/guard/refused")"
[ "$fails" -gt 0 ]; then
  echo "$fails install-server.sh test(s) failed" >&2
  exit 1
fi
echo "install-server.sh: all tests pass"
