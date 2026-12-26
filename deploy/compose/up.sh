#!/bin/sh
# Start a Cadenza Docker Compose stack with nothing to edit first.
#
#   ./up.sh [sqlite|postgres|sqlite-rustfs|postgres-rustfs]
#   (default: the stack this folder already runs, else sqlite)
#   ./up.sh update   move to the latest release, pull it and restart
#
# The first run writes .env next to this script: a project name of its own
# (cadenza-<stack>-<random>, so two folders never share containers or volumes),
# a free host port (and one for RustFS), this machine's LAN address for the
# links phones open, the latest release's image tag, and random passwords and
# keys. Later runs keep .env, so the name, secrets and ports never change
# under your data; edit it to change them.
# Every other setting of your own goes in compose.override.yml, which the first
# run also writes and updates never touch.
# CADENZA_UPDATE_CHECK=off or DO_NOT_TRACK=1 in front of ./up.sh turns the
# daily update check off; .env keeps it. It begins after a day of running.
# Then it runs `docker compose up -d --wait` with the chosen stack.
# .env pins the release, so `docker compose pull` alone keeps it; `update`
# moves the pin.
set -eu

own=compose.override.yml

main() {
  case "${1:-}" in
    -h|--help) sed -n '3,20p' "$0" | sed 's/^# \{0,1\}//'; return 0 ;;
  esac
  cd "$(dirname "$0")"
  touch .env
  chmod 600 .env
  # Lines are added at the end: a hand edit may have left the last one open.
  [ -z "$(tail -c 1 .env)" ] || echo >>.env
  fill_port CADENZA_PORT 24680 CADENZA_PUBLIC_URL
  fill_port CADENZA_S3_PORT 24681 CADENZA_S3_PUBLIC_ENDPOINT
  # No argument: the stack this folder already runs, else sqlite.
  stack="${1:-$(stack_file | sed 's/\.yml$//')}"
  stack="${stack:-sqlite}"
  case "$stack" in
    sqlite|postgres|sqlite-rustfs|postgres-rustfs) ;;
    update|--update) update; return 0 ;;
    *) echo "error: unknown stack \"$stack\" (sqlite, postgres, sqlite-rustfs, postgres-rustfs)" >&2; exit 1 ;;
  esac
  command -v docker >/dev/null 2>&1 || { echo "error: Docker is not installed" >&2; exit 1; }

  # Compose names containers and volumes after the project: a name of this
  # folder's own keeps `down -v` here away from another folder's data.
  set_default COMPOSE_PROJECT_NAME "cadenza-$stack-$(secret | cut -c1-6)"
  # Off Linux and macOS, Compose would expect ; between the files.
  grep -q '^COMPOSE_FILE=' .env || set_default COMPOSE_PATH_SEPARATOR ":"
  set_default COMPOSE_FILE "$stack.yml:$own"
  current=$(stack_file)
  if [ "$current" != "$stack.yml" ]; then
    echo "error: this folder already runs $current; edit COMPOSE_FILE in .env to switch (the data does not move)" >&2
    exit 1
  fi
  own_settings
  save_update_check
  # install-docker.sh names the release it brought; .env gets it in launch.
  old=$(get CADENZA_VERSION)
  v="${CADENZA_PIN:-$old}"
  v="${v:-$(latest_version)}"
  set_port CADENZA_PORT
  ip=$(lan_ip)
  set_default CADENZA_PUBLIC_URL "http://$ip:$(get CADENZA_PORT)"
  case "$stack" in
    postgres*) set_default POSTGRES_PASSWORD "$(secret)" ;;
  esac
  case "$stack" in
    *-rustfs)
      set_port CADENZA_S3_PORT "$(get CADENZA_PORT)"
      set_default CADENZA_S3_PUBLIC_ENDPOINT "http://$ip:$(get CADENZA_S3_PORT)"
      set_default S3_ACCESS_KEY "cadenza$(secret | cut -c1-12)"
      set_default S3_SECRET_KEY "$(secret)"
      ;;
  esac

  launch
  printf '\nCadenza is running: %s\n' "$(get CADENZA_PUBLIC_URL)"
  if docker compose logs cadenza 2>/dev/null | grep -q 'reach this server unencrypted'; then
    printf 'Warning: this is a public address without HTTPS. Set up a TLS proxy before you choose a password (README.md, "What is exposed").\n' >&2
  fi
  printf 'Logs: docker compose logs -f cadenza   Stop: docker compose down   (run in %s)\n' "$(pwd)"
}

# update sets CADENZA_VERSION to the latest release, then pulls and
# recreates the stack this folder runs. The data stays in the volumes.
update() {
  if [ -z "$(get COMPOSE_FILE)" ]; then
    echo "error: no stack runs here yet; start one with ./up.sh first" >&2
    exit 1
  fi
  command -v docker >/dev/null 2>&1 || { echo "error: Docker is not installed" >&2; exit 1; }
  v=$(latest_version)
  if [ "$v" = latest ]; then
    echo "error: could not look up the latest release; set CADENZA_VERSION in .env by hand" >&2
    exit 1
  fi
  old=$(get CADENZA_VERSION)
  check_version "$old" "$v"
  stack=$(stack_file | sed 's/\.yml$//')
  own_settings
  save_update_check
  launch pull
  printf '\nCadenza %s is running (was %s): %s\n' "$v" "${old:-unpinned}" "$(get CADENZA_PUBLIC_URL)"
}

# launch starts the stack with release $v. When $1 is pull, the images are
# pulled first; so are missing ones when the folder had another release. .env gets the release only when everything before the start went
# well: until then it names the one from before, for the next start.
launch() {
  config=$(resolve) || cannot_read
  was=$(update_check_mode)
  if [ "$v" != "$old" ]; then
    # Compose prefers this to .env: what is checked and pulled is what starts.
    export CADENZA_VERSION="$v"
  fi
  check_update_check
  if [ "${1:-}" = pull ]; then
    docker compose pull
  elif [ -n "$old" ] && [ "$v" != "$old" ]; then
    docker compose pull --policy missing # not one that was built here (CADENZA_IMAGE)
  fi
  say_update_check
  if grep -q '^CADENZA_VERSION=' .env; then
    [ "$v" = "$old" ] || edit_env -e "s/^CADENZA_VERSION=.*/CADENZA_VERSION=$v/"
  else
    printf 'CADENZA_VERSION=%s\n' "$v" >>.env
  fi
  docker compose up -d --wait
}

# own_settings makes the file for a person's own settings, and adds it to the
# .env of a folder from before it. A file of that name Compose did not read so
# far could change the server, so that one is only pointed out.
own_settings() {
  if [ "$(get COMPOSE_FILE)" = "$stack.yml" ]; then
    if [ -e "$own" ]; then
      echo "note: $own is not in use; to use it, set COMPOSE_FILE=$stack.yml:$own in .env"
      return 0
    fi
    set_default COMPOSE_PATH_SEPARATOR ":"
    edit_env -e "s/^COMPOSE_FILE=.*/COMPOSE_FILE=$stack.yml:$own/"
  fi
  case "$(get COMPOSE_FILE)" in *":$own"*) ;; *) return 0 ;; esac
  [ ! -e "$own" ] || return 0
  cat >"$own" <<'YML'
# Your own settings for this server. Updates never touch this file.
# After a change: docker compose up -d --wait
# Every setting: https://github.com/mutex-solutions/cadenza/blob/main/docs/reference/configuration.md
services:
  cadenza:
    # Only this computer may connect:
    # ports: !override ["127.0.0.1:${CADENZA_PORT}:8080"]
    environment:
      # CADENZA_MODE: public
      # CADENZA_SMTP_URL: smtps://user:password@smtp.example.com:465
      # CADENZA_SMTP_FROM: Cadenza <cadenza@example.com>
YML
  chmod 600 "$own" # it may hold passwords
}

# save_update_check saves what this shell says about the update check, so a
# later run without it doesn't turn the check on. A variable that is set to
# nothing would hide the line in .env from Compose, so it goes.
save_update_check() {
  for name in CADENZA_UPDATE_CHECK DO_NOT_TRACK; do
    eval "value=\${$name:-}"
    if [ -z "$value" ]; then
      unset "$name"
    elif [ "$value" != "$(get "$name")" ]; then
      printf '%s=%s\n' "$name" "$value" >>.env
      edit_env -e "\$!{/^$name=/d;}" # the lines from before
    fi
  done
}

# check_update_check stops with code 3 when the server would have the update
# check on, but the settings say off, or it is off with the release from before
# ($was). Compose answers all of it, after every file and variable it reads: a
# stack file from before the check passes neither variable on, and a file of
# your own may set another value, also for one release only.
check_update_check() {
  config=$(resolve) || cannot_read
  mode=$(update_check_mode)
  config=$(settings) || cannot_read
  want=$(update_check_mode)
  config=""
  [ "$want" != on ] || want=$was
  if [ "$mode" != on ] || [ "$want" = on ]; then return 0; fi
  echo "error: this folder turns the update check off, but the server would not see that: with Cadenza $v, $(get COMPOSE_FILE) gives it another value, or none. Nothing was started, and .env keeps the release from before. In $own, which COMPOSE_FILE in .env must name, put CADENZA_UPDATE_CHECK: \"$want\" under environment: of the service cadenza, take other values of CADENZA_UPDATE_CHECK and DO_NOT_TRACK out, and run this again" >&2
  exit 3
}

# resolve prints the stack as Compose will start it. It holds passwords.
resolve() { docker compose config 2>/dev/null; }

# settings prints what .env and this shell say, in Compose's own reading: a
# stack that does nothing but pass both variables on.
settings() {
  # shellcheck disable=SC2016 # for Compose to fill in
  printf 'services:\n  cadenza:\n    image: none\n    environment:\n      %s\n      %s\n' \
    'CADENZA_UPDATE_CHECK: ${CADENZA_UPDATE_CHECK:-on}' 'DO_NOT_TRACK: ${DO_NOT_TRACK:-}' | docker compose -f - config 2>/dev/null
}

cannot_read() {
  echo "error: Docker Compose can't read this stack; docker compose config -q in $(pwd) says why. Nothing was started" >&2
  exit 1
}

# resolved prints a variable of the server from Compose's own words, $config.
resolved() {
  printf '%s\n' "$config" | awk -v name="      $1: " '
    /^[^ ]/ { top = $0 } /^  [^ ]/ { service = $0 } /^    [^ ]/ { part = $0 }
    top == "services:" && service == "  cadenza:" && part == "    environment:" && index($0, name) == 1 {
      v = substr($0, length(name) + 1); if (v != "null") print v
    }' | sed -e 's/^"\(.*\)"$/\1/' -e "s/^'\(.*\)'\$/\1/"
}

# update_check_mode prints on, log or off for the server in $config, as the
# server reads CADENZA_UPDATE_CHECK and DO_NOT_TRACK.
update_check_mode() {
  case "$(plain "$(resolved DO_NOT_TRACK)")" in ""|0|false) ;; *) echo off; return 0 ;; esac
  case "$(plain "$(resolved CADENZA_UPDATE_CHECK)")" in ""|on) echo on ;; log) echo log ;; *) echo off ;; esac
}
plain() { printf '%s\n' "$1" | tr '[:upper:]' '[:lower:]' | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//'; }

# say_update_check tells once per folder about the update check, before the
# first start that has it on.
say_update_check() {
  if [ "$mode" != on ] || [ -e .update-check-told ]; then return 0; fi
  if [ "$v" != latest ] && newer_than 0.3.8-0 "$v"; then return 0; fi
  echo "Update check: once a day, after its first whole day of running, the server asks the Cadenza project for the newest version, and the project counts servers by it."
  echo "To turn it off before anything is sent, use Admin → Server within that day, or add the line CADENZA_UPDATE_CHECK=off to $(pwd)/.env and run ./up.sh. What is sent: https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md"
  : >.update-check-told
}

# stack_file is the stack's own file: the first in COMPOSE_FILE.
stack_file() { get COMPOSE_FILE | sed 's/[:;].*//'; }

# get prints a value from .env.
get() { sed -n "s/^$1=//p" .env | tail -1; }

# set_default adds NAME=value to .env unless NAME is already there.
set_default() {
  grep -q "^$1=" .env || printf '%s=%s\n' "$1" "$2" >>.env
}

# set_port gives NAME a free port, other than the one given, unless NAME is
# already there. Without a free port it stops the script.
set_port() {
  grep -q "^$1=" .env && return 0
  p=$(free_port "${2:-}") || exit 1
  set_default "$1" "$p"
}

# fill_port repairs an empty NAME=, which v0.3.2 could write: it becomes $2,
# the port the stack files use then, so a server that runs does not move. The
# address in $3 that ends where the port is missing gets it, too.
fill_port() {
  grep -q "^$1=" .env && [ -z "$(get "$1")" ] || return 0
  edit_env -e "s/^$1=\$/$1=$2/" -e "s|^\($3=http://[^/]*:\)\$|\1$2|"
}

# edit_env changes .env with sed. It holds the passwords, so the new one is
# written beside it, readable by its owner only, and takes its place whole.
# cp -p keeps the owner when root runs this.
edit_env() {
  file=.env
  [ ! -L .env ] || file=$(readlink .env)
  rm -f "$file.new"
  if (umask 077; cp -p "$file" "$file.new") && sed "$@" "$file" >"$file.new" && mv "$file.new" "$file"; then return 0; fi
  rm -f "$file.new"
  echo "error: could not write .env; it is as it was" >&2
  exit 1
}

secret() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 24
  else
    od -An -N24 -tx1 /dev/urandom | tr -d ' \n'
  fi
}

latest_version() {
  v=$(curl -fsSL https://api.github.com/repos/mutex-solutions/cadenza/releases/latest 2>/dev/null \
    | grep '"tag_name":' | head -1 | sed -E 's/.*"([^"]+)".*/\1/') || true
  printf '%s' "${v:-latest}"
}

# free_port picks a port in 20000-32767 (below the systems' temporary
# ports) that nothing listens on, other than the one given.
free_port() {
  i=0
  while [ $i -lt 50 ]; do
    p=$(( $(od -An -N2 -tu2 /dev/urandom | tr -d ' ') % 12768 + 20000 ))
    if [ "$p" != "${1:-}" ] && ! in_use "$p"; then
      printf '%s' "$p"
      return 0
    fi
    i=$((i + 1))
  done
  echo "error: no free port found" >&2
  exit 1
}

in_use() {
  if command -v ss >/dev/null 2>&1; then
    [ -n "$(ss -Hltn "sport = :$1" 2>/dev/null)" ]
  else
    # macOS has lsof. BusyBox's lsof ignores the options and names no ports,
    # so its netstat is read, too.
    { lsof -nP -iTCP:"$1" -sTCP:LISTEN; netstat -ltn; } 2>/dev/null \
      | grep LISTEN | grep -Eq "[:.]$1[[:space:]]"
  fi
}

# lan_ip prints this machine's address on the local network (no traffic is
# sent), or localhost when there is none.
lan_ip() {
  ip=""
  if command -v ip >/dev/null 2>&1; then
    ip=$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -1)
  elif command -v ipconfig >/dev/null 2>&1; then
    ip=$(ipconfig getifaddr en0 2>/dev/null || ipconfig getifaddr en1 2>/dev/null || true)
  fi
  printf '%s' "${ip:-localhost}"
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
