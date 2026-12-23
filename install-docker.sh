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
#   CADENZA_SKIP_CHECKSUM=1        install without verifying checksums.txt (not recommended)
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
  pin_version
  if [ -z "$old" ]; then
    info "Put the stacks in $dir"
  elif [ "$old" = "$version" ]; then
    info "Cadenza $version was already installed in $dir"
  else
    info "Updating Cadenza $old → $version in $dir"
  fi

  # up.sh fills in the rest of .env and runs docker compose up.
  if [ -n "$stack" ]; then sh "$dir/up.sh" "$stack"; else sh "$dir/up.sh"; fi
  [ -z "$old" ] || return 0
  printf '\n  Next:\n  New server: open the address above and choose a password. It asks for the setup token in the log:\n'
  printf '    cd "%s" && docker compose logs cadenza\n' "$dir"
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
        info "  cd \"$dir\" && mv $name.new $name && ./up.sh" ;;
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

# pin_version sets the release's image tag in .env, keeping every other line.
pin_version() {
  old_umask=$(umask)
  umask 077
  {
    [ ! -f "$dir/.env" ] || grep -v '^CADENZA_VERSION=' "$dir/.env" || true
    printf 'CADENZA_VERSION=%s\n' "$version"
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
    info "Checksum verification skipped (CADENZA_SKIP_CHECKSUM=1)."
    return 0
  fi
  curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" \
    || err "could not download checksums.txt (set CADENZA_SKIP_CHECKSUM=1 to install anyway)"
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

main "$@"
