#!/bin/sh
# Cadenza with Docker, without cloning the repository: downloads the release's
# Compose stacks into a folder and starts one, with the server image from
# ghcr.io. Run it again to update: it keeps .env (the stack, ports, passwords)
# and your data, and moves the folder and the image to the new release.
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
    current=$(get COMPOSE_FILE)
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
  # Only the stacks' own files are copied: .env and anything else in the folder stay.
  for f in "$tmp/stacks"/*; do
    [ ! -f "$f" ] || cp "$f" "$dir/"
  done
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

get() { sed -n "s/^$1=//p" "$dir/.env" | tail -1; }

usage() {
  cat <<'USAGE'
usage: install-docker.sh [sqlite|postgres|sqlite-rustfs|postgres-rustfs]
Downloads the release's Docker Compose stacks into ~/cadenza (CADENZA_COMPOSE_DIR)
and starts one: sqlite unless you name another, or the one the folder already runs.
CADENZA_VERSION=v0.3.0 picks a release. Run it again to update.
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
  # Both scripts run standalone, including on macOS without sort -V.
  if ! awk -v old="${1#v}" -v new="${2#v}" 'BEGIN {
    split(old, a, /[.-]/); split(new, b, /[.-]/)
    for (i = 1; i <= 3; i++) {
      if (a[i] + 0 != b[i] + 0) exit (a[i] + 0 > b[i] + 0)
    }
    exit (new ~ /-/)
  }'; then
    printf 'error: keeping %s; refusing to downgrade to %s\n' "$1" "$2" >&2
    exit 1
  fi
}

main "$@"
