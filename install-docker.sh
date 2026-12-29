#!/bin/sh
# Cadenza with Docker, without cloning the repository: downloads the release's
# Compose stacks into a folder and starts one, with the server image from
# ghcr.io. Run it again to update: it keeps .env (the stack, ports, passwords),
# compose.override.yml (your own settings) and your data, and moves the folder
# and the image to the new release. A stack file you edited stays in use, with
# the new release's version beside it.
#
#   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh -s -- postgres-rustfs
#
# Stacks: sqlite (the default), postgres, sqlite-rustfs, postgres-rustfs. The
# README.md it puts in the folder says when to pick which.
#
# Env overrides:
#   CADENZA_VERSION=v0.3.0         a specific release (default: latest)
#   CADENZA_COMPOSE_DIR=~/cadenza  the folder for the stacks and .env
#   CADENZA_SKIP_CHECKSUM=1        install without verifying checksums.txt or its signature (not recommended)
#   CADENZA_SKIP_SIGNATURE=1       install without checking who signed the release (not recommended)
#   CADENZA_UPDATE_CHECK=off       no daily question for the newest version; saved in .env from v0.3.8 on, like DO_NOT_TRACK=1
#                                  (https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md)
#
# Everything runs inside main(), called on the last line, so a download cut off
# mid-transfer executes nothing.
set -eu

REPO="mutex-solutions/cadenza"
ARCHIVE="cadenza-compose.tar.gz"
# SHA-256 of every file the releases before .stack-files put in the folder:
# one that matches was not edited.
RELEASED="
3cd91181caa871af61f34911801d1bd85838a0dd53942f18b16cd32ab93a22e2
2f4406357710518b0b3bc80cf4579b4d62dd9421b97891b29cc0360d9780511f
62a8bd3ede5c59d16a2a66f9bdffb131518b6c7d83ce52c20666be83138f0af3
6d85dc3e19e61de854c4c2c4e793a5506591d779b4f8f8f1b89a26326cc10d98
518adb5170aa2cdc0985651eed9b2a1360c3baffbf0cdc3c1c44c145d786206e
f9c097ec67c4a0d0101629028799302e4327db549475b10be58105856d20de89
3371f891b96d5bf731ba1655f3637970853e69d67ccdd337d5729a6d9efb24f4
654dcca68efd33bd80c226d5de7ea2ddd9b9af6a4c3b35a8a8c3525cb67ec0a5
25253047983ec4a21ecbb1d93a17b06a93a622b472909c3cd7a82e36ff4a1990
5316d64cfa09cbd89f57ddec7cbd420de5a9a674c6106b8200d1fd5989285e92
21285c751b11dff4d205b1ed1a5f3819746488871982b914e5ed2e06211306c5
5c70ae28328b585c4db654ddc85cfea0a2985779f401fd31a40b341aba02329e
"

info() { printf '  %s\n' "$1"; }
err()  { printf 'error: %s\n' "$1" >&2; exit 1; }

# Escape a folder name inside double quotes in a command to paste.
inside_quotes() { printf '%s' "$1" | sed 's/[\\$"`]/\\&/g'; }

main() {
  [ $# -le 1 ] || err "give one stack (sqlite, postgres, sqlite-rustfs, postgres-rustfs)"
  stack="${1:-}"
  case "$stack" in
    ""|sqlite|postgres|sqlite-rustfs|postgres-rustfs) ;;
    -h|--help) usage; return 0 ;;
    *) err "unknown stack \"$stack\" (sqlite, postgres, sqlite-rustfs, postgres-rustfs)" ;;
  esac
  command -v docker >/dev/null 2>&1 || err "Docker is not installed: https://docs.docker.com/get-docker/"
  docker compose version >/dev/null 2>&1 || err "this Docker has no Compose (docker compose): https://docs.docker.com/compose/install/"

  dir="${CADENZA_COMPOSE_DIR:-$HOME/cadenza}"
  if [ -e "$dir" ] && [ ! -f "$dir/up.sh" ] && [ -n "$(ls -A "$dir" 2>/dev/null)" ]; then
    err "$dir has other files in it; set CADENZA_COMPOSE_DIR to a new or empty folder"
  fi

  old=""
  if [ -f "$dir/.env" ]; then
    # The stack comes first; files of your own may follow it.
    current=$(get COMPOSE_FILE | sed 's/[:;].*//')
    case "$current" in
      ""|sqlite.yml|postgres.yml|sqlite-rustfs.yml|postgres-rustfs.yml) ;;
      *) err "check COMPOSE_FILE in $dir/.env before updating" ;;
    esac
    if [ -n "$stack" ] && [ -n "$current" ] && [ "$current" != "$stack.yml" ]; then
      err "this folder already runs $current; keep it or use a new folder"
    fi
    old=$(get CADENZA_VERSION)
  fi
  version="${CADENZA_VERSION:-}"
  if [ -z "$version" ]; then
    info "Finding the latest release…"
    version=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" \
      | grep '"tag_name":' | head -1 | sed -E 's/.*"([^"]+)".*/\1/')
    [ -n "$version" ] || err "could not determine latest version (is a release published?)"
  fi
  check_version "$old" "$version"
  base="${CADENZA_RELEASE_URL:-https://github.com/$REPO/releases/download/$version}"

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  info "Downloading the Compose stacks of Cadenza $version…"
  curl -fsSL "$base/$ARCHIVE" -o "$tmp/$ARCHIVE" \
    || err "download failed: $base/$ARCHIVE (older releases have no Compose stacks to download)"
  verify_checksum
  mkdir "$tmp/stacks"
  tar -xzf "$tmp/$ARCHIVE" -C "$tmp/stacks" || err "extract failed"
  [ -f "$tmp/stacks/up.sh" ] || err "up.sh not found in $ARCHIVE"

  mkdir -p "$dir"
  copy_stacks
  chmod +x "$dir/up.sh"
  # up.sh writes the release to .env once nothing but the start is left; until
  # then the next start stays with the one from before. The up.sh of a release
  # before the update check expects it there.
  pin=""
  if grep -q CADENZA_PIN "$dir/up.sh"; then pin=$version; save_env "$old"; else save_env "$version"; fi
  if [ -z "$old" ]; then
    info "Put the stacks in $dir"
  elif [ "$old" = "$version" ]; then
    info "Cadenza $version was already installed in $dir"
  else
    info "Updating Cadenza $old → $version in $dir"
  fi

  # up.sh fills in the rest of .env and runs docker compose up.
  if [ -n "$stack" ]; then set -- "$stack"; else set --; fi
  CADENZA_PIN="$pin" sh "$dir/up.sh" "$@" || {
    code=$?
    [ -z "$old" ] || [ "$(get CADENZA_VERSION)" != "$old" ] || info "Still Cadenza $old in $dir."
    exit "$code"
  }
  [ -z "$old" ] || return 0
  printf '\n  Next:\n  New server: open the address above and choose a password. It asks for the setup token in the log:\n'
  printf '    cd "%s" && docker compose logs cadenza\n' "$(inside_quotes "$dir")"
  info "On each computer where you use agents, install the CLI:"
  info "  curl -fsSL https://raw.githubusercontent.com/$REPO/main/install.sh | sh"
  info "Follow any PATH instructions, then run:"
  info "  cadenza login $(get CADENZA_PUBLIC_URL)"
  info "  cadenza setup"
  info "Guide: https://mutex.solutions/docs/cadenza/self-host/docker/"
}

# copy_stacks puts the release's files in the folder; .env, compose.override.yml
# and anything else there stay. An edited stack file stays in use, so the server
# comes back with the same ports and settings, and the release's goes beside it.
# up.sh and README.md are replaced, and an edited one is kept beside the new one.
copy_stacks() {
  for f in "$tmp/stacks"/*; do
    [ -f "$f" ] || continue
    name=$(basename "$f")
    if [ ! -f "$dir/$name" ] || cmp -s "$f" "$dir/$name" || released "$dir/$name"; then
      cp "$f" "$dir/"
      continue
    fi
    case "$name" in
      *.yml)
        cp "$f" "$dir/$name.new"
        info "You edited $name, so yours stays in use. The new release's is $name.new."
        info "  To take it: move your changes to compose.override.yml, which updates never touch, then"
        info "  cd \"$(inside_quotes "$dir")\" && mv $name.new $name && ./up.sh" ;;
      *)
        kept="$name.old" n=1
        while [ -e "$dir/$kept" ]; do n=$((n + 1)); kept="$name.old$n"; done
        cp -p "$dir/$name" "$dir/$kept"
        cp "$f" "$dir/"
        info "You edited $name: yours is now $kept, and the new release's is in use." ;;
    esac
  done
  for f in "$tmp/stacks"/*; do
    [ ! -f "$f" ] || sha256_of "$f" || true
  done >"$dir/.stack-files"
}

# released reports whether $1 is as a release put it here, not edited since.
released() {
  sum=$(sha256_of "$1") || return 1
  { printf '%s' "$RELEASED"; cat "$dir/.stack-files" 2>/dev/null || true; } | grep -qx "$sum"
}

get() { sed -n "s/^$1=//p" "$dir/.env" | tail -1; }

usage() {
  cat <<'USAGE'
usage: install-docker.sh [sqlite|postgres|sqlite-rustfs|postgres-rustfs]
Downloads the release's Docker Compose stacks into ~/cadenza (CADENZA_COMPOSE_DIR)
and starts one: sqlite unless you name another, or the one the folder already runs.
CADENZA_VERSION=v0.3.0 picks a release. Run it again to update: your own settings
in .env and compose.override.yml stay.
USAGE
}

# save_env sets the image tag $1 in .env, or none, keeping every other line,
# and with it what this shell says about the update check: no later start has
# the new version without that.
save_env() {
  old_umask=$(umask)
  umask 077
  {
    [ ! -f "$dir/.env" ] || grep -v -e '^CADENZA_VERSION=' ${CADENZA_UPDATE_CHECK:+-e '^CADENZA_UPDATE_CHECK='} \
      ${DO_NOT_TRACK:+-e '^DO_NOT_TRACK='} "$dir/.env" || true
    [ -z "$1" ] || printf 'CADENZA_VERSION=%s\n' "$1"
    [ -z "${CADENZA_UPDATE_CHECK:-}" ] || printf 'CADENZA_UPDATE_CHECK=%s\n' "$CADENZA_UPDATE_CHECK"
    [ -z "${DO_NOT_TRACK:-}" ] || printf 'DO_NOT_TRACK=%s\n' "$DO_NOT_TRACK"
  } >"$dir/.env.tmp"
  umask "$old_umask"
  mv "$dir/.env.tmp" "$dir/.env"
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
  expected=$(awk -v f="$ARCHIVE" '$2 == f || $2 == "*" f { print $1; exit }' "$tmp/checksums.txt")
  [ -n "$expected" ] || err "no checksum for $ARCHIVE in checksums.txt"
  actual=$(sha256_of "$tmp/$ARCHIVE") || err "need sha256sum or shasum to verify the download (or set CADENZA_SKIP_CHECKSUM=1)"
  [ "$actual" = "$expected" ] || err "checksum mismatch for $ARCHIVE: expected $expected, got $actual"
  info "Checksum verified."
}

check_version() {
  case "$1" in ""|latest|"$2") return 0 ;; esac
  if newer_than "$1" "$2"; then
    printf 'error: keeping %s; refusing to downgrade to %s\n' "$1" "$2" >&2
    exit 1
  fi
}

# newer_than reports whether version $1 is newer than $2; an unknown $1 is not.
newer_than() {
  [ -n "$1" ] || return 1
  # This script runs standalone, including on macOS without sort -V.
  LC_ALL=C awk -v old="${1#v}" -v new="${2#v}" 'BEGIN {
    i = index(old, "-"); if (i) { oldpre = substr(old, i + 1); old = substr(old, 1, i - 1) }
    i = index(new, "-"); if (i) { newpre = substr(new, i + 1); new = substr(new, 1, i - 1) }
    split(old, a, "."); split(new, b, ".")
    for (i = 1; i <= 3; i++) {
      if (a[i] + 0 != b[i] + 0) exit !(a[i] + 0 > b[i] + 0)
    }
    # A release is newer than its pre-releases, and rc.10 is newer than rc.9.
    if (oldpre == "" || newpre == "") exit !(oldpre == "" && newpre != "")
    n = split(oldpre, a, "."); m = split(newpre, b, ".")
    for (i = 1; i <= n && i <= m; i++) {
      if (a[i] "" == b[i] "") continue
      x = a[i] ~ /^[0-9]+$/; y = b[i] ~ /^[0-9]+$/
      if (x && y) exit !(a[i] + 0 > b[i] + 0)
      if (x || y) exit !y
      exit !(a[i] "" > b[i] "")
    }
    exit !(n > m)
  }'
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
