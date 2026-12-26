#!/usr/bin/env bash
# Runs client/e2e/src/together: several agents, browsers and CLIs on one server, on SQLite and on Postgres.
#
#   scripts/e2e-together.sh [playwright args...]
#   scripts/e2e-together.sh --project=sqlite two-posts --repeat-each 10
#
# Fetches the CLIs and a server of earlier releases once (checked against the sums below)
# and runs Postgres in a container of its own, gone at the end. Needs Go,
# Node, pnpm and Docker. CADENZA_E2E_PREBUILT=1 reuses bin/.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
cache=${CADENZA_E2E_OLD_CLI:-$HOME/.cache/cadenza-build/old-cli}

case "$(uname -s)-$(uname -m)" in
  Linux-x86_64) asset=cadenza_linux_amd64.tar.gz ;;
  Linux-aarch64) asset=cadenza_linux_arm64.tar.gz ;;
  Darwin-*) asset=cadenza_darwin_universal.tar.gz ;;
  *) echo "e2e-together: no released CLI for this computer" >&2; exit 1 ;;
esac
sums="
v0.3.1 cadenza_darwin_universal.tar.gz 3131cb3c45645f043ac73d8790bbe5a5ed181f893708e6599225fa7c4939e95e
v0.3.1 cadenza_linux_amd64.tar.gz cc38fe4ba8b3b35151d98a384b189d042b2d524c1a3a1aaf9c6ec8a5ff64e24a
v0.3.1 cadenza_linux_arm64.tar.gz 5b9ed398987e7b0e21046a678aa9bf5567639f2fa6e2125c4045e479b4399ae6
v0.3.3 cadenza_darwin_universal.tar.gz 3b90430599e5a5ea380c8f19178c6630317d948b515cf6d3418e971540c1550a
v0.3.3 cadenza_linux_amd64.tar.gz 9a49d17ea31ed64e254ee2a2687241f22e107ef01a57a04f3f080a72eb8f3386
v0.3.3 cadenza_linux_arm64.tar.gz 99cf36397085966ae5aa0f2770c464a34964398acba5de28d230054c0a64a7a8
"
# The release whose web app runs in a browser tab beside today's server: its server has the app inside.
web=v0.3.8
web_sums="
v0.3.8 cadenza-server_darwin_universal.tar.gz 0e1d12435920ce7f583e405ff202212e5cf3a4bc688d864314346346fc9bf7b2
v0.3.8 cadenza-server_linux_amd64.tar.gz 368aa7f2ed301025a9e3b21348f15d4a914b72de7e256e71eca7cb7113d4dd8f
v0.3.8 cadenza-server_linux_arm64.tar.gz 6c68fc47b095e710dc54b3ac846ffc3c3a259bb954308ad093b51fc5042c9c67
"
sha256() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }

# Leaves <cache>/<release>/<program>; the archive is checked before anything in it is used.
fetch() {
  local release=$1 program=$2 asset=$3 dir=$cache/$1 want part
  [ ! -x "$dir/$program" ] || return 0
  want=$(awk -v r="$release" -v a="$asset" '$1 == r && $2 == a { print $3 }' <<<"$sums$web_sums")
  part=$dir/part.$$
  mkdir -p "$part"
  curl -fsSL --retry 3 -o "$part/$asset" "https://github.com/mutex-solutions/cadenza/releases/download/$release/$asset"
  if [ "$(sha256 "$part/$asset")" != "$want" ]; then
    echo "e2e-together: $part/$asset does not match its checksum" >&2
    exit 1
  fi
  tar -xzf "$part/$asset" -C "$part" "$program"
  mv "$part/$program" "$dir/$program"
}
for release in $(awk 'NF { print $1 }' <<<"$sums" | sort -u); do fetch "$release" cadenza "$asset"; done
fetch "$web" cadenza-server "${asset/#cadenza_/cadenza-server_}"
export CADENZA_E2E_OLD_CLI=$cache

if [ -z "${CADENZA_E2E_POSTGRES:-}" ]; then
  name="cadenza-together-$$"
  docker run -d --rm --name "$name" -p 127.0.0.1::5432 -e POSTGRES_PASSWORD=cadenza \
    --tmpfs /var/lib/postgresql postgres:18 >/dev/null
  trap 'docker stop -t 2 "$name" >/dev/null' EXIT
  # The image starts a private server first; only the final one listens on TCP.
  ready=
  for _ in $(seq 60); do
    if docker exec "$name" pg_isready -q -h 127.0.0.1 -U postgres; then ready=1; break; fi
    sleep 0.5
  done
  [ -n "$ready" ] || { echo "e2e-together: Postgres did not start" >&2; exit 1; }
  CADENZA_E2E_POSTGRES="postgres://postgres:cadenza@$(docker port "$name" 5432/tcp | head -1)"
  export CADENZA_E2E_POSTGRES CADENZA_E2E_PSQL="docker exec $name psql -U postgres"
fi

cd "$root/client/e2e"
pnpm exec playwright test -c src/together "$@"
