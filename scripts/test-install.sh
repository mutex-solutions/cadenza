#!/bin/sh
# Tests install.sh against fake releases on disk: no network. Linux only (the
# CI runner).
#   sh scripts/test-install.sh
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

# Fake releases holding a stand-in cadenza that prints its version: 0.2.11 as
# plain text, as old releases did, and 9.9.9 as JSON.
make_release() {
  rel="$t/release-$1"
  mkdir -p "$rel/pkg"
  # shellcheck disable=SC2016 # the stand-in script is written as is
  printf '#!/bin/sh\n[ "$1" = version ] && echo '"'%s'"'\nexit 0\n' "$2" >"$rel/pkg/cadenza"
  chmod +x "$rel/pkg/cadenza"
  tar -czf "$rel/cadenza_linux_$arch.tar.gz" -C "$rel/pkg" cadenza
  (cd "$rel" && sha256sum "cadenza_linux_$arch.tar.gz" >checksums.txt)
}
make_release 0.2.11 'cadenza 0.2.11'
make_release 9.9.9 '{"cadenza":"9.9.9"}'

home="$t/home"
mkdir -p "$home"
# run installs release $VER (default 9.9.9); $DIR, when set, is CADENZA_INSTALL_DIR.
run() {
  env -i PATH="${XPATH:-}/usr/bin:/bin" HOME="$home" ${TMPDIR:+TMPDIR=$TMPDIR} \
    CADENZA_VERSION="v${VER:-9.9.9}" CADENZA_RELEASE_URL="file://$t/release-${VER:-9.9.9}" \
    ${DIR:+CADENZA_INSTALL_DIR=$DIR} sh "$root/install.sh" </dev/null >"$t/out" 2>&1
}

# 1. A first install says where it went and how to pair.
VER=0.2.11 DIR="$t/bin" run || { cat "$t/out"; fail "first install"; }
has "$t/out" "Installed to $t/bin/cadenza"
has "$t/out" "Next: pair this CLI."
has "$t/out" "cadenza login https://cadenza.mutex.solutions"
has "$t/out" "https://mutex.solutions/docs/cadenza/start/quickstart/"
[ "$(tail -1 "$t/out")" = "    export PATH=\"$t/bin:\$PATH\"" ] || fail "PATH fix must come last"
has "$t/bin/cadenza" "cadenza 0.2.11"

# 2. A rerun updates it in place, says from which version, and keeps the pairing.
DIR="$t/bin" run || { cat "$t/out"; fail "update"; }
has "$t/out" "Updated cadenza v0.2.11 → v9.9.9"
lacks "$t/out" "Next: pair this CLI."
has "$t/bin/cadenza" '{"cadenza":"9.9.9"}'

# 3. The same version again is a reinstall, said as such.
DIR="$t/bin" run || { cat "$t/out"; fail "reinstall"; }
has "$t/out" "cadenza v9.9.9 was already installed"

# 4. Without CADENZA_INSTALL_DIR it updates the cadenza on the PATH where it is.
mkdir -p "$t/other"
cp "$t/release-0.2.11/pkg/cadenza" "$t/other/cadenza"
XPATH="$t/other:" run || { cat "$t/out"; fail "update on the PATH"; }
has "$t/out" "Updated cadenza v0.2.11 → v9.9.9"
lacks "$t/out" "export PATH="
has "$t/other/cadenza" '{"cadenza":"9.9.9"}'

# 5. A cadenza Homebrew installed is left to Homebrew.
mkdir -p "$t/opt/homebrew/bin"
cp "$t/release-0.2.11/pkg/cadenza" "$t/opt/homebrew/bin/cadenza"
if XPATH="$t/opt/homebrew/bin:" run; then fail "a Homebrew install must be left to brew"; fi
has "$t/out" "brew upgrade cadenza"
has "$t/opt/homebrew/bin/cadenza" "cadenza 0.2.11"

# 6. A bad checksum stops the install and leaves the old binary.
VER=0.2.11 DIR="$t/bin" run || fail "back to 0.2.11"
cp "$t/release-9.9.9/checksums.txt" "$t/sums"
sed 's/^[0-9a-f]*/0000000000000000000000000000000000000000000000000000000000000000/' "$t/sums" >"$t/release-9.9.9/checksums.txt"
if DIR="$t/bin" run; then fail "bad checksum must fail"; fi
has "$t/out" "checksum mismatch"
has "$t/bin/cadenza" "cadenza 0.2.11"
cp "$t/sums" "$t/release-9.9.9/checksums.txt"

# 7. Without CADENZA_VERSION an older release never replaces a newer cadenza,
# and an older cadenza is updated. A stand-in curl names the latest release.
mkdir -p "$t/fakebin"
cat >"$t/fakebin/curl" <<EOF
#!/bin/sh
case "\$*" in *api.github.com*) echo '  "tag_name": "v'"\$(cat "$t/latest")"'",'; exit 0 ;; esac
exec /usr/bin/curl "\$@"
EOF
chmod +x "$t/fakebin/curl"
# latest INSTALLED LATEST runs the installer over a cadenza INSTALLED.
latest() {
  mkdir -p "$t/newer"
  printf '#!/bin/sh\necho "cadenza %s"\n' "$1" >"$t/newer/cadenza"
  chmod +x "$t/newer/cadenza"
  echo "$2" >"$t/latest"
  env -i PATH="$t/fakebin:/usr/bin:/bin" HOME="$home" ${TMPDIR:+TMPDIR=$TMPDIR} CADENZA_INSTALL_DIR="$t/newer" \
    CADENZA_RELEASE_URL="file://$t/release-9.9.9" sh "$root/install.sh" </dev/null >"$t/out" 2>&1 || { cat "$t/out"; fail "$1 with latest $2"; }
}
while read -r installed release; do
  latest "$installed" "$release"
  has "$t/out" "Kept cadenza v$installed: it is newer than the latest release, v$release."
  has "$t/out" "CADENZA_VERSION=v$release"
  has "$t/newer/cadenza" "cadenza $installed"
done <<EOF
0.10.0 0.9.0
1.0.0 0.99.99
0.3.4 0.3.4-rc.1
0.3.5-rc.1 0.3.4
0.3.4-rc.10 0.3.4-rc.2
0.3.4-rc.1 0.3.4-beta.9
EOF
while read -r installed release; do
  latest "$installed" "$release"
  has "$t/out" "Updated cadenza v$installed → v$release"
  has "$t/newer/cadenza" '{"cadenza":"9.9.9"}'
done <<EOF
0.9.0 0.10.0
0.3.4-rc.1 0.3.4
0.3.4 0.3.5-rc.1
0.3.4-rc.2 0.3.4-rc.10
EOF
latest 0.3.4 0.3.4
has "$t/out" "cadenza v0.3.4 was already installed"
# 8. A relative CADENZA_INSTALL_DIR is named in full, so the PATH line works
# from every folder.
mkdir -p "$t/here"
cd "$t/here"
DIR=./bin run || { cat "$t/out"; fail "a relative install folder"; }
has "$t/out" "export PATH=\"$t/here/bin:"

if [ "$fails" -gt 0 ]; then
  echo "$fails install.sh test(s) failed" >&2
  exit 1
fi
echo "install.sh: all tests pass"
