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
# Then it runs `docker compose up -d --wait` with the chosen stack.
# .env pins the release, so `docker compose pull` alone keeps it; `update`
# moves the pin.
set -eu

main() {
  case "${1:-}" in
    -h|--help) sed -n '3,16p' "$0" | sed 's/^# \{0,1\}//'; return 0 ;;
  esac
  cd "$(dirname "$0")"
  touch .env
  chmod 600 .env
  # No argument: the stack this folder already runs, else sqlite.
  stack="${1:-$(get COMPOSE_FILE | sed 's/\.yml$//')}"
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
  set_default COMPOSE_FILE "$stack.yml"
  current=$(get COMPOSE_FILE)
  if [ "$current" != "$stack.yml" ]; then
    echo "error: this folder already runs $current; edit COMPOSE_FILE in .env to switch (the data does not move)" >&2
    exit 1
  fi
  grep -q '^CADENZA_VERSION=' .env || set_default CADENZA_VERSION "$(latest_version)"
  set_default CADENZA_PORT "$(free_port)"
  ip=$(lan_ip)
  set_default CADENZA_PUBLIC_URL "http://$ip:$(get CADENZA_PORT)"
  case "$stack" in
    postgres*) set_default POSTGRES_PASSWORD "$(secret)" ;;
  esac
  case "$stack" in
    *-rustfs)
      set_default CADENZA_S3_PORT "$(free_port "$(get CADENZA_PORT)")"
      set_default CADENZA_S3_PUBLIC_ENDPOINT "http://$ip:$(get CADENZA_S3_PORT)"
      set_default S3_ACCESS_KEY "cadenza$(secret | cut -c1-12)"
      set_default S3_SECRET_KEY "$(secret)"
      ;;
  esac

  docker compose up -d --wait
  printf '\nCadenza is running: %s\n' "$(get CADENZA_PUBLIC_URL)"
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
  if grep -q '^CADENZA_VERSION=' .env; then
    sed "s/^CADENZA_VERSION=.*/CADENZA_VERSION=$v/" .env >.env.new && cat .env.new >.env && rm -f .env.new
  else
    printf 'CADENZA_VERSION=%s\n' "$v" >>.env
  fi
  docker compose pull
  docker compose up -d --wait
  printf '\nCadenza %s is running (was %s): %s\n' "$v" "${old:-unpinned}" "$(get CADENZA_PUBLIC_URL)"
}

# get prints a value from .env.
get() { sed -n "s/^$1=//p" .env | tail -1; }

# set_default adds NAME=value to .env unless NAME is already there.
set_default() {
  grep -q "^$1=" .env || printf '%s=%s\n' "$1" "$2" >>.env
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
  elif command -v lsof >/dev/null 2>&1; then
    lsof -nP -iTCP:"$1" -sTCP:LISTEN >/dev/null 2>&1
  else
    return 1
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
