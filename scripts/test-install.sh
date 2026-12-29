#!/bin/sh
# Tests install.sh against fake releases on disk: no network. Linux only (the
# CI runner). Releases from 0.3.5 on are signed by a stand-in for Sigstore
# (scripts/test-signing.sh), which the tested copy of install.sh trusts.
#   sh scripts/test-install.sh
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

# shellcheck source=scripts/test-signing.sh
. "$root/scripts/test-signing.sh"
make_ca "$t/ca"
trusting "$t/ca" "$root/install.sh" >"$t/install.sh"

# CADENZA_TEST_AS=darwin tries a Mac's names on Linux: uname answers as a Mac does.
as=
if [ "${CADENZA_TEST_AS:-}" = darwin ]; then
  as="$t/as"
  mkdir -p "$as"
  # shellcheck disable=SC2016 # the stand-in script is written as is
  printf '#!/bin/sh\ncase "$1" in -m) echo arm64 ;; *) echo Darwin ;; esac\n' >"$as/uname"
  chmod +x "$as/uname"
  PATH="$as:$PATH"
fi

# The archive install.sh asks for on this system: one for both chips on a Mac.
arch=$(uname -m)
case "$arch" in x86_64|amd64) arch=amd64 ;; *) arch=arm64 ;; esac
case "$(uname -s)" in Darwin) plat=darwin_universal ;; *) plat="linux_$arch" ;; esac

# Fake releases holding a stand-in cadenza that prints its version: 0.2.11 as
# plain text, as old releases did, and 9.9.9 as JSON.
make_release() {
  rel="$t/release-$1"
  mkdir -p "$rel/pkg"
  # shellcheck disable=SC2016 # the stand-in script is written as is
  printf '#!/bin/sh\n[ "$1" = version ] && echo '"'%s'"'\nexit 0\n' "$2" >"$rel/pkg/cadenza"
  chmod +x "$rel/pkg/cadenza"
  tar -czf "$rel/cadenza_$plat.tar.gz" -C "$rel/pkg" cadenza
  (cd "$rel" && sha256sum "cadenza_$plat.tar.gz" >checksums.txt)
  case "$1" in 0.2.*) ;; *) sign_release "$t/ca" "$rel" "$1" ;; esac
}
make_release 0.2.11 'cadenza 0.2.11'
make_release 9.9.9 '{"cadenza":"9.9.9"}'

home="$t/home"
mkdir -p "$home"
# run installs release $VER (default 9.9.9); $DIR, when set, is CADENZA_INSTALL_DIR,
# $SCRIPT another copy of install.sh, $SET one more setting.
run() {
  env -i PATH="${XPATH:-}${as:+$as:}${BIN:-$t/guard:/usr/bin:/bin}" HOME="$home" ${TMPDIR:+TMPDIR=$TMPDIR} \
    CADENZA_VERSION="v${VER:-9.9.9}" CADENZA_RELEASE_URL="file://$t/release-${VER:-9.9.9}" \
    ${DIR:+CADENZA_INSTALL_DIR=$DIR} ${SET:+"$SET"} sh "${SCRIPT:-$t/install.sh}" </dev/null >"$t/out" 2>&1
}

# 1. A first install says where it went and how to pair.
VER=0.2.11 DIR="$t/bin" run || { cat "$t/out"; fail "first install"; }
has "$t/out" "Installed to $t/bin/cadenza"
has "$t/out" "Next: pair this CLI."
has "$t/out" "cadenza login https://cadenza.mutex.solutions"
has "$t/out" "https://mutex.solutions/docs/cadenza/start/quickstart/"
[ "$(tail -1 "$t/out")" = "    export PATH=\"$t/bin:\$PATH\"" ] || fail "PATH fix must come last"
has "$t/bin/cadenza" "cadenza 0.2.11"
has "$t/out" "v0.2.11 is from before releases were signed: only its checksum is checked."

odd="$t/\$HOME"
VER=0.2.11 DIR="$odd" run || fail "a dollar in the folder's name"
line=$(printed_under 'in this terminal, run this first:' "$t/out")
same_words "$line" export "PATH=$odd:$path_here" || fail "the line for the PATH"

# 2. A rerun updates it in place, says from which version, and keeps the pairing.
DIR="$t/bin" run || { cat "$t/out"; fail "update"; }
has "$t/out" "Updated cadenza v0.2.11 → v9.9.9"
has "$t/out" "Signature verified: the release workflow made v9.9.9."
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
cp "$t/release-9.9.9/cadenza_$plat.tar.gz" "$t/archive"
cp "$t/release-0.2.11/cadenza_$plat.tar.gz" "$t/release-9.9.9/"
if DIR="$t/bin" run; then fail "bad checksum must fail"; fi
has "$t/out" "checksum mismatch"
has "$t/bin/cadenza" "cadenza 0.2.11"
cp "$t/archive" "$t/release-9.9.9/cadenza_$plat.tar.gz"

# refused runs the install of 9.9.9 over 0.2.11, which must stop saying $1 and
# leave 0.2.11 in place.
refused() {
  if DIR="$t/bin" run; then fail "must not install: $1"; fi
  has "$t/out" "$1"
  has "$t/bin/cadenza" "cadenza 0.2.11"
}
rel="$t/release-9.9.9"
cp "$rel/checksums.txt.sigstore.json" "$t/good-signature"

# 7. A release that should be signed and has no signature is not installed.
rm "$rel/checksums.txt.sigstore.json"
refused "release v9.9.9 has no signature (checksums.txt.sigstore.json), so it is not installed."

# 8. CADENZA_SKIP_SIGNATURE=1 installs it on its checksum alone, and says so.
SET=CADENZA_SKIP_SIGNATURE=1 DIR="$t/bin" run || { cat "$t/out"; fail "install without the signature check"; }
has "$t/out" "Signature check skipped (CADENZA_SKIP_SIGNATURE=1)."
has "$t/out" "Checksum verified."
VER=0.2.11 DIR="$t/bin" run || fail "back to 0.2.11"

# 9. Without openssl it stops and says what is missing.
mkdir "$t/tools"
ln -s /usr/bin/* "$t/tools/" 2>/dev/null || true
ln -s /bin/* "$t/tools/" 2>/dev/null || true
rm -f "$t/tools/openssl"
cp "$t/good-signature" "$rel/checksums.txt.sigstore.json"
if BIN="$t/tools" DIR="$t/bin" run; then fail "must not install without openssl"; fi
has "$t/out" "need openssl to check the signature of the release"
has "$t/out" "CADENZA_SKIP_SIGNATURE=1"
has "$t/bin/cadenza" "cadenza 0.2.11"

# 10. Files changed after signing are not installed, even with matching checksums.
cp "$rel/checksums.txt" "$t/sums"
printf '#!/bin/sh\necho changed\n' >"$rel/pkg/cadenza"
tar -czf "$rel/cadenza_$plat.tar.gz" -C "$rel/pkg" cadenza
(cd "$rel" && sha256sum "cadenza_$plat.tar.gz" >checksums.txt)
refused "the signature of release v9.9.9 is wrong (checksums.txt is not the file that was signed)"
lacks "$t/out" "Checksum verified."

# 11. Nor is a release signed by anyone but the release workflow for that version.
sign_release "$t/ca" "$rel" 9.9.8
refused "the signature of release v9.9.9 is wrong (it was not made by the release workflow for v9.9.9)"
SIGN_AS="$signer@refs/heads/v9.9.9" sign_release "$t/ca" "$rel" 9.9.9
refused "it was not made by the release workflow for v9.9.9"
SIGN_AS="https://github.com/someone/cadenza/.github/workflows/release.yml@refs/tags/v9.9.9" sign_release "$t/ca" "$rel" 9.9.9
refused "it was not made by the release workflow for v9.9.9"
SIGN_ISSUER=https://accounts.example.com sign_release "$t/ca" "$rel" 9.9.9
refused "the signature of release v9.9.9 is wrong (GitHub does not vouch for its signer)"

# 12. Nor one whose certificate is not from the authority install.sh knows.
make_ca "$t/other"
sign_release "$t/other" "$rel" 9.9.9
refused "the signature of release v9.9.9 is wrong (its certificate is not from Sigstore)"
echo '<html>Not Found</html>' >"$rel/checksums.txt.sigstore.json"
refused "the signature of release v9.9.9 is wrong (it holds no certificate)"

# 13. The right signature installs it again.
sign_release "$t/ca" "$rel" 9.9.9
DIR="$t/bin" run || { cat "$t/out"; fail "install after signing again"; }
has "$t/bin/cadenza" "echo changed"

# 14. A latest release from before signing is installed only when named.
mkdir "$t/web"
cat >"$t/web/curl" <<'SH'
#!/bin/sh
case "$*" in *api.github.com*) echo '"tag_name": "v0.2.11",'; exit 0 ;; esac
exec /usr/bin/curl "$@"
SH
chmod +x "$t/web/curl"
if env -i PATH="$t/web:${as:+$as:}$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_RELEASE_URL="file://$t/release-0.2.11" CADENZA_INSTALL_DIR="$t/bin" \
  sh "$t/install.sh" </dev/null >"$t/out" 2>&1; then fail "an unsigned latest release must be named"; fi
has "$t/out" "the latest release, v0.2.11, has no signature"
has "$t/out" "name it: CADENZA_VERSION=v0.2.11"
has "$t/bin/cadenza" "echo changed"

# 15. install.sh as it ships checks a real keyless signature against Sigstore's
# real certificates: GoReleaser's v2.20.7, signed the way Cadenza's releases are.
real="$t/release-2.20.7"
mkdir "$real"
cp "$rel/cadenza_$plat.tar.gz" "$real/"
cp "$root/internal/selfupdate/testdata/goreleaser-checksums.txt" "$real/checksums.txt"
cp "$root/internal/selfupdate/testdata/goreleaser-checksums.txt.sigstore.json" "$real/checksums.txt.sigstore.json"
sed 's|^SIGNER=.*|SIGNER="https://github.com/goreleaser/goreleaser/.github/workflows/release.yml"|' "$root/install.sh" >"$t/theirs.sh"
if SCRIPT="$t/theirs.sh" VER=2.20.7 DIR="$t/bin" run; then fail "their checksums do not name our archive"; fi
has "$t/out" "Signature verified: the release workflow made v2.20.7."
has "$t/out" "no checksum for cadenza_$plat.tar.gz"
if SCRIPT="$root/install.sh" VER=2.20.7 DIR="$t/bin" run; then fail "their signature is not ours"; fi
has "$t/out" "it was not made by the release workflow for v2.20.7"
echo >>"$real/checksums.txt"
if SCRIPT="$t/theirs.sh" VER=2.20.7 DIR="$t/bin" run; then fail "a changed file"; fi
has "$t/out" "checksums.txt is not the file that was signed"

# 16. A signature file that could not be fetched is no unsigned release: it
# says to try again, not to report the release. Only "not found" is unsigned.
VER=0.2.11 DIR="$t/bin" run || fail "back to 0.2.11"
for status in 503 000; do
  signature_answers "$t/busy" "$status"
  XPATH="$t/busy:" refused "could not download the signature of release v9.9.9 (checksums.txt.sigstore.json), so it is not installed. Try again later (curl: ("
  lacks "$t/out" "has no signature"
  lacks "$t/out" "Report it"
done
signature_answers "$t/busy" 404
XPATH="$t/busy:" refused "release v9.9.9 has no signature (checksums.txt.sigstore.json), so it is not installed. Report it"

# 17. Without CADENZA_VERSION an older release never replaces a newer cadenza,
# and an older cadenza is updated. A stand-in curl names the latest release;
# each is signed as itself.
make_release 9.9.9 '{"cadenza":"9.9.9"}'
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
  (sign_release "$t/ca" "$rel" "$2") # it sets variables of its own
  env -i PATH="$t/fakebin:${as:+$as:}$t/guard:/usr/bin:/bin" HOME="$home" ${TMPDIR:+TMPDIR=$TMPDIR} CADENZA_INSTALL_DIR="$t/newer" \
    CADENZA_RELEASE_URL="file://$t/release-9.9.9" sh "$t/install.sh" </dev/null >"$t/out" 2>&1 || { cat "$t/out"; fail "$1 with latest $2"; }
}
while read -r installed release; do
  latest "$installed" "$release"
  has "$t/out" "Kept cadenza v$installed: it is newer than the latest release, v$release."
  has "$t/out" "CADENZA_VERSION=v$release"
  has "$t/newer/cadenza" "cadenza $installed"
done <<EOF
0.10.0 0.9.0
1.0.0 0.99.99
0.4.4 0.4.4-rc.1
0.4.5-rc.1 0.4.4
0.4.4-rc.10 0.4.4-rc.2
0.4.4-rc.1 0.4.4-beta.9
EOF
while read -r installed release; do
  latest "$installed" "$release"
  has "$t/out" "Updated cadenza v$installed → v$release"
  has "$t/newer/cadenza" '{"cadenza":"9.9.9"}'
done <<EOF
0.9.0 0.10.0
0.4.4-rc.1 0.4.4
0.4.4 0.4.5-rc.1
0.4.4-rc.2 0.4.4-rc.10
EOF
latest 0.4.4 0.4.4
has "$t/out" "cadenza v0.4.4 was already installed"
sign_release "$t/ca" "$rel" 9.9.9

# 18. A relative CADENZA_INSTALL_DIR is named in full, so the PATH line works
# from every folder.
mkdir -p "$t/here"
cd "$t/here"
DIR=./bin run || { cat "$t/out"; fail "a relative install folder"; }
has "$t/out" "export PATH=\"$t/here/bin:"

# 19. --uninstall takes the guide out of the agents, deletes the program and
# installs nothing; the pairings stay until --purge.
cd "$t"
conf="$home/.config/cadenza"
paired() {
  rm -rf "$t/gone" "$conf" "$t/cli.log"
  mkdir -p "$t/gone" "$conf/keys" "$conf/sessions"
  printf '#!/bin/sh\necho "$*" >>"%s"\n[ ! -e "%s" ]\n' "$t/cli.log" "$t/setup-fails" >"$t/gone/cadenza"
  chmod +x "$t/gone/cadenza"
  touch "$conf/config.json" "$conf/machine.key" "$conf/keys/a.key" "$conf/cadenza.md" "$conf/config.lock"
  printf '{\n  "installs": [\n    {\n      "agent": "codex",\n      "dir": "/work/my app",\n      "version": "0.3.0"\n    }\n  ]\n}\n' >"$conf/installed.json"
}
remove() {
  env -i PATH="${as:+$as:}$t/guard:/usr/bin:/bin" HOME="$home" CADENZA_INSTALL_DIR="$t/gone" CADENZA_VERSION=v9.9.9 ${CONF:+CADENZA_CONFIG_DIR="$CONF"} \
    CADENZA_RELEASE_URL="file://$t/release-9.9.9" sh "$t/install.sh" "$@" </dev/null >"$t/out" 2>&1
}
paired
remove --uninstall || { cat "$t/out"; fail "--uninstall"; }
[ ! -e "$t/gone/cadenza" ] || fail "--uninstall left the program"
lacks "$t/out" "Downloading"
[ "$(cat "$t/cli.log" 2>/dev/null)" = "setup --remove" ] || fail "--uninstall did not take the guide out"
has "$t/out" "The guide stays in the projects you added it to: /work/my app"
has "$t/out" "Kept your pairings in $conf"
[ -f "$conf/keys/a.key" ] || fail "--uninstall deleted a pairing"
remove --uninstall || { cat "$t/out"; fail "--uninstall again"; }
has "$t/out" "No cadenza in $t/gone."
paired
echo mine >"$conf/notes.txt"
remove --uninstall --purge || { cat "$t/out"; fail "--uninstall --purge"; }
[ "$(ls -A "$conf")" = notes.txt ] || fail "--purge left $(ls -A "$conf")"
has "$t/out" "In it is what is not the CLI's: notes.txt"
has "$t/out" "Settings → Devices"
paired
remove --uninstall --purge || fail "--purge of only the CLI's files"
[ ! -e "$conf" ] || fail "--purge left $conf"
# The home folder is never the CLI's own, however it is written, and a folder that can't be found stops it.
rm -f "$t/home-link"
ln -s "$home" "$t/home-link"
ln -s "$t/no-disk" "$t/lost"
for spelled in "$home" "$home/." "$home//" "$home/../$(basename "$home")" "$t/home-link"; do
  paired
  mkdir -p "$home/keys"
  echo mine >"$home/keys/mine"
  CONF="$spelled" remove --uninstall --purge || { cat "$t/out"; fail "--purge with the settings in the home folder, written $spelled"; }
  [ -e "$home/keys/mine" ] || fail "--purge deleted from the home folder, written $spelled"
  has "$t/out" "Your pairings in $spelled stay"
done
rm -rf "$home/keys"
paired
if CONF="$t/lost" remove --uninstall --purge; then fail "--purge went on without knowing the folder"; fi
has "$t/out" "can't tell which folder $t/lost is, so nothing was deleted"
[ -x "$t/gone/cadenza" ] || fail "--purge without knowing the folder removed the program"
# Without the guide out it stops, so nothing is left without its program.
paired
touch "$t/setup-fails"
if remove --uninstall --purge; then fail "--uninstall went on when the guide stayed"; fi
{ [ -x "$t/gone/cadenza" ] && [ -f "$conf/machine.key" ]; } || fail "a stopped --uninstall removed something"
rm "$t/setup-fails"
# Homebrew removes its own, and a word it doesn't know installs nothing.
if env -i PATH="$t/opt/homebrew/bin:${as:+$as:}$t/guard:/usr/bin:/bin" HOME="$home" sh "$t/install.sh" --uninstall </dev/null >"$t/out" 2>&1; then fail "a Homebrew install must be left to brew"; fi
has "$t/out" "brew uninstall cadenza"
for wrong in --remove --purge; do
  rm -rf "$t/gone"
  if remove "$wrong"; then fail "$wrong alone must fail"; fi
  [ ! -e "$t/gone/cadenza" ] || fail "$wrong installed cadenza"
done

# 20. A download that breaks off gives its own reason, on a Mac too: another
# name for the archive is tried only for a release that lacks the first.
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
VER=0.2.11 DIR="$t/bin" run || fail "back to 0.2.11"
breaks_off "$t/broken" "cadenza_$plat.tar.gz"
XPATH="$t/broken:" refused "error: download failed: file://$t/release-9.9.9/cadenza_$plat.tar.gz"
has "$t/out" "curl: (18) transfer closed"
[ "$(grep -c '^curl: ' "$t/out")" = 1 ] || fail "the reason is not the only one: $(cat "$t/out")"
if [ "$plat" = darwin_universal ]; then
  mv "$rel/cadenza_$plat.tar.gz" "$rel/cadenza_darwin_arm64.tar.gz"
  (cd "$rel" && sha256sum cadenza_darwin_arm64.tar.gz >checksums.txt)
  sign_release "$t/ca" "$rel" 9.9.9
  DIR="$t/bin" run || { cat "$t/out"; fail "a release with one archive for each chip"; }
  has "$t/bin/cadenza" '{"cadenza":"9.9.9"}'
fi

# 21. An install and --uninstall take what stopped upgrades left hidden beside
# the program, and nothing else: no name an upgrade can't give, no link or
# folder, and not the file of a process that runs, however old the file is and
# whoever runs the process (1).
# shellcheck disable=SC2086 # the names are words
left_behind() {
  rm -rf "${t:?}/gone"
  mkdir -p "$t/gone/.cadenza-new-56"
  sleep 0 & over=$!
  wait "$over"
  stay="$$-7 1-7 0012 202612300101 4294967296 $over-07 $over-4294967296 0$over-7 4294967295-7 12.bak 1-2-3 notes"
  for name in 12 "$over-7" 34 $stay; do echo x >"$t/gone/.cadenza-new-$name"; done
  for name in 12 $stay; do touch -t 202601010000 "$t/gone/.cadenza-new-$name"; done
  echo x >"$t/gone/.cadenza-server-new-12"
  ln -s .cadenza-new-notes "$t/gone/.cadenza-new-78"
  touch -t 202601010000 "$t/gone/.cadenza-server-new-12"
  kept=$({ printf '.cadenza-new-%s\n' 34 56 78 $stay; echo .cadenza-server-new-12; } | LC_ALL=C sort)
}
# shellcheck disable=SC2010 # the names are known
beside() { (cd "$t/gone" && LC_ALL=C ls -A | grep -vx cadenza); }
make_release 9.9.9 '{"cadenza":"9.9.9"}'
left_behind
DIR="$t/gone" run || { cat "$t/out"; fail "install beside what a stopped upgrade left"; }
[ "$(beside)" = "$kept" ] || fail "an install left: $(beside)"
left_behind
remove --uninstall || { cat "$t/out"; fail "--uninstall beside what a stopped upgrade left"; }
[ "$(beside)" = "$kept" ] || fail "--uninstall left: $(beside)"
has "$t/out" "Removed what stopped upgrades left in $t/gone."
remove --uninstall || fail "--uninstall with nothing left"
lacks "$t/out" "Removed what stopped upgrades"

if nothing_refused || fail "outside of the test's folder: $(cat "$t/guard/refused")"
[ "$fails" -gt 0 ]; then
  echo "$fails install.sh test(s) failed" >&2
  exit 1
fi
echo "install.sh: all tests pass"
