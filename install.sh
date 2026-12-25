#!/bin/sh
# cadenza installer: the agent-side command: downloads the latest release for your OS and architecture.
# Run it again to update: it replaces the cadenza already installed, in place, unless that one is newer.
#
#   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
#
# Env overrides:
#   CADENZA_VERSION=v0.1.0          install this tag, also over a newer one (default: latest)
#   CADENZA_INSTALL_DIR=~/.local/bin   where to put the binary
#   CADENZA_SKIP_CHECKSUM=1         install without verifying checksums.txt (not recommended)
#
# Everything runs inside main(), called on the last line, so a download cut off
# mid-transfer executes nothing.
set -eu

main() {

REPO="mutex-solutions/cadenza"
BINARY="cadenza"

info()  { printf '  %s\n' "$1"; }
err()   { printf 'error: %s\n' "$1" >&2; exit 1; }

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
found=$(command -v "$BINARY" 2>/dev/null || true)
if [ -n "$found" ]; then
  case "$found $(readlink "$found" 2>/dev/null || true)" in
    */Cellar/*|*/homebrew/*|*/linuxbrew/*) err "cadenza was installed with Homebrew; update it with: brew upgrade cadenza" ;;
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
case "$install_dir" in /*) ;; *) install_dir="$(pwd)/${install_dir#./}" ;; esac # for the PATH line below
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
if ! curl -fsSL "$url" -o "$tmp/$archive"; then
  if [ "$os" = darwin ]; then
    # Releases from before universal binaries have one archive per arch.
    archive="${BINARY}_darwin_${arch}.tar.gz"
    url="$base/$archive"
    curl -fsSL "$url" -o "$tmp/$archive" || err "download failed: $url"
  else
    err "download failed: $url"
  fi
fi

verify_checksum

tar -xzf "$tmp/$archive" -C "$tmp" || err "extract failed"
[ -f "$tmp/$BINARY" ] || err "binary not found in archive"

install -m 0755 "$tmp/$BINARY" "$install_dir/$BINARY" 2>/dev/null \
  || { mv "$tmp/$BINARY" "$install_dir/$BINARY" && chmod 0755 "$install_dir/$BINARY"; }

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
  *) printf '\n  To use cadenza in this terminal, run this first:\n    export PATH="%s:$PATH"\n' "$install_dir" ;;
esac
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
    info "Checksum verification skipped (CADENZA_SKIP_CHECKSUM=1)."
    return 0
  fi
  curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" \
    || err "could not download checksums.txt (set CADENZA_SKIP_CHECKSUM=1 to install anyway)"
  expected=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1; exit }' "$tmp/checksums.txt")
  [ -n "$expected" ] || err "no checksum for $archive in checksums.txt"
  actual=$(sha256_of "$tmp/$archive") || err "need sha256sum or shasum to verify the download (or set CADENZA_SKIP_CHECKSUM=1)"
  [ "$actual" = "$expected" ] || err "checksum mismatch for $archive: expected $expected, got $actual"
  info "Checksum verified."
}

main "$@"
