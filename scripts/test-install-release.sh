#!/bin/sh
# Tries install.sh on a real, signed release with this system's own tools (a
# Mac's LibreSSL, for one): the release's files install, and files that are
# not the release's are refused with nothing installed. Downloads the release
# once, then installs from a folder.
#
#   sh scripts/test-install-release.sh [version]     (default v0.3.5)
set -u

version=${1:-v0.3.5}
root=$(cd "$(dirname "$0")/.." && pwd)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT

arch=$(uname -m)
case "$arch" in x86_64|amd64) arch=amd64 ;; *) arch=arm64 ;; esac
case "$(uname -s)" in
  Darwin) archive=cadenza_darwin_universal.tar.gz ;;
  *) archive="cadenza_linux_$arch.tar.gz" ;;
esac

mkdir "$t/real" "$t/home"
for f in "$archive" checksums.txt checksums.txt.sigstore.json; do
  curl -fsSL "https://github.com/mutex-solutions/cadenza/releases/download/$version/$f" -o "$t/real/$f" || {
    echo "FAIL: could not download $f of $version"
    exit 1
  }
done

fails=0
fail() {
  echo "FAIL: $1"
  sed 's/^/    /' "$t/out"
  fails=$((fails + 1))
}

# install <case> installs from the folder $t/<case> into $t/bin-<case>.
install() {
  HOME="$t/home" CADENZA_VERSION="$version" CADENZA_RELEASE_URL="file://$t/$1" CADENZA_INSTALL_DIR="$t/bin-$1" \
    CADENZA_NO_GUIDE_REFRESH=1 sh "$root/install.sh" </dev/null >"$t/out" 2>&1
}

# refused <case> <words>: the install fails with these words and leaves no cadenza.
refused() {
  if install "$1"; then fail "$1: installed"; return; fi
  grep -qF -- "$2" "$t/out" || fail "$1: the refusal lacks: $2"
  [ ! -e "$t/bin-$1/cadenza" ] || fail "$1: a cadenza was installed"
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi
}

# 1. The release's own files install, signature checked.
if install real; then
  grep -qF "Signature verified: the release workflow made $version." "$t/out" || fail "real: no signature was checked"
  "$t/bin-real/cadenza" version >/dev/null 2>&1 || fail "real: the installed cadenza does not run"
else
  fail "real: the release's own files were refused"
fi

# 2. Another archive, with checksums.txt changed to fit it: the signature is of another file.
cp -R "$t/real" "$t/both"
printf 'x' >>"$t/both/$archive"
sum=$(sha256_of "$t/both/$archive")
awk -v f="$archive" -v s="$sum" '$2 == f || $2 == "*" f { $1 = s } { print }' "$t/real/checksums.txt" >"$t/both/checksums.txt"
refused both "checksums.txt is not the file that was signed"

# 3. No signature file.
cp -R "$t/real" "$t/unsigned"
rm "$t/unsigned/checksums.txt.sigstore.json"
refused unsigned "has no signature (checksums.txt.sigstore.json), so it is not installed"

# 4. Only the archive changed: the signed checksum does not fit it.
cp -R "$t/real" "$t/archive"
printf 'x' >>"$t/archive/$archive"
refused archive "checksum mismatch for $archive"

if [ "$fails" -gt 0 ]; then
  echo "$fails test(s) of install.sh on $version failed"
  exit 1
fi
echo "install.sh on $version: the release installs, and three changed copies are refused"
