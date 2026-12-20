#!/bin/sh
# Tests install-server.sh against a fake release on disk: no network, and a
# fake systemctl so no real service is touched. Linux only (the CI runner).
#   sh scripts/test-install-server.sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
fails=0
fail() { printf 'FAIL: %s\n' "$1" >&2; fails=$((fails + 1)); }
has() { grep -qF -- "$2" "$1" || fail "$1 lacks: $2"; }
lacks() { if grep -qF -- "$2" "$1"; then fail "$1 has: $2"; fi; }

arch=$(uname -m)
case "$arch" in x86_64|amd64) arch=amd64 ;; *) arch=arm64 ;; esac

# The fake release: an archive holding a stand-in binary, and its checksum.
rel="$t/release"
mkdir -p "$rel/pkg" "$t/fakebin"
printf '#!/bin/sh\necho cadenza-server test\n' >"$rel/pkg/cadenza-server"
chmod +x "$rel/pkg/cadenza-server"
tar -czf "$rel/cadenza-server_linux_$arch.tar.gz" -C "$rel/pkg" cadenza-server
(cd "$rel" && sha256sum "cadenza-server_linux_$arch.tar.gz" >checksums.txt)

# A systemctl that records what it was asked.
cat >"$t/fakebin/systemctl" <<EOF
#!/bin/sh
echo "\$*" >>"$t/systemctl.log"
EOF
chmod +x "$t/fakebin/systemctl"

home="$t/home"
mkdir -p "$home"
run() {
  env -i PATH="$t/fakebin:/usr/bin:/bin" HOME="$home" \
    CADENZA_VERSION=v9.9.9 CADENZA_RELEASE_URL="file://$rel" CADENZA_INSTALL_DIR="$t/bin" \
    ${S3_KEYS:+CADENZA_S3_ACCESS_KEY=ak CADENZA_S3_SECRET_KEY=s3-secret-42} \
    sh "$root/install-server.sh" "$@" </dev/null >"$t/out" 2>&1
}
envf="$home/.config/cadenza-server/env"

# 1. The defaults: SQLite and files on disk, no service.
run --yes --no-service || { cat "$t/out"; fail "default install"; }
[ -x "$t/bin/cadenza-server" ] || fail "binary not installed"
has "$envf" "CADENZA_DATA_DIR='$home/.local/share/cadenza-server'"
lacks "$envf" "CADENZA_DATABASE="
lacks "$envf" "CADENZA_S3_BUCKET="
lacks "$envf" "CADENZA_ADDR="
[ "$(stat -c %a "$envf")" = 600 ] || fail "env file is not private"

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
cmp -s "$envf" "$t/before" || fail "upgrade rewrote the settings"

# 4. Missing values fail instead of guessing.
if run --yes --no-service --db postgres; then fail "postgres without a URL must fail"; fi
if run --yes --no-service --storage s3; then fail "s3 without keys must fail"; fi
if run --yes --db mysql; then fail "unknown database must fail"; fi

# 5. A bad checksum stops the install.
cp "$rel/checksums.txt" "$t/sums"
sed 's/^[0-9a-f]*/0000000000000000000000000000000000000000000000000000000000000000/' "$t/sums" >"$rel/checksums.txt"
if run --yes --no-service --db sqlite; then fail "bad checksum must fail"; fi
has "$t/out" "checksum mismatch"
cp "$t/sums" "$rel/checksums.txt"

# 6. The systemd user service reads the env file; the address is shown.
mkdir -p "$home/.local/share/cadenza-server"
echo '{"port": 24411}' >"$home/.local/share/cadenza-server/server.json"
run --yes --service --db sqlite --storage disk || { cat "$t/out"; fail "service install"; }
unit="$home/.config/systemd/user/cadenza-server.service"
has "$unit" "EnvironmentFile=$envf"
has "$unit" "ExecStart=\"$t/bin/cadenza-server\" serve"
has "$t/systemctl.log" "--user restart cadenza-server.service"
has "$t/out" "http://localhost:24411"

# 7. Uninstall keeps settings and data; --purge deletes them.
run --uninstall || fail "uninstall"
[ ! -e "$t/bin/cadenza-server" ] || fail "binary not removed"
[ ! -e "$unit" ] || fail "unit not removed"
[ -f "$envf" ] || fail "uninstall deleted the settings"
run --uninstall --purge || fail "purge"
[ ! -e "$envf" ] || fail "purge kept the settings"
[ ! -e "$home/.local/share/cadenza-server" ] || fail "purge kept the data"

if [ "$fails" -gt 0 ]; then
  echo "$fails install-server.sh test(s) failed" >&2
  exit 1
fi
echo "install-server.sh: all tests pass"
