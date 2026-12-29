#!/bin/sh
# cadenza installer: the agent-side command: downloads the latest release for your OS and architecture.
# Run it again to update: it replaces the cadenza already installed, in place, unless that one is newer.
#
#   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
#
# Options:
#   --uninstall     take Cadenza out of your agents (cadenza setup --remove) and delete the program; keeps the pairings
#   --purge         with --uninstall, also delete the pairings and their keys (~/.config/cadenza)
#
#   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh -s -- --uninstall
#
# Env overrides:
#   CADENZA_VERSION=v0.1.0          install this tag, also over a newer one (default: latest)
#   CADENZA_INSTALL_DIR=~/.local/bin   where to put the binary
#   CADENZA_SKIP_CHECKSUM=1         install without verifying checksums.txt or its signature (not recommended)
#   CADENZA_SKIP_SIGNATURE=1        install without checking who signed the release (not recommended)
#
# Everything runs inside main(), called on the last line, so a download cut off
# mid-transfer executes nothing.
set -eu

# Escape a folder name inside double quotes in a command to paste.
inside_quotes() { printf '%s' "$1" | sed 's/[\\$"`]/\\&/g'; }

main() {

REPO="mutex-solutions/cadenza"
BINARY="cadenza"

info()  { printf '  %s\n' "$1"; }
err()   { printf 'error: %s\n' "$1" >&2; exit 1; }

uninstall=0 purge=0
for option in "$@"; do
  case "$option" in
    --uninstall) uninstall=1 ;;
    --purge) purge=1 ;;
    -h|--help) echo "usage: install.sh [--uninstall [--purge]]; the comments at the top of this script explain them"; return 0 ;;
    *) err "unknown option: $option (there are --uninstall and --purge)" ;;
  esac
done
[ "$purge" = 0 ] || [ "$uninstall" = 1 ] || err "--purge goes with --uninstall"
if [ "$uninstall" = 1 ]; then do_uninstall; return 0; fi

# --- Detect OS ---
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux)  os=linux ;;
  darwin) os=darwin ;;
  *) err "unsupported OS: $os" ;;
esac

# --- Detect arch ---
arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) err "unsupported architecture: $arch" ;;
esac

# --- Resolve version ---
version="${CADENZA_VERSION:-}"
if [ -z "$version" ]; then
  info "Finding the latest release…"
  version=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" \
    | grep '"tag_name":' | head -1 | sed -E 's/.*"([^"]+)".*/\1/')
  [ -n "$version" ] || err "could not determine latest version (is a release published?)"
fi

archive="${BINARY}_${os}_${arch}.tar.gz"
if [ "$os" = darwin ]; then
  # macOS ships one universal binary (Intel + Apple silicon).
  archive="${BINARY}_darwin_universal.tar.gz"
fi
base="${CADENZA_RELEASE_URL:-https://github.com/$REPO/releases/download/$version}"
url="$base/$archive"

# --- Install dir: where cadenza already is, so a rerun updates it in place ---
pick_install_dir "update it with: brew upgrade cadenza"
mkdir -p "$install_dir"
old=$(installed_version "$install_dir/$BINARY")
if [ -z "${CADENZA_VERSION:-}" ] && [ -n "$old" ] && older "$version" "$old"; then
  info "Kept cadenza v${old#v}: it is newer than the latest release, $version."
  info "To install $version anyway, run this again with CADENZA_VERSION=$version"
  return 0
fi

# --- Download + extract ---
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
info "Downloading cadenza $version ($os/$arch)…"
code=$(curl -fsSL -w '%{http_code}' "$url" -o "$tmp/$archive") || case "$os:$?:$code" in
  darwin:37:*|darwin:*:404)
    # Releases from before universal binaries have one archive per arch. Only
    # "not found" (37 for a file:// address) means that, not a broken connection.
    archive="${BINARY}_darwin_${arch}.tar.gz"
    url="$base/$archive"
    curl -fsSL "$url" -o "$tmp/$archive" || err "download failed: $url" ;;
  *) err "download failed: $url" ;;
esac

verify_checksum

tar -xzf "$tmp/$archive" -C "$tmp" || err "extract failed"
[ -f "$tmp/$BINARY" ] || err "binary not found in archive"

install -m 0755 "$tmp/$BINARY" "$install_dir/$BINARY" 2>/dev/null \
  || { mv "$tmp/$BINARY" "$install_dir/$BINARY" && chmod 0755 "$install_dir/$BINARY"; }

remove_leftovers "$BINARY" || true

new="v${version#v}"
if [ -n "$old" ] && [ "v${old#v}" = "$new" ]; then
  info "cadenza $new was already installed; reinstalled $install_dir/$BINARY"
elif [ -n "$old" ]; then
  info "Updated cadenza v${old#v} → $new"
else
  info "Installed to $install_dir/$BINARY"
fi

if [ -z "$old" ]; then
  printf '\n  Next: pair this CLI.\n'
  info "Cadenza Hosted: cadenza login https://cadenza.mutex.solutions"
  info "Your own server: cadenza login <address> (use the address your server prints)"
  info "After pairing, run: cadenza setup"
  info "Guide: https://mutex.solutions/docs/cadenza/start/quickstart/"
fi

# shellcheck disable=SC2016 # $PATH is printed for the user to paste
case ":$PATH:" in
  *":$install_dir:"*) ;;
  *) printf '\n  To use cadenza in this terminal, run this first:\n    export PATH="%s:$PATH"\n' "$(inside_quotes "$install_dir")" ;;
esac
}

# pick_install_dir sets install_dir to the folder cadenza is in or goes to. It
# stops for a cadenza Homebrew installed, and says $1.
pick_install_dir() {
  found=$(command -v "$BINARY" 2>/dev/null || true)
  if [ -n "$found" ]; then
    case "$found $(readlink "$found" 2>/dev/null || true)" in
      */Cellar/*|*/homebrew/*|*/linuxbrew/*) err "cadenza was installed with Homebrew; $1" ;;
    esac
  fi
  install_dir="${CADENZA_INSTALL_DIR:-}"
  if [ -z "$install_dir" ]; then
    if [ -n "$found" ] && [ -w "$(dirname "$found")" ]; then
      install_dir=$(dirname "$found")
    elif [ -w "/usr/local/bin" ] 2>/dev/null; then
      install_dir="/usr/local/bin"
    else
      install_dir="$HOME/.local/bin"
    fi
  fi
  case "$install_dir" in /*) ;; *) install_dir="$(pwd)/${install_dir#./}" ;; esac # for the PATH line
}

# cli_files is the one list of what the CLI keeps in its config folder, as
# extended regular expressions for whole names. --purge deletes these and
# nothing else. internal/cli/uninstall_test.go compares it with what the CLI
# writes.
cli_files() {
  cat <<'LIST'
config\.json
machine\.key
installed\.json
cadenza\.md
keys
sessions
locks
\.?config\.lock
\.tmp-[0-9]+
LIST
}

# real_path prints the folder $1 from the root without links, "." and "..".
# It uses cd because the realpath of macOS differs from the one of Linux.
real_path() { [ -n "$1" ] && (CDPATH="" cd -P -- "$1" 2>/dev/null && pwd -P); }

# is_absent reports whether there is surely nothing at $1: no link that leads
# nowhere, such as to a disk that is not there now, and no folder on the way
# that can't be looked into.
is_absent() {
  near=$1
  until [ -e "$near" ] || [ -L "$near" ]; do near=$(dirname "$near"); done
  [ "$near" != "$1" ] && [ -d "$near" ] && [ -x "$near" ]
}

# never_ours reports whether the folder $1 is / or the home folder, however it
# is written. When it can't tell, it stops the script.
never_ours() {
  if is_absent "$1"; then return 1; fi
  real=$(real_path "$1") || err "can't tell which folder $1 is, so nothing was deleted. Check that it is there and that you may open it, then run this again"
  real_home=$(real_path "$HOME") || err "can't tell which folder your home folder $HOME is, so nothing was deleted"
  case "$real" in /|//|"$real_home") return 0 ;; esac
  # One folder can have two paths, as on a disk that ignores case.
  # shellcheck disable=SC3013 # a shell without -ef goes by the paths
  [ "$real" -ef / ] 2>/dev/null || [ "$real" -ef "$real_home" ] 2>/dev/null
}

# up_to reports whether $2 is a number from 0 to $1 as a program writes it,
# without leading zeros.
up_to() {
  case "$2" in ""|*[!0-9]*|0?*|???????????*) return 1 ;; esac
  [ "$2" -le "$1" ]
}

# has_ended reports whether there is surely no process $1. kill also fails for
# another user's process, so its reason counts.
has_ended() {
  up_to 2147483647 "$1" || return 1
  case "$(LC_ALL=C; export LC_ALL; kill -0 "$1" 2>&1)" in *"No such process"*) return 0 ;; *) return 1 ;; esac
}

# remove_leftovers deletes the new programs that upgrades of $1 left hidden in
# the install folder when they were stopped, and tells by its status whether
# there were any. A file goes only when its whole name is one an upgrade
# gives, .$1-new-<process>-<number> (without the process up to v0.3.23), it is
# a plain file of this user, and that process has surely ended. Only a name
# without a process goes by time: once nothing touched the file for a minute.
# internal/selfupdate/leftover.go has the same rule.
remove_leftovers() {
  gone=1
  for part in "$install_dir/.$1-new-"*; do
    numbers=${part#"$install_dir/.$1-new-"}
    case "$numbers" in *-*) process=${numbers%%-*} ;; *) process="" ;; esac
    up_to 4294967295 "${numbers#"$process"-}" || continue
    # shellcheck disable=SC3067 # every sh of Linux and macOS has -O
    if [ -L "$part" ] || [ ! -f "$part" ] || [ ! -O "$part" ]; then continue; fi
    case "$numbers" in
      *-*) has_ended "$process" || continue ;;
      *) [ -n "$(find "$part" -mmin +1 2>/dev/null)" ] || continue ;;
    esac
    if rm -f "$part" 2>/dev/null; then gone=0; fi
  done
  return $gone
}

# do_uninstall removes the CLI from this computer.
do_uninstall() {
  pick_install_dir "remove it with: cadenza setup --remove && brew uninstall cadenza"
  config_dir="${CADENZA_CONFIG_DIR:-${XDG_CONFIG_HOME:-$HOME/.config}/cadenza}"
  bin="$install_dir/$BINARY"
  # Known before anything goes: these are never the CLI's own folder.
  shared=0
  if [ "$purge" = 1 ] && never_ours "$config_dir"; then shared=1; fi
  if [ -x "$bin" ]; then
    # Only the program knows where it put its guide, so it takes it out first.
    if [ ! -f "$config_dir/installed.json" ] && [ ! -f "$config_dir/cadenza.md" ]; then
      :
    elif CADENZA_NO_GUIDE_REFRESH=1 "$bin" setup --remove >/dev/null; then
      info "Took the Cadenza guide out of your agents."
    else
      err "cadenza setup --remove failed, so nothing was removed. Fix what it says above, then run this again"
    fi
    projects=$(sed -n 's/.*"dir": *"\(.*\)".*/\1/p' "$config_dir/installed.json" 2>/dev/null | sort -u)
    [ -z "$projects" ] || info "The guide stays in the projects you added it to: $(printf '%s\n' "$projects" | paste -sd ' ' -)"
    rm -f "$bin" "$bin.old"
    info "Removed $bin"
  else
    info "No cadenza in $install_dir."
  fi
  ! remove_leftovers "$BINARY" || info "Removed what stopped upgrades left in $install_dir."
  if [ ! -d "$config_dir" ]; then return 0; fi
  if [ "$purge" = 0 ]; then
    info "Kept your pairings in $config_dir; --uninstall --purge deletes them."
    return 0
  fi
  if [ "$shared" = 1 ]; then
    info "Your pairings in $config_dir stay: that folder is not the CLI's own, so delete them yourself."
    return 0
  fi
  # shellcheck disable=SC2010 # whole names against a fixed list
  ls -A "$config_dir" | grep -Ex "$(cli_files)" | while IFS= read -r name; do rm -rf "${config_dir:?}/$name"; done
  info "Deleted the pairings in $config_dir"
  # shellcheck disable=SC2012 # the names are only shown
  rmdir "$config_dir" 2>/dev/null || info "Kept the folder $config_dir. In it is what is not the CLI's: $(ls -A "$config_dir" | paste -sd ' ' -)"
  info "A server still lists this computer until you remove it there: Settings → Devices."
}

# installed_version prints the version the cadenza at $1 reports, from the
# JSON ({"cadenza":"0.2.11"}) or plain text ("cadenza 0.2.11") of any
# release, or nothing.
installed_version() {
  [ -x "$1" ] || return 0
  CADENZA_NO_GUIDE_REFRESH=1 "$1" version 2>/dev/null \
    | sed -n 's/^[^0-9]*\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*[-0-9A-Za-z.]*\).*/\1/p' | head -1
}

# older succeeds when version $1 comes before $2 in semantic versioning order:
# 0.9.0 before 0.10.0, and 1.0.0-rc.2 before 1.0.0-rc.10 before 1.0.0.
older() {
  awk -v a="${1#v}" -v b="${2#v}" '
    function cmp(x, y,   xn, yn) {
      xn = x ~ /^[0-9]+$/; yn = y ~ /^[0-9]+$/
      if (xn && yn) return (x + 0 < y + 0) ? -1 : (x + 0 > y + 0)
      if (xn != yn) return xn ? -1 : 1
      return (x "" < y "") ? -1 : (x "" > y "")
    }
    BEGIN {
      sub(/\+.*/, "", a); sub(/\+.*/, "", b)
      ap = bp = ""
      if (i = index(a, "-")) { ap = substr(a, i + 1); a = substr(a, 1, i - 1) }
      if (i = index(b, "-")) { bp = substr(b, i + 1); b = substr(b, 1, i - 1) }
      split(a, x, "."); split(b, y, ".")
      for (i = 1; i <= 3; i++) if (c = cmp(x[i] + 0, y[i] + 0)) exit c > 0
      if (ap == "" || bp == "") exit !(ap != "" && bp == "")
      n = split(ap, x, "."); m = split(bp, y, ".")
      for (i = 1; i <= n && i <= m; i++) if (c = cmp(x[i], y[i])) exit c > 0
      exit !(n < m)
    }'
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d' ' -f1
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | cut -d' ' -f1
  else
    return 1
  fi
}

verify_checksum() {
  if [ "${CADENZA_SKIP_CHECKSUM:-}" = "1" ]; then
    info "Checksum and signature checks skipped (CADENZA_SKIP_CHECKSUM=1)."
    return 0
  fi
  curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" \
    || err "could not download checksums.txt (set CADENZA_SKIP_CHECKSUM=1 to install anyway)"
  verify_signature
  expected=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1; exit }' "$tmp/checksums.txt")
  [ -n "$expected" ] || err "no checksum for $archive in checksums.txt"
  actual=$(sha256_of "$tmp/$archive") || err "need sha256sum or shasum to verify the download (or set CADENZA_SKIP_CHECKSUM=1)"
  [ "$actual" = "$expected" ] || err "checksum mismatch for $archive: expected $expected, got $actual"
  info "Checksum verified."
}

# From FIRST_SIGNED on, the release workflow signs checksums.txt (SECURITY.md,
# "Supply chain"); an older release is installed only when CADENZA_VERSION names it.
FIRST_SIGNED=0.3.5
SIGNER="https://github.com/mutex-solutions/cadenza/.github/workflows/release.yml"
ISSUER="https://token.actions.githubusercontent.com"

# verify_signature checks that checksums.txt.sigstore.json is that workflow's
# signature of checksums.txt: its certificate comes from Sigstore, names the
# workflow at this version's tag, and its key signed this file. The
# certificate lives ten minutes, so it is checked at the moment it was made.
verify_signature() {
  if [ "${CADENZA_SKIP_SIGNATURE:-}" = "1" ]; then
    info "Signature check skipped (CADENZA_SKIP_SIGNATURE=1)."
    return 0
  fi
  if older_than "$version" "$FIRST_SIGNED"; then
    [ -n "${CADENZA_VERSION:-}" ] \
      || err "the latest release, $version, has no signature: releases are signed from v$FIRST_SIGNED on. To install it anyway, name it: CADENZA_VERSION=$version"
    info "$version is from before releases were signed: only its checksum is checked."
    return 0
  fi
  command -v openssl >/dev/null 2>&1 \
    || err "need openssl to check the signature of the release (install openssl, or set CADENZA_SKIP_SIGNATURE=1 to go on without the check)"
  s="$tmp/signature"
  mkdir -p "$s/none"
  # Only "not found" (37 for a file:// address) means unsigned; a busy server or a broken connection does not.
  code=$(curl -fsSL -w '%{http_code}' "$base/checksums.txt.sigstore.json" -o "$s/bundle" 2>"$s/why") || case "$?:$code" in
    37:*|*:404) err "release $version has no signature (checksums.txt.sigstore.json), so it is not installed. $REPORT" ;;
    *) err "could not download the signature of release $version (checksums.txt.sigstore.json), so it is not installed. Try again later ($(cat "$s/why"))" ;;
  esac
  bundle_field rawBytes >"$s/leaf.der" || true
  openssl x509 -inform DER -in "$s/leaf.der" -out "$s/leaf.pem" 2>/dev/null || bad_signature "it holds no certificate"
  sigstore_ca | awk -v dir="$s" '/BEGIN/ { n++ } { print >(dir "/ca" n ".pem") }'
  at=$(openssl x509 -in "$s/leaf.pem" -noout -startdate | LC_ALL=C awk '{
    sub(/^notBefore=/, ""); split($3, t, ":"); y = $4
    m = (index("JanFebMarAprMayJunJulAugSepOctNovDec", $1) + 2) / 3
    if (m <= 2) { y--; m += 12 }
    days = 365 * y + int(y / 4) - int(y / 100) + int(y / 400) + int((153 * (m - 3) + 2) / 5) + $2 - 719469
    printf "%.0f", days * 86400 + t[1] * 3600 + t[2] * 60 + t[3] }')
  [ "$(openssl verify -CApath "$s/none" -CAfile "$s/ca1.pem" -untrusted "$s/ca2.pem" -attime "$at" "$s/leaf.pem" 2>/dev/null)" = "$s/leaf.pem: OK" ] \
    || bad_signature "its certificate is not from Sigstore"
  openssl x509 -in "$s/leaf.pem" -noout -text >"$s/leaf.txt"
  [ "$(after_line 'X509v3 Subject Alternative Name:' <"$s/leaf.txt")" = "URI:$SIGNER@refs/tags/v${version#v}" ] \
    || bad_signature "it was not made by the release workflow for $version"
  [ "$(after_line '1.3.6.1.4.1.57264.1.1:' <"$s/leaf.txt")" = "$ISSUER" ] \
    || bad_signature "GitHub does not vouch for its signer"
  openssl x509 -in "$s/leaf.pem" -noout -pubkey >"$s/key.pem"
  bundle_field signature >"$s/sig"
  [ "$(openssl dgst -sha256 -verify "$s/key.pem" -signature "$s/sig" "$tmp/checksums.txt" 2>/dev/null)" = "Verified OK" ] \
    || bad_signature "checksums.txt is not the file that was signed"
  info "Signature verified: the release workflow made $version."
}

REPORT="Report it at https://github.com/mutex-solutions/cadenza/issues"
bad_signature() { err "the signature of release $version is wrong ($1), so it is not installed. $REPORT"; }

# bundle_field prints the bytes of base64 field $1 of the signature file.
bundle_field() {
  tr -d ' \t\r\n' <"$s/bundle" | sed -n 's/.*"'"$1"'":"\([A-Za-z0-9+\/=]*\)".*/\1/p' | openssl base64 -d -A
}

# after_line prints the line after the first one that is $1, both without
# the spaces around them and the first without a trailing "critical".
after_line() {
  awk -v want="$1" '{ gsub(/^ +| +$/, "") } found { print; exit } { sub(/ critical$/, "") } $0 == want { found = 1 }'
}

# older_than reports whether release $1 (v1.2.3, with or without a suffix)
# comes before $2 (1.2.3); a name that is no version does not.
older_than() {
  awk -v a="${1#v}" -v b="$2" 'BEGIN {
    sub(/-.*/, "", a); if (a !~ /^[0-9]+\.[0-9]+\.[0-9]+$/) exit 1
    split(a, x, "."); split(b, y, ".")
    for (i = 1; i <= 3; i++) if (x[i] + 0 != y[i] + 0) exit !(x[i] + 0 < y[i] + 0)
    exit 1 }'
}

# Sigstore's certificate authority: its root, then its intermediate. Both end
# in October 2031.
sigstore_ca() {
  cat <<'PEM'
-----BEGIN CERTIFICATE-----
MIIB9zCCAXygAwIBAgIUALZNAPFdxHPwjeDloDwyYChAO/4wCgYIKoZIzj0EAwMw
KjEVMBMGA1UEChMMc2lnc3RvcmUuZGV2MREwDwYDVQQDEwhzaWdzdG9yZTAeFw0y
MTEwMDcxMzU2NTlaFw0zMTEwMDUxMzU2NThaMCoxFTATBgNVBAoTDHNpZ3N0b3Jl
LmRldjERMA8GA1UEAxMIc2lnc3RvcmUwdjAQBgcqhkjOPQIBBgUrgQQAIgNiAAT7
XeFT4rb3PQGwS4IajtLk3/OlnpgangaBclYpsYBr5i+4ynB07ceb3LP0OIOZdxex
X69c5iVuyJRQ+Hz05yi+UF3uBWAlHpiS5sh0+H2GHE7SXrk1EC5m1Tr19L9gg92j
YzBhMA4GA1UdDwEB/wQEAwIBBjAPBgNVHRMBAf8EBTADAQH/MB0GA1UdDgQWBBRY
wB5fkUWlZql6zJChkyLQKsXF+jAfBgNVHSMEGDAWgBRYwB5fkUWlZql6zJChkyLQ
KsXF+jAKBggqhkjOPQQDAwNpADBmAjEAj1nHeXZp+13NWBNa+EDsDP8G1WWg1tCM
WP/WHPqpaVo0jhsweNFZgSs0eE7wYI4qAjEA2WB9ot98sIkoF3vZYdd3/VtWB5b9
TNMea7Ix/stJ5TfcLLeABLE4BNJOsQ4vnBHJ
-----END CERTIFICATE-----
-----BEGIN CERTIFICATE-----
MIICGjCCAaGgAwIBAgIUALnViVfnU0brJasmRkHrn/UnfaQwCgYIKoZIzj0EAwMw
KjEVMBMGA1UEChMMc2lnc3RvcmUuZGV2MREwDwYDVQQDEwhzaWdzdG9yZTAeFw0y
MjA0MTMyMDA2MTVaFw0zMTEwMDUxMzU2NThaMDcxFTATBgNVBAoTDHNpZ3N0b3Jl
LmRldjEeMBwGA1UEAxMVc2lnc3RvcmUtaW50ZXJtZWRpYXRlMHYwEAYHKoZIzj0C
AQYFK4EEACIDYgAE8RVS/ysH+NOvuDZyPIZtilgUF9NlarYpAd9HP1vBBH1U5CV7
7LSS7s0ZiH4nE7Hv7ptS6LvvR/STk798LVgMzLlJ4HeIfF3tHSaexLcYpSASr1kS
0N/RgBJz/9jWCiXno3sweTAOBgNVHQ8BAf8EBAMCAQYwEwYDVR0lBAwwCgYIKwYB
BQUHAwMwEgYDVR0TAQH/BAgwBgEB/wIBADAdBgNVHQ4EFgQU39Ppz1YkEZb5qNjp
KFWixi4YZD8wHwYDVR0jBBgwFoAUWMAeX5FFpWapesyQoZMi0CrFxfowCgYIKoZI
zj0EAwMDZwAwZAIwPCsQK4DYiZYDPIaDi5HFKnfxXx6ASSVmERfsynYBiX2X6SJR
nZU84/9DZdnFvvxmAjBOt6QpBlc4J/0DxvkTCqpclvziL6BCCPnjdlIB3Pu3BxsP
mygUY7Ii2zbdCdliiow=
-----END CERTIFICATE-----
PEM
}

main "$@"
