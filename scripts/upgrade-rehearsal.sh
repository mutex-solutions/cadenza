#!/usr/bin/env bash
# Upgrades a filled v0.3.5 server to a commit, on PostgreSQL 18 and on SQLite, and says what changed for the people and
# agents on it: tools/rehearsal/README.md. Uses throwaway data on this computer only.
#
#   scripts/upgrade-rehearsal.sh [commit]              # default: HEAD
#   REHEARSAL_ENGINES=postgres REHEARSAL_ARTIFACTS=500 scripts/upgrade-rehearsal.sh v034/join
#
# REHEARSAL_BROWSER=off leaves out the old web app in open tabs. The reports are in REHEARSAL_DIR (default
# ~/.cache/cadenza-build/rehearsal/<commit>). Ends with 1 when a report has a problem. Needs Go, Node, pnpm and Docker.
# shellcheck disable=SC2329 # functions run by the trap and in the background
set -euo pipefail

release=v0.3.5
root=$(cd "$(dirname "$0")/.." && pwd)
commit=$(git -C "$root" rev-parse --verify "${1:-HEAD}^{commit}")
short=${commit:0:12}
engines=${REHEARSAL_ENGINES:-postgres sqlite}
cache=${CADENZA_WORK:-$HOME/.cache/cadenza-build}/rehearsal
out=${REHEARSAL_DIR:-$cache/$short}

case "$(uname -s)-$(uname -m)" in
  Linux-x86_64) arch=linux_amd64 ;;
  Linux-aarch64) arch=linux_arm64 ;;
  *) echo "upgrade-rehearsal: runs on Linux only" >&2; exit 1 ;;
esac
# From checksums.txt of the release.
sums="
cadenza_linux_amd64.tar.gz fea2c7b8479df2ba72659c75c23563ba20475a70ff69a63ce2489cd7dc6402c5
cadenza_linux_arm64.tar.gz cc6e22eedbf28d7cfad1ab894c694f1e497e150fd0e84a8eee9324198f733259
cadenza-server_linux_amd64.tar.gz 5fcda7a681f2de2423531afc91cc760cf495bfb0c325fe52af09e4314c4b2360
cadenza-server_linux_arm64.tar.gz 544870e59eff250ac483131c0570a7ce65b750a3feb8ab42c9639d7297570886
"

mkdir -p "$cache" "$out"
work=$(mktemp -d "$cache/run.XXXXXX")
pg=cadenza-rehearsal-$$
cleanup() {
  pkill -KILL -f "$work/" || true # servers a crashed rehearsal left
  docker stop -t 2 "$pg" >/dev/null 2>&1 || true
  for tree in "$work"/tree-*; do [ ! -e "$tree" ] || git -C "$root" worktree remove --force "$tree" || true; done
  rm -rf "$work"
}
trap cleanup EXIT

# The archive's sum is checked each time, before anything in it is used.
fetch() {
  local program=$1 asset=$1_$arch.tar.gz want
  want=$(awk -v a="$asset" '$1 == a { print $2 }' <<<"$sums")
  mkdir -p "$cache/$release"
  if ! echo "$want  $cache/$release/$asset" | sha256sum -c --status 2>/dev/null; then
    curl -fsSL --retry 3 -o "$work/$asset" "https://github.com/mutex-solutions/cadenza/releases/download/$release/$asset"
    echo "$want  $work/$asset" | sha256sum -c --quiet
    mv "$work/$asset" "$cache/$release/$asset"
  fi
  mkdir -p "$work/old"
  tar -xzf "$cache/$release/$asset" -C "$work/old" "$program"
}
fetch cadenza
fetch cadenza-server

# A commit's programs are built once and kept.
build_new() {
  [ ! -x "$cache/builds/$commit/cadenza-server" ] || return 0
  git -C "$root" worktree add --detach --quiet "$work/tree-new" "$commit"
  (cd "$work/tree-new" && pnpm -C client install --frozen-lockfile && make web build) || return 1
  mkdir -p "$cache/builds/$commit"
  mv "$work/tree-new/bin/cadenza" "$work/tree-new/bin/cadenza-server" "$cache/builds/$commit/"
}
build_mockdata() {
  [ ! -x "$cache/$release/mockdata" ] || return 0
  git -C "$root" worktree add --detach --quiet "$work/tree-old" "$release"
  (cd "$work/tree-old" && go build -tags nodynamic -o "$cache/$release/mockdata" ./tools/mockdata)
}
# The tab script is this tree's and uses its Playwright.
prepare_browser() {
  [ "${REHEARSAL_BROWSER:-on}" != off ] || return 0
  (cd "$root/client" && { [ -e e2e/node_modules/@playwright/test ] || pnpm install --frozen-lockfile; } &&
    cd e2e && pnpm exec playwright install --only-shell chromium)
}
build_rehearsal() { (cd "$root" && go build -tags nodynamic -o "$work/rehearsal" ./tools/rehearsal); }

echo "upgrade-rehearsal: building $short" >&2
jobs=()
for part in build_new build_mockdata prepare_browser build_rehearsal; do
  "$part" >"$out/$part.log" 2>&1 &
  jobs+=("$!:$part")
done
for job in "${jobs[@]}"; do
  wait "${job%%:*}" || { tail -30 "$out/${job#*:}.log" >&2; exit 1; }
done
# Run from $work, so that cleanup finds every server by its path.
mkdir "$work/new"
cp "$cache/builds/$commit"/* "$work/new/"
new=$work/new
tab=
[ "${REHEARSAL_BROWSER:-on}" = off ] || tab=$root/client/e2e/src/rehearsal/old-tab.ts

# Both engines run at the same time, each with its own data and addresses.
rehearse() {
  local engine=$1 args=()
  if [ "$engine" = postgres ]; then
    docker run -d --rm --name "$pg" -p 127.0.0.1::5432 -e POSTGRES_PASSWORD=cadenza postgres:18 >/dev/null
    # The image starts a private server first; only the final one listens on TCP.
    for _ in $(seq 120); do docker exec "$pg" pg_isready -q -h 127.0.0.1 -U postgres && break; sleep 0.5; done
    args=(-postgres "postgres://postgres:cadenza@$(docker port "$pg" 5432/tcp | head -1)" -postgres-tools "docker exec -i $pg")
  fi
  mkdir "$work/$engine"
  "$work/rehearsal" -old-server "$work/old/cadenza-server" -old-cli "$work/old/cadenza" -mockdata "$cache/$release/mockdata" \
    -new-server "$new/cadenza-server" -new-cli "$new/cadenza" -tab "$tab" -dir "$work/$engine" \
    -artifacts "${REHEARSAL_ARTIFACTS:-5000}" -title "From $release to $short on $engine" -report "$out/$engine.md" "${args[@]}" \
    2> >(sed -u "s/^/$engine /" >&2)
}
bad=0 running=()
rm -f "$out"/{postgres,sqlite}.md
for engine in $engines; do rehearse "$engine" & running+=("$!"); done
for job in "${running[@]}"; do wait "$job" || bad=1; done
for engine in $engines; do echo "upgrade-rehearsal: $out/$engine.md: $(sed -n 3p "$out/$engine.md")"; done
exit $bad
