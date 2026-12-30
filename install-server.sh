#!/bin/sh
# cadenza-server installer: downloads the server for your OS and architecture,
# writes its settings and, if you want, runs it as a user service (systemd on
# Linux, launchd on macOS). Run it again to update: it replaces the binary (and
# the cadenza CLI next to it), keeps your settings and restarts the service.
# It never installs a release older than the one you have.
#
#   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-server.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-server.sh | sh -s -- --yes
#
# Options (without --yes it asks for what is not given, but never about the database and the file storage):
#   --db sqlite|postgres     database (default sqlite, in the data folder)
#   --postgres-url URL       the postgres:// URL (or set CADENZA_DATABASE)
#   --storage disk|s3        where uploaded files live (default disk, in the data folder)
#   --s3-endpoint URL        e.g. http://localhost:9000; empty means AWS
#   --s3-bucket NAME         created on first start when missing
#   --s3-region REGION       default us-east-1
#   --s3-access-key KEY      or set CADENZA_S3_ACCESS_KEY (flags show in `ps`)
#   --s3-secret-key KEY      or set CADENZA_S3_SECRET_KEY
#   --public-url URL         how phones and agents reach the server (default: the LAN address it prints)
#   --port N                 the port the server listens on (default: a free one, picked on the first
#                            start and kept). Never asked. On an existing install it changes only the port.
#   --data-dir DIR           where the server keeps its files
#   --service / --no-service run it as a user service, started now and at login (default with --yes: yes).
#                            Without a systemd user session (a container, WSL) it runs in the background
#                            until the computer or container stops.
#   --cli / --no-cli         install the cadenza CLI if it is missing, pair it with this server (no
#                            approval step: the server's console key never leaves this computer) and
#                            run `cadenza setup` for your agents (default with --yes: yes). When no
#                            service runs to pair it with, it prints the two commands to run later.
#   --yes                    take the defaults, ask nothing
#   --uninstall              stop and remove the service and the binary; keeps settings and data
#   --purge                  with --uninstall, also delete the settings and the server's data, with its key and the
#                            databases earlier restores kept. It says what goes and, on a terminal without --yes,
#                            asks first. Other files in those folders stay, and it names them
#
# Env overrides:
#   CADENZA_VERSION=v0.2.0             install a specific tag (default: latest)
#   CADENZA_INSTALL_DIR=~/.local/bin   where to put the binary
#   CADENZA_SKIP_CHECKSUM=1            install without verifying checksums.txt or its signature (not recommended)
#   CADENZA_SKIP_SIGNATURE=1           install without checking who signed the release (not recommended)
#   CADENZA_CONFIG_DIR                 where the settings file goes (default ~/.config/cadenza-server)
#   CADENZA_UPDATE_CHECK=off           no daily question for the newest version; saved in the settings, like
#                                      DO_NOT_TRACK=1 (https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md)
#
# Everything runs inside main(), called on the last line, so a download cut off
# mid-transfer executes nothing.
set -eu

REPO="mutex-solutions/cadenza"
BINARY="cadenza-server"
SETUP_AGENTS="Claude Code, Codex, Gemini, OpenCode, DeepSeek Harness"
LAUNCHD_LABEL="solutions.mutex.cadenza-server"
AUTO_PORT_NOTE="# CADENZA_ADDR is left unset: the server picks a free port once and keeps it."

info() { printf '  %s\n' "$1"; }
err()  { printf 'error: %s\n' "$1" >&2; exit 1; }

# Escape a folder name inside double quotes in a command to paste.
inside_quotes() { printf '%s' "$1" | sed 's/[\\$"`]/\\&/g'; }

main() {
  unset pg_url s3_endpoint s3_bucket s3_region s3_access s3_secret public_url data_dir
  db="" storage="" service="" cli_mode="" yes=0 uninstall=0 purge=0
  set_db=0 set_storage=0 set_data=0 set_url=0
  version="" port="" dir="" cli="" cli_paired=0 upgrading=0 rest="" want_port="" keep=0 started=0 down="" unpaired="the server is not running."

  while [ $# -gt 0 ]; do
    case "$1" in
      --db) db=$(need_arg "$@"); shift; set_db=1 ;;
      --postgres-url) pg_url=$(need_arg "$@"); shift; set_db=1 ;;
      --storage) storage=$(need_arg "$@"); shift; set_storage=1 ;;
      --s3-endpoint) s3_endpoint=$(need_arg "$@"); shift; set_storage=1 ;;
      --s3-bucket) s3_bucket=$(need_arg "$@"); shift; set_storage=1 ;;
      --s3-region) s3_region=$(need_arg "$@"); shift; set_storage=1 ;;
      --s3-access-key) s3_access=$(need_arg "$@"); shift; set_storage=1 ;;
      --s3-secret-key) s3_secret=$(need_arg "$@"); shift; set_storage=1 ;;
      --public-url) public_url=$(need_arg "$@"); shift; set_url=1 ;;
      --data-dir) data_dir=$(need_arg "$@"); shift; set_data=1 ;;
      --port) want_port=$(need_arg "$@"); shift; [ -n "$want_port" ] || err "--port needs a number from 1 to 65535" ;;
      --service) service=1 ;;
      --no-service) service=0 ;;
      --cli) cli_mode=1 ;;
      --no-cli) cli_mode=0 ;;
      --yes|-y) yes=1 ;;
      --uninstall) uninstall=1 ;;
      --purge) purge=1 ;;
      -h|--help) usage; return 0 ;;
      *) err "unknown option: $1 (see --help)" ;;
    esac
    shift
  done

  check_port
  detect_platform
  config_dir=$(full_path "${CADENZA_CONFIG_DIR:-${XDG_CONFIG_HOME:-$HOME/.config}/cadenza-server}")
  env_file="$config_dir/env"
  background="$config_dir/background"
  install_dir=$(pick_install_dir)

  if [ "$uninstall" = 1 ]; then
    do_uninstall
    return 0
  fi

  refuse_homebrew "$BINARY"
  if [ ! -f "$env_file" ]; then
    set_db=1 set_storage=1 set_data=1 set_url=1
  elif [ $((set_db + set_storage + set_data + set_url)) -eq 0 ]; then
    keep=1
    [ ! -e "$install_dir/$BINARY" ] || upgrading=1
  fi
  [ "$upgrading" = 1 ] && info "Updating cadenza-server. A new version may update the database when it starts; back it up first if you have not: cadenza-server backup <file> (https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/)"
  # Settings are asked for and checked first, so a wrong one installs nothing.
  if [ "$set_data" = 1 ]; then
    data_dir=${data_dir-${CADENZA_DATA_DIR:-}}
    [ -n "$data_dir" ] || data_dir=$(ask "Data folder? [$(default_data_dir)]" "$(default_data_dir)")
    data_dir=$(full_path "$data_dir")
    env_line CADENZA_DATA_DIR "$data_dir" >/dev/null # refuses what the file can't hold
  else
    fix_data_dir
  fi
  [ "$set_db" = 0 ] || choose_database
  [ "$set_storage" = 0 ] || choose_storage
  # Saved before the new server is in place: whatever fails from here on, it never starts without this.
  [ ! -f "$env_file" ] || keep_update_check
  install_binary "$BINARY"
  # The CLI next to the server comes from the same release, so it is updated with it.
  if [ "$upgrading" = 1 ] && [ -e "$install_dir/cadenza" ]; then
    rest="run this again to finish"
    install_binary cadenza
  fi

  if [ "$keep" = 1 ]; then
    info "Keeping your settings in $env_file."
    [ -z "$want_port" ] || set_port
  else
    write_env
  fi
  keep_update_check
  say_update_check

  if [ -z "$service" ] && [ "$upgrading" = 1 ] && { has_service || has_background; }; then
    service=1
  fi
  if [ -z "$service" ]; then
    if [ "$yes" = 1 ]; then service=1; else
      ans=$(ask "Run cadenza-server as a service now and at login? [Y/n]" "y")
      case "$ans" in [Nn]*) service=0 ;; *) service=1 ;; esac
    fi
  fi
  if [ "$service" = 1 ]; then
    install_service
    # An update keeps the CLI's pairing; --cli pairs it again.
    if [ "$upgrading" = 0 ] || [ "$cli_mode" = 1 ]; then
      if [ -n "$port" ]; then
        pair_cli
      elif [ "$started" = 1 ]; then
        pair_later "the server did not come up in time (its logs say why)."
      else
        pair_later "$unpaired"
      fi
    fi
    [ -z "$down" ] || err "$down"
  else
    printf '\n  Start it with:\n    set -a; . %s; set +a; %s\n' "$(quoted "$env_file")" "$(quoted "$install_dir/$BINARY")"
    print_address 0 || true
    [ "$cli_mode" != 1 ] || pair_later "the server is not running."
  fi
  say_key
  printf '\n  Show the addresses, setup token and QR code again any time:\n    set -a; . %s; set +a; %s address\n' "$(quoted "$env_file")" "$(quoted "$install_dir/$BINARY")"
  printf '\n  Next:\n'
  if [ "$cli_paired" = 1 ]; then
    info 'Ask your agent: "Post a short hello to Cadenza."'
  fi
  info "Phone: scan the QR code if shown, or see https://mutex.solutions/docs/cadenza/self-host/tailscale/"
  info "Other computers: install the CLI and run cadenza login <address> using the server address."
  info "Guide: https://mutex.solutions/docs/cadenza/start/own-server/"
  # shellcheck disable=SC2016 # $PATH is printed for the user to paste
  case ":$PATH:" in
    *":$install_dir:"*) ;;
    *) printf '\n  To use the commands above in this terminal, run this first:\n    export PATH="%s:$PATH"\n' "$(inside_quotes "$install_dir")" ;;
  esac
}

usage() {
  cat <<'USAGE'
usage: install-server.sh [options]
  --db sqlite|postgres  --postgres-url URL
  --storage disk|s3     --s3-endpoint URL --s3-bucket NAME --s3-region REGION
                        --s3-access-key KEY --s3-secret-key KEY
  --public-url URL      --data-dir DIR   --port N
  --service | --no-service   --cli | --no-cli   --yes   --uninstall [--purge]
The comments at the top of this script explain each option.
USAGE
}

need_arg() {
  [ $# -ge 2 ] || err "$1 needs a value"
  printf '%s' "$2"
}

check_port() {
  [ -n "$want_port" ] || return 0
  case "$want_port" in
    *[!0-9]*|0*|??????*) err "--port must be a number from 1 to 65535" ;;
  esac
  [ "$want_port" -le 65535 ] || err "--port must be a number from 1 to 65535"
}

# ask prints the answer to a question read from the terminal, or the default
# with --yes or without a terminal (a piped install with no tty).
ask() {
  if [ "$yes" = 1 ] || ! (: </dev/tty) 2>/dev/null; then
    printf '%s' "$2"
    return 0
  fi
  printf '  %s ' "$1" >/dev/tty
  read -r reply </dev/tty || reply=""
  printf '%s' "${reply:-$2}"
}

# ask_secret is ask without echoing what is typed.
ask_secret() {
  if [ "$yes" = 1 ] || ! (: </dev/tty) 2>/dev/null; then
    return 0
  fi
  printf '  %s ' "$1" >/dev/tty
  stty -echo </dev/tty 2>/dev/null || true
  read -r reply </dev/tty || reply=""
  stty echo </dev/tty 2>/dev/null || true
  printf '\n' >/dev/tty
  printf '%s' "$reply"
}

detect_platform() {
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case "$os" in
    linux|darwin) ;;
    *) err "unsupported OS: $os (use Docker: deploy/compose/README.md)" ;;
  esac
  arch=$(uname -m)
  case "$arch" in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) err "unsupported architecture: $arch" ;;
  esac
}

# confirm asks a question that only a yes answers. With --yes, or without a
# terminal to ask on, the options were the answer.
confirm() {
  if [ "$yes" = 1 ] || ! (: </dev/tty) 2>/dev/null; then return 0; fi
  case "$(ask "$1 [y/N]" n)" in [Yy]*) return 0 ;; *) return 1 ;; esac
}

# pick_install_dir prefers the folder of a cadenza-server already on the PATH,
# so a rerun updates it in place.
pick_install_dir() {
  found=$(command -v "$BINARY" 2>/dev/null || true)
  if [ -n "${CADENZA_INSTALL_DIR:-}" ]; then
    full_path "$CADENZA_INSTALL_DIR"
  elif [ -n "$found" ] && [ -w "$(dirname "$found")" ]; then
    dirname "$found"
  elif [ -w /usr/local/bin ] 2>/dev/null; then
    printf '/usr/local/bin'
  else
    printf '%s/.local/bin' "$HOME"
  fi
}

# full_path prints the folder $1 from the root: the service and the console
# commands start in other folders than this one.
full_path() {
  # shellcheck disable=SC2088 # a ~ typed at a question is not expanded
  case "$1" in
    /*) printf '%s' "$1" ;;
    "~/"*) printf '%s/%s' "$HOME" "${1#"~/"}" ;;
    *) printf '%s/%s' "$(pwd)" "${1#./}" ;;
  esac
}

default_data_dir() {
  if [ "$os" = darwin ]; then
    printf '%s/Library/Application Support/cadenza-server' "$HOME"
  else
    printf '%s/cadenza-server' "${XDG_DATA_HOME:-$HOME/.local/share}"
  fi
}

# installed_version prints the version the program at $1 reports, from the
# plain text ("cadenza-server 0.2.11") or JSON ({"cadenza":"0.2.11"}) of any
# release, or nothing.
installed_version() {
  [ -x "$1" ] || return 0
  CADENZA_NO_GUIDE_REFRESH=1 "$1" version 2>/dev/null \
    | sed -n 's/^[^0-9]*\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*[-0-9A-Za-z.]*\).*/\1/p' | head -1
}

# refuse_homebrew stops when Homebrew installed $1: brew updates it.
refuse_homebrew() {
  found=$(command -v "$1" 2>/dev/null || true)
  [ -n "$found" ] || return 0
  case "$found $(readlink "$found" 2>/dev/null || true)" in
    */Cellar/*|*/homebrew/*|*/linuxbrew/*)
      if [ "$1" = cadenza-server ]; then
        err "$1 was installed with Homebrew; update it with: brew upgrade $1 && brew services restart $1"
      fi
      err "$1 was installed with Homebrew; update it with: brew upgrade $1" ;;
  esac
}

# install_binary installs the release's $1 (cadenza-server or cadenza); both
# come from the same release, so the CLI speaks the server's API. Over an
# existing install it says which version it replaced.
install_binary() {
  bin=$1
  old=$(installed_version "$install_dir/$bin")
  old_schema=""
  [ -z "$old" ] || [ "$bin" != "$BINARY" ] || old_schema=$(schema_of "$install_dir/$bin")
  [ -n "$version" ] || version="${CADENZA_VERSION:-}"
  if [ -z "$version" ]; then
    info "Finding the latest release…"
    version=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" \
      | grep '"tag_name":' | head -1 | sed -E 's/.*"([^"]+)".*/\1/')
    [ -n "$version" ] || err "could not determine latest version (is a release published?)"
  fi
  if newer_than "$old" "$version"; then
    if [ "$bin" = "$BINARY" ]; then
      err "keeping $bin v${old#v}; refusing to downgrade to v${version#v}, which may not open the database v${old#v} updated"
    fi
    info "Keeping $bin v${old#v}: it is newer than v${version#v}."
    return 0
  fi
  base="${CADENZA_RELEASE_URL:-https://github.com/$REPO/releases/download/$version}"
  archive="${bin}_${os}_${arch}.tar.gz"
  if [ "$os" = darwin ]; then
    # macOS ships one universal binary (Intel + Apple silicon).
    archive="${bin}_darwin_universal.tar.gz"
  fi

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  info "Downloading $bin $version ($os/$arch)…"
  curl -fsSL "$base/$archive" -o "$tmp/$archive" || broke_off "download failed: $base/$archive"
  verify_checksum
  tar -xzf "$tmp/$archive" -C "$tmp" || err "extract failed"
  [ -f "$tmp/$bin" ] || err "binary not found in archive"
  mkdir -p "$install_dir"
  install -m 0755 "$tmp/$bin" "$install_dir/$bin" 2>/dev/null \
    || { mv "$tmp/$bin" "$install_dir/$bin" && chmod 0755 "$install_dir/$bin"; }
  rm -rf "$tmp"
  remove_leftovers "$bin" || true
  new="v${version#v}"
  if [ -n "$old" ] && [ "v${old#v}" = "$new" ]; then
    info "$bin $new was already installed; reinstalled $install_dir/$bin"
  elif [ -n "$old" ]; then
    info "Updated $bin v${old#v} → $new"
    [ "$bin" != "$BINARY" ] || say_schema
  else
    info "Installed $install_dir/$bin"
  fi
}

# broke_off stops with $1 when a download failed. When that was the CLI's, the
# server's program is in place already: it says so, and how to go on.
broke_off() {
  [ "$bin" != "$BINARY" ] || err "$1"
  err "$1
  The server's program is new already ($install_dir/$BINARY, $version), only the cadenza CLI is not: $rest"
}

# schema_of prints the database schemas the server at $1 has, as in "sqlite 76
# postgres 76". Releases before v0.3.16 don't tell, and give nothing.
schema_of() { "$1" version --schema 2>/dev/null | grep -Ex 'sqlite [0-9]+ postgres [0-9]+' || true; }

# say_schema says whether the server just installed changes the database of
# the one before it, when both tell.
say_schema() {
  new_schema=$(schema_of "$install_dir/$BINARY")
  if [ -z "$old_schema" ] || [ -z "$new_schema" ]; then return 0; fi
  if [ "$old_schema" = "$new_schema" ]; then
    info "$new makes no database changes since v${old#v}."
  else
    info "$new updates the database when it starts."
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
    || broke_off "could not download checksums.txt (set CADENZA_SKIP_CHECKSUM=1 to install anyway)"
  verify_signature
  expected=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1; exit }' "$tmp/checksums.txt")
  [ -n "$expected" ] || err "no checksum for $archive in checksums.txt"
  actual=$(sha256_of "$tmp/$archive") || err "need sha256sum or shasum to verify the download (or set CADENZA_SKIP_CHECKSUM=1)"
  [ "$actual" = "$expected" ] || err "checksum mismatch for $archive: expected $expected, got $actual"
  info "Checksum verified."
}

saved() {
  value=""
  if [ -f "$env_file" ]; then
    value=$(sed -n "s/^$1=//p" "$env_file" | tail -1 | sed -e "s/^'\(.*\)'$/\1/" -e 's/^"\(.*\)"$/\1/')
  fi
  printf '%s' "${value:-${2:-}}"
}

choose_database() {
  pg_url=${pg_url-$(saved CADENZA_DATABASE "${CADENZA_DATABASE:-}")}
  if [ -z "$db" ]; then
    if [ -n "$pg_url" ]; then db=postgres; else
      db=sqlite
      info "Database: SQLite, in the data folder. For Postgres, run this with --db postgres."
    fi
  fi
  case "$db" in
    sqlite) pg_url="" ;;
    postgres)
      [ -n "$pg_url" ] || pg_url=$(ask_secret "Postgres URL (postgres://user:pass@host:5432/cadenza)?")
      case "$pg_url" in
        postgres://*|postgresql://*) ;;
        *) err "--db postgres needs --postgres-url postgres://… (or CADENZA_DATABASE)" ;;
      esac ;;
    *) err "--db must be sqlite or postgres" ;;
  esac
}

choose_storage() {
  s3_endpoint=${s3_endpoint-$(saved CADENZA_S3_ENDPOINT "${CADENZA_S3_ENDPOINT:-}")}
  s3_bucket=${s3_bucket-$(saved CADENZA_S3_BUCKET "${CADENZA_S3_BUCKET:-}")}
  s3_region=${s3_region-$(saved CADENZA_S3_REGION "${CADENZA_S3_REGION:-}")}
  s3_access=${s3_access-$(saved CADENZA_S3_ACCESS_KEY "${CADENZA_S3_ACCESS_KEY:-}")}
  s3_secret=${s3_secret-$(saved CADENZA_S3_SECRET_KEY "${CADENZA_S3_SECRET_KEY:-}")}
  if [ -z "$storage" ]; then
    if [ -n "$s3_bucket" ]; then storage=s3; else
      storage=disk
      info "Files: on disk, in the data folder. For S3 object storage, run this with --storage s3."
    fi
  fi
  case "$storage" in
    disk) s3_bucket="" ;;
    s3)
      [ -n "$s3_endpoint" ] || s3_endpoint=$(ask "S3 endpoint (empty for AWS)? []" "")
      [ -n "$s3_bucket" ] || s3_bucket=$(ask "Bucket (created if missing)? [cadenza]" "cadenza")
      [ -n "$s3_region" ] || s3_region=$(ask "Region? [us-east-1]" "us-east-1")
      [ -n "$s3_access" ] || s3_access=$(ask_secret "Access key?")
      [ -n "$s3_secret" ] || s3_secret=$(ask_secret "Secret key?")
      if [ -z "$s3_access" ] || [ -z "$s3_secret" ]; then
        err "--storage s3 needs an access key and secret key (CADENZA_S3_ACCESS_KEY, CADENZA_S3_SECRET_KEY)"
      fi ;;
    *) err "--storage must be disk or s3" ;;
  esac
}

# env_line writes NAME='value' for systemd's EnvironmentFile and for sh.
env_line() {
  [ -n "$2" ] || return 0
  case "$2" in
    *"'"*|*'
'*) err "$1 must not contain a quote or a newline" ;;
  esac
  printf "%s='%s'\n" "$1" "$2"
}

write_env() {
  mkdir -p "$config_dir"
  [ "$set_data" = 0 ] || (umask 077 && mkdir -p "$data_dir")
  if [ -f "$env_file" ]; then
    cp "$env_file" "$env_file.bak"
    chmod 600 "$env_file.bak"
    info "Saved your old settings as $env_file.bak"
  fi
  old_umask=$(umask)
  umask 077
  {
    if [ -f "$env_file" ]; then
      awk -F= -v db="$set_db" -v storage="$set_storage" -v data="$set_data" -v url="$set_url" -v port="$want_port" '
        port && (/^# CADENZA_ADDR is left unset/ || $1 == "CADENZA_ADDR") { next }
        data && $1 == "CADENZA_DATA_DIR" { next }
        url && $1 == "CADENZA_PUBLIC_URL" { next }
        db && $1 == "CADENZA_DATABASE" { next }
        storage && $1 ~ /^CADENZA_S3_(ENDPOINT|BUCKET|REGION|ACCESS_KEY|SECRET_KEY)$/ { next }
        { print }
      ' "$env_file"
    else
      echo "# cadenza-server settings, written by install-server.sh. Every setting:"
      echo "# https://github.com/mutex-solutions/cadenza/blob/main/docs/reference/configuration.md"
      [ -n "$want_port" ] || echo "$AUTO_PORT_NOTE"
    fi
    [ -z "$want_port" ] || env_line CADENZA_ADDR ":$want_port"
    [ -f "$env_file" ] || env_line CADENZA_AUTO_SECRET_KEY 1
    [ "$set_data" = 0 ] || env_line CADENZA_DATA_DIR "$data_dir"
    [ "$set_db" = 0 ] || env_line CADENZA_DATABASE "$pg_url"
    [ "$set_url" = 0 ] || env_line CADENZA_PUBLIC_URL "${public_url-${CADENZA_PUBLIC_URL:-}}"
    if [ "$storage" = s3 ]; then
      env_line CADENZA_S3_ENDPOINT "$s3_endpoint"
      env_line CADENZA_S3_BUCKET "$s3_bucket"
      env_line CADENZA_S3_REGION "$s3_region"
      env_line CADENZA_S3_ACCESS_KEY "$s3_access"
      env_line CADENZA_S3_SECRET_KEY "$s3_secret"
    fi
  } >"$env_file.tmp"
  umask "$old_umask"
  mv "$env_file.tmp" "$env_file"
  info "Wrote $env_file."
}

# key_place prints where the server key is, or nothing for a server without
# one: the setting that holds it, or its file.
key_place() {
  if [ -n "$(saved CADENZA_SECRET_KEY)" ]; then printf 'CADENZA_SECRET_KEY in %s' "$env_file"; return 0; fi
  key_file=$(saved CADENZA_SECRET_KEY_FILE)
  [ -n "$key_file" ] || key_file=$(saved CADENZA_DATA_DIR) key_file="${key_file%/}/secret.key"
  [ ! -f "$key_file" ] || printf '%s' "$key_file"
}

# say_key says where the server key is and why to keep a copy. The first
# start of a new server on SQLite makes it.
say_key() {
  place=$(key_place)
  key_data=$(saved CADENZA_DATA_DIR)
  why="Without it no backup of this server can be restored, and a backup does not hold it: keep a copy in a private place, apart from your backups."
  if [ -n "$place" ]; then
    printf '\n  The server key: %s\n' "$place"
    info "$why"
  elif [ "$(saved CADENZA_AUTO_SECRET_KEY)" = 1 ] && [ -z "$(saved CADENZA_DATABASE)$(saved CADENZA_SECRET_KEY_FILE)" ] \
    && [ ! -e "$key_data/cadenza.db" ]; then
    printf '\n  The server key: %s (the first start makes it)\n' "$key_data/secret.key"
    info "$why"
  fi
}

# keep_update_check saves what this shell says about the update check: the
# service does not have the shell's variables.
keep_update_check() {
  for name in CADENZA_UPDATE_CHECK DO_NOT_TRACK; do
    eval "value=\${$name:-}"
    case "$value" in ""|"$(saved "$name")") continue ;; esac
    old_umask=$(umask)
    umask 077
    {
      grep -v "^$name=" "$env_file" || true
      env_line "$name" "$value"
    } >"$env_file.tmp"
    umask "$old_umask"
    mv "$env_file.tmp" "$env_file"
    info "Saved $name=$value in $env_file."
  done
}

# say_update_check tells once about the update check, before the first start
# that has it on.
say_update_check() {
  if [ "$(update_check_mode "$(saved CADENZA_UPDATE_CHECK)" "$(saved DO_NOT_TRACK)")" != on ] || [ -e "$config_dir/.update-check-told" ]; then
    return 0
  fi
  ! newer_than 0.3.8-0 "$version" || return 0
  : >"$config_dir/.update-check-told"
  info "Update check: once a day, after its first whole day of running, the server asks the Cadenza project for the newest version, and the project counts servers by it."
  info "To turn it off before anything is sent, use Admin → Server within that day, or add the line CADENZA_UPDATE_CHECK=off to $env_file and restart the server. What is sent: https://github.com/$REPO/blob/main/docs/update-check.md"
}

# update_check_mode prints on, log or off for the values of
# CADENZA_UPDATE_CHECK and DO_NOT_TRACK, as the server reads them.
update_check_mode() {
  case "$(plain "$2")" in ""|0|false) ;; *) echo off; return 0 ;; esac
  case "$(plain "$1")" in ""|on) echo on ;; log) echo log ;; *) echo off ;; esac
}
plain() { printf '%s\n' "$1" | tr '[:upper:]' '[:lower:]' | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//'; }

# service_data_dir is the saved data folder. An older installer kept a
# relative one as given, which the service reads from where it starts: the
# home folder for systemd, / for launchd. It fails for a relative one with no
# service, which depends on where the server was started by hand.
service_data_dir() {
  saved_dir=$(saved CADENZA_DATA_DIR)
  case "$saved_dir" in
    ""|/*) printf '%s' "$saved_dir" ;;
    *)
      has_service || return 1
      if [ "$os" = darwin ]; then printf '/%s' "$saved_dir"; else printf '%s/%s' "$HOME" "$saved_dir"; fi ;;
  esac
}

# fix_data_dir writes a relative data folder in the settings as the absolute
# one the service uses, so every command opens the same data.
fix_data_dir() {
  data_dir=$(service_data_dir) \
    || err "the data folder in $env_file is relative ($(saved CADENZA_DATA_DIR)); run this again with --data-dir and the full path of the folder that holds your data"
  [ "$data_dir" != "$(saved CADENZA_DATA_DIR)" ] || return 0
  old_umask=$(umask)
  umask 077
  {
    grep -v '^CADENZA_DATA_DIR=' "$env_file" || true
    env_line CADENZA_DATA_DIR "$data_dir"
  } >"$env_file.tmp"
  umask "$old_umask"
  mv "$env_file.tmp" "$env_file"
  info "Your data folder is $data_dir; the settings now say so in full."
}

# set_port changes only the port in the settings file; every other line stays.
set_port() {
  old_umask=$(umask)
  umask 077
  {
    grep -v -e '^CADENZA_ADDR=' -e '^# CADENZA_ADDR is left unset' "$env_file" || true
    env_line CADENZA_ADDR ":$want_port"
  } >"$env_file.tmp"
  umask "$old_umask"
  mv "$env_file.tmp" "$env_file"
  info "The server now listens on port $want_port. Phones, browsers and CLIs connected at the old port need the new address."
}

# has_service reports whether this script set up the user service before.
has_service() {
  if [ "$os" = darwin ]; then [ -f "$(launchd_plist)" ]; else [ -f "$(systemd_unit)" ]; fi
}

systemd_unit() { printf '%s/systemd/user/cadenza-server.service' "${XDG_CONFIG_HOME:-$HOME/.config}"; }
launchd_plist() { printf '%s/Library/LaunchAgents/%s.plist' "$HOME" "$LAUNCHD_LABEL"; }

install_service() {
  if [ "$os" = darwin ]; then
    install_launchd
  elif command -v systemctl >/dev/null 2>&1 && systemctl --user show-environment >/dev/null 2>&1; then
    stop_background # from an install before there was a session
    install_systemd
  elif has_service; then
    unpaired="its service was not restarted."
    down="the systemd user service can't be reached from here (after su or in a cron job, for example), so it was not restarted: a server that still answers is the old version
  Restart it in a login session of $(id -un): systemctl --user restart cadenza-server"
  else
    install_background
  fi
}

# install_background runs the server without a service manager, where there is
# no systemd user session: in a container, or WSL without systemd. It starts
# nothing beside a server it does not know: what answers may be one started
# by hand or another program, and /healthz does not tell.
install_background() {
  info "No systemd user session here, so the server runs in the background and does not start again by itself."
  write_background
  stop_background
  if answers; then
    unpaired="what answers at its address was not started by this script."
    down="something else answers at this server's address already: a server started by hand, or another program. It was left alone, and $BINARY $version is installed but not started
  Stop that one, or choose another port with --port, then run this script again"
    return 0
  fi
  again="sh $(quoted "$background/server.sh") restart"
  sh "$background/server.sh" restart || true
  if wait_service "server in the background" background_pid "$background/log" "$again"; then
    info "After a restart of this computer or container, or a change of the settings, start it again: $again"
    show_address
  fi
}

# The folder $background holds what a server without a service manager needs:
# server.sh, which starts and stops it, its log, and process, which names the
# process that runs. It is this script's only with that server.sh in it.
BACKGROUND_MARK="# Written by install-server.sh for a cadenza-server without a service manager."
has_background() { grep -qxF "$BACKGROUND_MARK" "$background/server.sh" 2>/dev/null; }
background_pid() { ! has_background || sh "$background/server.sh" pid; }
stop_background() { ! has_background || sh "$background/server.sh" stop || err "stop the server, then run this again"; }

# quoted prints $1 as one word for sh.
quoted() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }

# pasted prints $1 as one word for sh, bash and zsh: as it is when nothing in
# it means something to them, otherwise quoted.
pasted() {
  case "$1" in *[!A-Za-z0-9_./:@%+,-]*) quoted "$1" ;; *) printf '%s' "$1" ;; esac
}

# pasted_file is the same for a file, in double quotes unless they would
# change its name.
pasted_file() {
  case "$1" in *[\$\`\"\\!]*) quoted "$1" ;; *) printf '"%s"' "$1" ;; esac
}

write_background() {
  if ! has_background; then
    rmdir "$background" 2>/dev/null || true # an empty one
    (umask 077 && mkdir "$background") 2>/dev/null \
      || err "$background is there already and is not this script's; move it away, then run this again"
  fi
  {
    printf '#!/bin/sh\n%s\n' "$BACKGROUND_MARK"
    printf 'server=%s\nsettings=%s\nhere=%s\n' "$(quoted "$install_dir/$BINARY")" "$(quoted "$env_file")" "$(quoted "$background")"
    cat <<'SCRIPT'
#   sh server.sh restart   stops the server when it runs, and starts it
#   sh server.sh stop
#   sh server.sh pid       prints its process while it runs
set -eu

# started_at prints when process $1 started, as ticks since the start of the
# computer and which start that was: another process that gets the same number
# later has another time. It prints nothing for one that ended.
started_at() {
  ticks=$(sed -n 's/^.*) [^Z] //p' "/proc/$1/stat" 2>/dev/null | cut -d' ' -f19)
  [ -z "$ticks" ] || printf '%s/%s' "$ticks" "$(cat /proc/sys/kernel/random/boot_id)"
}

pid() {
  number="" at=""
  [ ! -f "$here/process" ] || read -r number at <"$here/process" || true
  case "$number" in ""|0*|*[!0-9]*) return 0 ;; esac
  if [ -n "$at" ] && [ "$at" = "$(started_at "$number")" ]; then printf '%s\n' "$number"; fi
}

# stop also waits until the server's database is free.
stop() {
  old=$(pid)
  [ -n "$old" ] || return 0
  kill "$old" 2>/dev/null || true
  i=0
  while [ -n "$(pid)" ] && [ $i -lt 40 ]; do
    i=$((i + 1))
    sleep 0.5 2>/dev/null || sleep 1
  done
  [ -z "$(pid)" ] || { echo "the server (process $old) does not stop" >&2; return 1; }
}

# start gives the server the settings in the file and no CADENZA_ variable of
# this shell, which may be for another server.
start() {
  (umask 077 && : >>"$here/log")
  (
    # shellcheck disable=SC2046 # one word per name
    unset _ $(env | sed -n 's/^\(CADENZA_[A-Z0-9_]*\)=.*/\1/p')
    set -a
    # shellcheck disable=SC1090 # the server's settings
    . "$settings"
    set +a
    nohup "$server" serve >>"$here/log" 2>&1 </dev/null &
    echo "$! $(started_at $!)" >"$here/process"
  )
}

case "${1:-}" in
  restart) stop; start ;;
  stop) stop ;;
  pid) pid ;;
  *) echo "usage: sh server.sh restart|stop|pid" >&2; exit 2 ;;
esac
SCRIPT
  } >"$background/server.sh.new"
  mv "$background/server.sh.new" "$background/server.sh"
}

# wait_service says that the service $1 started only once the server answers.
# $2 prints the process the service runs, $3 is where its log is, $4 how to
# start it again. The server must answer in two looks in a row: one that stops
# at once runs for a moment, and another program may answer at its port. The
# service manager starts one that stopped again, so another process than
# before means that the server stopped, also when it runs at the last look.
wait_service() {
  looks=0 first="" stopped=0
  give_up=$(($(date +%s) + 20))
  while :; do
    pid=$("$2")
    [ -n "$first" ] || first=$pid
    [ "$pid" = "$first" ] || stopped=1
    if [ -n "$pid" ] && answers; then looks=$((looks + 1)); else looks=0; fi
    if [ $looks = 2 ]; then
      started=1
      info "Started the $1 (logs: $3)."
      return 0
    fi
    [ "$(date +%s)" -lt "$give_up" ] || break
    sleep 1
  done
  if [ -n "$pid" ] && [ $stopped = 0 ]; then
    started=1
    info "The $1 runs, but the server does not answer yet. It may still be updating its database (logs: $3)."
  else
    down="the server did not start. Its log says why: $3
  Once that is fixed, start it again: $4"
  fi
  return 1
}

# not_restarted says that the service manager refused to start the service
# $1: what answers now may be the version from before. $2 and $3 are as $3
# and $4 of wait_service.
not_restarted() {
  down="the $1 could not be restarted; a server that still answers may be the old one. Its log: $2
  Once that is fixed, start it again: $3"
}

# as_service runs a command with the settings the service has: those in the
# settings file, not CADENZA_ variables of this shell, which may be for
# another server.
as_service() {
  # shellcheck disable=SC1090,SC2046 # the settings file this script wrote; one word per name
  (unset _ $(env | sed -n 's/^\(CADENZA_[A-Z0-9_]*\)=.*/\1/p'); set -a; . "$env_file"; set +a; "$@")
}

# answers reports whether the server answers on this computer.
answers() { as_service "$install_dir/$BINARY" health >/dev/null 2>&1; }

# The process each service manager runs the server as; nothing when it is down.
systemd_pid() { systemctl --user show -p MainPID cadenza-server.service 2>/dev/null | sed -n 's/^MainPID=\([1-9][0-9]*\)$/\1/p'; }
launchd_pid() { launchctl print "gui/$(id -u)/$LAUNCHD_LABEL" 2>/dev/null | sed -n 's/^[[:space:]]*pid = \([0-9][0-9]*\)$/\1/p' | head -1; }

# unit_text prints $1 as systemd reads it back: % starts a specifier there.
unit_text() { printf '%s' "$1" | sed 's/%/%%/g'; }

install_systemd() {
  unit=$(systemd_unit)
  mkdir -p "$(dirname "$unit")"
  cat >"$unit" <<UNIT
[Unit]
Description=Cadenza server
After=network-online.target
Wants=network-online.target

[Service]
EnvironmentFile=$(unit_text "$env_file")
ExecStart="$(unit_text "$install_dir/$BINARY")" serve
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
UNIT
  systemctl --user daemon-reload
  said=$(systemctl --user enable cadenza-server.service 2>&1) || err "systemd refused the service $unit: $said"
  what="systemd user service cadenza-server" log="journalctl --user -u cadenza-server" again="systemctl --user restart cadenza-server"
  if ! systemctl --user restart cadenza-server.service; then
    not_restarted "$what" "$log" "$again"
  elif wait_service "$what" systemd_pid "$log" "$again"; then
    show_address
  fi
  if command -v loginctl >/dev/null 2>&1 && [ "$(loginctl show-user "$(id -un)" -p Linger --value 2>/dev/null)" != yes ]; then
    info "To keep it running after you log out: loginctl enable-linger $(id -un)"
  fi
}

# Print a path as XML text, leaving the path used by the installer unchanged.
plist_text() {
  while [ -n "$1" ]; do
    plain=${1%%[\&\<\>]*}
    printf '%s' "$plain"
    rest=${1#"$plain"}
    case "$rest" in
      '') break ;;
      '&'*) printf '&amp;' ;;
      '<'*) printf '&lt;' ;;
      '>'*) printf '&gt;' ;;
    esac
    set -- "${rest#?}"
  done
}

install_launchd() {
  plist=$(launchd_plist)
  log_dir="$HOME/Library/Logs"
  mkdir -p "$(dirname "$plist")" "$log_dir"
  plist_log=$(plist_text "$log_dir/cadenza-server.log")
  # launchd has no env-file setting, so sh reads the file and runs the server.
  cat >"$plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>$LAUNCHD_LABEL</string>
  <key>ProgramArguments</key>
  <array>
    <string>/bin/sh</string>
    <string>-c</string>
    <string>set -a; . "\$0"; set +a; exec "\$1" serve</string>
    <string>$(plist_text "$env_file")</string>
    <string>$(plist_text "$install_dir/$BINARY")</string>
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>$plist_log</string>
  <key>StandardErrorPath</key><string>$plist_log</string>
</dict>
</plist>
PLIST
  domain="gui/$(id -u)"
  launchctl bootout "$domain/$LAUNCHD_LABEL" >/dev/null 2>&1 || true
  what="launchd agent $LAUNCHD_LABEL" log="$log_dir/cadenza-server.log" again="launchctl kickstart -k $domain/$LAUNCHD_LABEL"
  if ! launchctl bootstrap "$domain" "$plist"; then
    not_restarted "$what" "$log" "$again"
  elif wait_service "$what" launchd_pid "$log" "$again"; then
    show_address
  fi
}

# show_address takes the port the settings give, or waits a little for the
# one the server saves on first start, then prints what the server prints
# when it starts. It sets port and dir for pair_cli.
show_address() {
  dir=$(saved CADENZA_DATA_DIR)
  [ -n "$dir" ] || return 0
  # A server with a set port doesn't save one in the data folder.
  port=$(saved CADENZA_ADDR | sed -n 's/.*:\([0-9][0-9]*\)$/\1/p')
  if [ -n "$port" ]; then
    print_address 15 || info "Listening on port $port: open http://localhost:$port"
    return 0
  fi
  i=0
  while [ $i -lt 20 ]; do
    if [ -f "$dir/server.json" ]; then
      port=$(sed -n 's/.*"port":[[:space:]]*\([0-9][0-9]*\).*/\1/p' "$dir/server.json")
      if [ -n "$port" ]; then
        print_address 15 || info "Listening on port $port: open http://localhost:$port"
        return 0
      fi
    fi
    i=$((i + 1))
    sleep 0.5 2>/dev/null || sleep 1
  done
}

# pair_cli pairs the cadenza CLI on this computer with the server just
# started, installing the CLI first if it is missing. The server writes its
# console key to the data folder, readable only by this account; the CLI
# reads it and sends it only to localhost, so no one approves anything. A
# server with no owner yet waits for its first-run setup in the browser.
pair_cli() {
  find_cli ask || return 0
  key="$dir/console.key"
  url="http://localhost:$port"
  i=0
  while [ ! -f "$key" ] && [ $i -lt 20 ]; do
    i=$((i + 1))
    sleep 0.5 2>/dev/null || sleep 1
  done
  # Without a terminal nobody can finish first-run setup, so don't wait for it.
  wait_flag=""
  (: </dev/tty) 2>/dev/null || wait_flag="--no-wait"
  printf '\n'
  info "Pairing the cadenza CLI with this server…"
  # shellcheck disable=SC2086 # wait_flag is one word or none
  if "$cli" login "$url" --console-key "$key" $wait_flag; then
    cli_paired=1
    info "Paired: agents on this computer can use this server now."
  else
    info "The CLI is not paired yet. Pair it later with:"
    if command -v cadenza >/dev/null 2>&1; then named=cadenza; else named=$(pasted "$cli"); fi
    printf '    %s login %s --console-key %s\n' "$named" "$url" "$(pasted_file "$key")"
    return 0
  fi

  ans=$(ask "Teach your agents ($SETUP_AGENTS) to use Cadenza now? Runs cadenza setup. [Y/n]" "y")
  case "$ans" in
    [Nn]*) info "Skipped. Run cadenza setup when you want it." ;;
    *) "$cli" setup || info "cadenza setup did not finish; run it again later." ;;
  esac
}

# find_cli sets cli to the cadenza CLI on this computer, installing it first
# if it is missing. It fails when the person does not want it; with "ask" it
# also asks before pairing a CLI that is already here.
find_cli() {
  [ "$cli_mode" != 0 ] || return 1
  cli=$(command -v cadenza 2>/dev/null || true)
  [ -n "$cli" ] || { [ -x "$install_dir/cadenza" ] && cli="$install_dir/cadenza"; }
  if [ -z "$cli" ]; then
    if [ -z "$cli_mode" ]; then
      ans=$(ask "Install the cadenza CLI too, so agents on this computer can use this server? [Y/n]" "y")
      case "$ans" in [Nn]*) return 1 ;; esac
    fi
    # A rerun is an update, which installs a missing CLI only when asked to.
    rest="run this again with --cli to finish"
    [ "$service" = 1 ] || rest="run this again with --cli --no-service to finish"
    install_binary cadenza
    cli="$install_dir/cadenza"
  elif [ -z "$cli_mode" ] && [ "${1:-}" = ask ]; then
    ans=$(ask "Pair the cadenza CLI on this computer with this server? [Y/n]" "y")
    case "$ans" in [Nn]*) return 1 ;; esac
  fi
}

# pair_later is for a CLI that was asked for when no server answers to pair
# it with. It installs the CLI all the same, says why ($1) it is not paired
# and gives the commands that pair it once the server runs.
pair_later() {
  find_cli || return 0
  later_dir=$(saved CADENZA_DATA_DIR)
  later_port=$(saved CADENZA_ADDR | sed -n 's/.*:\([0-9][0-9]*\)$/\1/p')
  # A server that ran before saved its port in the data folder.
  if [ -z "$later_port" ] && [ -f "$later_dir/server.json" ]; then
    later_port=$(sed -n 's/.*"port":[[:space:]]*\([0-9][0-9]*\).*/\1/p' "$later_dir/server.json")
  fi
  printf '\n'
  info "The cadenza CLI is not paired yet: $1"
  info "Once the server runs, pair the CLI and teach your agents ($SETUP_AGENTS) with:"
  url="http://localhost:$later_port"
  [ -n "$later_port" ] || url=$(quoted "http://localhost:<port>")
  printf '    %s login %s --console-key %s\n    %s setup\n' \
    "$(pasted "$cli")" "$url" "$(pasted_file "$later_dir/console.key")" "$(pasted "$cli")"
  [ -n "$later_port" ] || info "<port> is in the address the server prints when it starts."
}

# print_address runs `cadenza-server address` with the server's settings
# (alone for the service, over this shell's for one started here by hand),
# waiting up to $1 seconds for it to answer: its addresses on this network
# and by name, the setup token while it has no owner, and the phone's QR code.
print_address() {
  if [ "$started" = 1 ]; then
    as_service "$install_dir/$BINARY" address --wait "$1"
    return
  fi
  # shellcheck disable=SC1090 # the settings file this script wrote
  (set -a; . "$env_file"; set +a; "$install_dir/$BINARY" address --wait "$1")
}

# server_files is the one list of what the server and its commands write to
# the data folder, as extended regular expressions for whole names. --purge
# deletes these and nothing else: it may be a folder with other work in it.
# cmd/cadenza-server/purge_test.go compares it with what the server writes.
server_files() {
  cat <<'LIST'
cadenza\.db(\.before-restore(\.[0-9]+)?)?(-wal|-shm|-journal|\.lock)?
cadenza\.db\.restoring(-journal)?
cadenza\.db\.restore-not-finished
server\.json
setup-token
console\.key(\.tmp)?
secret\.key
\.cadenza-(backup|restore)-[0-9]+
blobs/(sha256|tmp|proofs|damaged-before-restore)
LIST
}

# data_here prints which of server_files are in the data folder now: with
# "files" what --purge deletes, with "links" the links to folders elsewhere.
# Those stay with all that is behind them, for the person who made them.
data_here() {
  [ -d "$dir" ] || return 0
  {
    ls -A "$dir/"
    # shellcheck disable=SC2012 # whole names against a fixed list
    [ -L "$dir/blobs" ] || [ ! -d "$dir/blobs" ] || ls -A "$dir/blobs/" | sed 's|^|blobs/|'
  } | grep -Ex "$(server_files; [ ! -L "$dir/blobs" ] || echo blobs)" | while IFS= read -r name; do
    kind=files
    if [ -L "$dir/$name" ] && { [ -d "$dir/$name" ] || [ "$name" = blobs ]; }; then kind=links; fi
    [ "$kind" != "$1" ] || printf '%s\n' "$name"
  done
}

# delete_data deletes them.
delete_data() {
  data_here files | while IFS= read -r name; do rm -rf "${dir:?}/$name"; done
  [ -L "$dir/blobs" ] || rmdir "$dir/blobs" 2>/dev/null || true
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

# listed prints the lines it reads as one, with commas, and only the first ten.
listed() { awk 'NR <= 10 { out = out (NR > 1 ? ", " : "") $0 } END { if (NR > 10) out = out " and " NR - 10 " more"; print out }'; }

# remove_empty removes the folder $1, or names what keeps it.
remove_empty() {
  [ -d "$1" ] || return 0
  # Some systems remove the folder behind a link that ends in a slash.
  if [ ! -L "${1%/}" ] && rmdir "$1" 2>/dev/null; then return 0; fi
  # shellcheck disable=SC2012 # the names are only shown
  left=$(ls -A "$1/" | listed)
  if [ -n "$left" ]; then
    info "Kept the folder ${1%/}. In it is what is not the server's: $left"
  elif [ -L "${1%/}" ]; then
    info "Kept the link ${1%/}. The folder it leads to is empty now."
  fi
}

# say_purge says what --purge is about to delete and what stays.
say_purge() {
  info "This deletes for good:"
  info "- the settings in $config_dir"
  here=$(data_here files)
  if [ -z "$dir" ]; then
    info "The server's files in $(saved CADENZA_DATA_DIR) stay: that folder is not the server's own, so delete them yourself."
  elif [ -n "$here" ]; then
    info "- the server's data in $dir: $(printf '%s\n' "$here" | listed)"
  fi
  place=$(key_place)
  case "$place" in
    "CADENZA_SECRET_KEY in "*|"${dir:-//}/secret.key")
      info "The server key goes too ($place). Without it no backup of this server can be restored: copy it first if you keep one." ;;
  esac
  data_here links | while IFS= read -r name; do info "The link $dir/$name stays, with all that is in the folder it leads to."; done
  [ ! -L "$background" ] || info "The link $background stays, with all that is in the folder it leads to."
  info "Backups and other files you keep elsewhere stay."
  database=$(saved CADENZA_DATABASE)
  case "$database" in
    ""|"sqlite:$dir/cadenza.db") ;;
    sqlite:*) info "The database ${database#sqlite:} stays." ;;
    *) info "The Postgres database stays." ;;
  esac
  bucket=$(saved CADENZA_S3_BUCKET)
  [ -z "$bucket" ] || info "The files in the bucket $bucket stay."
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

do_uninstall() {
  found=0
  dir=""
  # Asked before the service goes: a relative folder is where the service had it.
  if [ -f "$env_file" ] && ! dir=$(service_data_dir); then
    [ "$purge" = 0 ] || err "the data folder in $env_file is relative ($(saved CADENZA_DATA_DIR)), so --purge can't tell which one to delete; write its full path there, or uninstall without --purge"
    dir=$(saved CADENZA_DATA_DIR)
  fi
  if [ "$purge" = 1 ] && [ -f "$env_file" ]; then
    # These are never the server's own folder, whatever the settings say.
    while [ "$dir" != "${dir%/}" ]; do dir=${dir%/}; done
    if [ -n "$dir" ] && never_ours "$dir"; then dir=""; fi
    say_purge
    confirm "Uninstall and delete this?" || { info "Nothing was changed."; return 0; }
  fi
  if [ "$os" = darwin ]; then
    plist=$(launchd_plist)
    if [ -f "$plist" ]; then
      launchctl bootout "gui/$(id -u)/$LAUNCHD_LABEL" >/dev/null 2>&1 || true
      rm -f "$plist"
      found=1
      info "Removed the launchd agent."
    fi
  else
    unit=$(systemd_unit)
    if [ -f "$unit" ]; then
      systemctl --user disable --now cadenza-server.service >/dev/null 2>&1 || true
      rm -f "$unit"
      found=1
      systemctl --user daemon-reload >/dev/null 2>&1 || true
      info "Removed the systemd user service."
    fi
    if [ -n "$(background_pid)" ]; then
      stop_background
      found=1
      info "Stopped the server that ran in the background."
    fi
  fi
  if [ -f "$install_dir/$BINARY" ]; then
    rm -f "$install_dir/$BINARY"
    found=1
    info "Removed $install_dir/$BINARY"
  fi
  if remove_leftovers "$BINARY"; then
    found=1
    info "Removed what stopped upgrades left in $install_dir."
  fi
  if [ ! -f "$env_file" ]; then
    [ "$found" = 1 ] || info "Nothing to uninstall: no cadenza-server in $install_dir and no settings in $config_dir."
  elif [ "$purge" = 1 ]; then
    if [ -n "$dir" ]; then delete_data; info "Deleted the server's data in $dir"; fi
    [ "$os" != darwin ] || rm -f "$HOME/Library/Logs/cadenza-server.log"
    rm -f "$env_file" "$env_file.bak" "$env_file.tmp" "$config_dir/.update-check-told"
    if [ ! -L "$background" ] && has_background; then
      rm -f "$background/log" "$background/process" "$background/server.sh.new" "$background/server.sh"
      remove_empty "$background"
    fi
    info "Deleted the settings in $config_dir"
    [ -z "$dir" ] || remove_empty "$dir"
    [ "$dir" = "${config_dir%/}" ] || remove_empty "$config_dir"
  else
    info "Kept your settings ($env_file) and data${dir:+ ($dir)}; --purge deletes them."
  fi
  if [ -f "$install_dir/cadenza" ]; then
    info "The cadenza CLI stays. To remove it too: curl -fsSL https://raw.githubusercontent.com/$REPO/main/install.sh | sh -s -- --uninstall"
  fi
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
    *) broke_off "could not download the signature of release $version (checksums.txt.sigstore.json), so it is not installed. Try again later ($(cat "$s/why"))" ;;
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
