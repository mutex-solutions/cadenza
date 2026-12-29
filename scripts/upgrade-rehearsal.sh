#!/usr/bin/env bash
# Upgrades a filled server of the last release to a commit, on PostgreSQL 18 and on SQLite, and says what changed for the people and
# agents on it: tools/rehearsal/README.md. Uses throwaway data on this computer only.
#
#   scripts/upgrade-rehearsal.sh [commit]              # default: HEAD
#   REHEARSAL_ENGINES=postgres REHEARSAL_ARTIFACTS=500 scripts/upgrade-rehearsal.sh v034/join
#
# REHEARSAL_FROM names the releases to start from, one after the other: "v0.3.5 v0.3.6". A release that is not out yet is built from
# a commit: v0.3.7=v037/part8. REHEARSAL_BROWSER=off leaves out the old web app in open tabs. REHEARSAL_ONLY_KILLS=1 only kills the
# upgrade and compares the rows. The reports are in REHEARSAL_DIR (default ~/.cache/cadenza-build/rehearsal/<commit>), in a folder
# for each release when there are several. Ends with 1 when a report has a problem. Needs Go, Node, pnpm and Docker.
# shellcheck disable=SC2329 # functions run by the trap and in the background
set -euo pipefail

from=${REHEARSAL_FROM:-v0.3.21}
root=$(cd "$(dirname "$0")/.." && pwd)
commit=$(git -C "$root" rev-parse --verify "${1:-HEAD}^{commit}")
short=${commit:0:12}
engines=${REHEARSAL_ENGINES:-postgres sqlite}
cache=${CADENZA_WORK:-$HOME/.cache/cadenza-build}/rehearsal
out=${REHEARSAL_DIR:-$cache/$short}

if [ "$(wc -w <<<"$from")" -gt 1 ]; then
  bad=0
  for one in $from; do
    REHEARSAL_FROM=$one REHEARSAL_DIR=$out/${one%%=*} "$0" "$commit" || bad=1
  done
  exit $bad
fi
release=${from%%=*} old=
[ "$release" = "$from" ] || old=$(git -C "$root" rev-parse --verify "${from#*=}^{commit}")

case "$(uname -s)-$(uname -m)" in
  Linux-x86_64) arch=linux_amd64 ;;
  Linux-aarch64) arch=linux_arm64 ;;
  *) echo "upgrade-rehearsal: runs on Linux only" >&2; exit 1 ;;
esac
# From checksums.txt of each release.
sums="
v0.3.21 cadenza_linux_amd64.tar.gz 7b0c31b6b3d0b5eec6a9f85e08f312f49d9f97c7a964f26fefae5c7b6c830344
v0.3.21 cadenza_linux_arm64.tar.gz 20cbdc05ccb6c22ed57bae5a9d19cd17aae8bc71cdc64bd3b1f97e35668f8714
v0.3.21 cadenza-server_linux_amd64.tar.gz 8a1224d842e59813b1644e35635a9b11ef15a7ae06fb1d0c78c672d9b2c03678
v0.3.21 cadenza-server_linux_arm64.tar.gz 13a77da2d46419e86b9eda08550cb6a168f01d6b53909948d58256fcc7964e0f
v0.3.20 cadenza_linux_amd64.tar.gz 5d4c1c0f97b8ff2151175fc6836d37eeddb57170c71234582459c23655964be4
v0.3.20 cadenza_linux_arm64.tar.gz 4514887022643b823641d0b732bb8f649aaec3f40eb60b4a822e25736bd32cd6
v0.3.20 cadenza-server_linux_amd64.tar.gz f7abb5cf9f41effe799fe2286f1a57f6ecb425cdae52d6efe8e711011f084108
v0.3.20 cadenza-server_linux_arm64.tar.gz 2f99ce5245a04fb6379051373e2620c5b86ddb479a4542f9383067c9d9b82f5d
v0.3.19 cadenza_linux_amd64.tar.gz b71db9d16b7319ebe970a7472f7fd5f2a044d7e2852924c9586ce2d901316f78
v0.3.19 cadenza_linux_arm64.tar.gz a6d2a2bb7c148b05eb0d809da4e66a4b129b9cbbea69414a1fe271048532c3d9
v0.3.19 cadenza-server_linux_amd64.tar.gz 5fa1205711ff77389e63407535401d8edafaa171d2779cbe77850776f2e3c187
v0.3.19 cadenza-server_linux_arm64.tar.gz 71754db704e2e07053d7c41d9c4f605463ca21560d61ef4c758485a88cf0103b
v0.3.18 cadenza_linux_amd64.tar.gz 74e56d85a0e113b3981eeeea9f17abfc85e74cec8750b3f540bdc0246d6b641b
v0.3.18 cadenza_linux_arm64.tar.gz 263e761117e9ada1fe1484638ecbdd7c7a05b6d1d1d7921ac59f409210e7ecad
v0.3.18 cadenza-server_linux_amd64.tar.gz 8970d550331f0d41674899b3acca12109b68eb9b7500a10be23455a0ae352076
v0.3.18 cadenza-server_linux_arm64.tar.gz 77e06a8b3e9bcb3f50d854e24d6b8a0ad81cfda4317bd80141f51cabd7624164
v0.3.17 cadenza_linux_amd64.tar.gz 9cd72e1c4438ed887e82fab1c769842998c884d234104a8267bc614a601f9f74
v0.3.17 cadenza_linux_arm64.tar.gz 1ccfe6d0b1974f055ed343ce34f7764830080b356ebfa2ee87de273e627a51f6
v0.3.17 cadenza-server_linux_amd64.tar.gz 4f65f1d2a6d774c7616da9c7836867b8a3ca241d9281dd397d51d0ce906bd252
v0.3.17 cadenza-server_linux_arm64.tar.gz e3cc554e3441a8725f581c2aeb4fe2e8207038996aec06278af110a1795e0ee9
v0.3.16 cadenza_linux_amd64.tar.gz e8a8efe2eaaaf84981c46f37023ec4ca230675786a48d1da3f76cf895d7427ff
v0.3.16 cadenza_linux_arm64.tar.gz f01a3e630d78534454078354b76e76601eb89cdab2bc2552fd0d1e32617c9824
v0.3.16 cadenza-server_linux_amd64.tar.gz f4a84d333d13c511c9220a5b5f0aa3f39a6075f805e88666e1d8d6466fcc69e2
v0.3.16 cadenza-server_linux_arm64.tar.gz 7ff5ebac01701a8dd0a8b7db3ece2779bebc63a5d0be18c55682b062b0a2f868
v0.3.15 cadenza_linux_amd64.tar.gz 05fc6a165878962ffe6e36743c83473e2bd9a94a71b3b87c4a4b50f3e289d059
v0.3.15 cadenza_linux_arm64.tar.gz c342e97923f2d4451c926f16d4f8c71ca59e06ad98506058a0716d784d2fb5ce
v0.3.15 cadenza-server_linux_amd64.tar.gz 95d60154f2a6cb3a02ecc655df4825e43800a7d90ad3c3c7ca7fb15b0ed36fe9
v0.3.15 cadenza-server_linux_arm64.tar.gz f4636de21e00f107838ad426f973fbb719ee83aadd81897fb6d1ab21ae475f66
v0.3.7 cadenza_linux_amd64.tar.gz 5e0c698fa1fb8bbd5472d991f8323ab9ad6e2f935a4f67dfa309fe1134695946
v0.3.7 cadenza_linux_arm64.tar.gz 33dac39ac4d74350fa61761dc29f0324c919f3476cebac12fb8fb503bbd49582
v0.3.7 cadenza-server_linux_amd64.tar.gz 911b722af98450b5278bb4e9a8c16482e9b361e89aeae8f29e6e64d423b7fab2
v0.3.7 cadenza-server_linux_arm64.tar.gz d6bd86d6749d6cb784a692d3edbe9059ac2eb5cc56eac357dd918a1983411b79
v0.3.6 cadenza_linux_amd64.tar.gz ab92b42f2ce7d0895304e1b39b75e176d44234a5ef5d07644c3d3a1bcdff44bd
v0.3.6 cadenza_linux_arm64.tar.gz 522783e6813cd247ee6a61884bfc5c29f7a1a0c27f606e6fc4f762d857a3b75d
v0.3.6 cadenza-server_linux_amd64.tar.gz e759aa109bf2b1b909a79b3be95e51e46ea21b5e97290956e8627c3df25dccc5
v0.3.6 cadenza-server_linux_arm64.tar.gz 7052f71b74492f076b2f694799bff94350bbf038e5f3d402aa536b9a82558f37
v0.3.5 cadenza_linux_amd64.tar.gz fea2c7b8479df2ba72659c75c23563ba20475a70ff69a63ce2489cd7dc6402c5
v0.3.5 cadenza_linux_arm64.tar.gz cc6e22eedbf28d7cfad1ab894c694f1e497e150fd0e84a8eee9324198f733259
v0.3.5 cadenza-server_linux_amd64.tar.gz 5fcda7a681f2de2423531afc91cc760cf495bfb0c325fe52af09e4314c4b2360
v0.3.5 cadenza-server_linux_arm64.tar.gz 544870e59eff250ac483131c0570a7ce65b750a3feb8ab42c9639d7297570886
v0.3.4 cadenza_linux_amd64.tar.gz f7a4293cfe0c2bc3f0abeb081175f6c874baf0e2c121e1e527e46ca926e2ad74
v0.3.4 cadenza_linux_arm64.tar.gz 39b0d5bd7fd9169a92f70005db27bf6d09753ee92a0f07f653cef40615754b4d
v0.3.4 cadenza-server_linux_amd64.tar.gz 416ed62ac50fff4bd6db19e903a98419da1bdecb34a14e1786c1ce9b3d598dc0
v0.3.4 cadenza-server_linux_arm64.tar.gz 7e1df83fce5875f7f6132c711db9259758066e41d01e727cf2a428f4f4cc0ac2
"
[ -n "$old" ] || grep -q "^$release " <<<"$sums" || { echo "upgrade-rehearsal: no checksums of $release here" >&2; exit 1; }

mkdir -p "$cache" "$out"
# The data goes to TMPDIR when there is one, which may be in memory; the trees that are built are too large for that.
work=$(mktemp -d "${TMPDIR:-$cache}/rehearsal.XXXXXX")
trees=$(mktemp -d "$cache/trees.XXXXXX")
pg=cadenza-rehearsal-$$
cleanup() {
  # Servers a crashed rehearsal left: only programs that lie in this run's own folder.
  local exe
  for exe in /proc/[0-9]*/exe; do
    case "$(readlink "$exe" 2>/dev/null)" in "$work"/*) exe=${exe%/exe}; kill -KILL "${exe##*/}" 2>/dev/null || true ;; esac
  done
  docker stop -t 2 "$pg" >/dev/null 2>&1 || true
  for tree in "$trees"/*; do [ ! -e "$tree" ] || git -C "$root" worktree remove --force "$tree" || true; done
  rm -rf "$work" "$trees"
}
trap cleanup EXIT

# The archive's sum is checked each time, before anything in it is used.
fetch() {
  local program=$1 asset=$1_$arch.tar.gz want
  want=$(awk -v r="$release" -v a="$asset" '$1 == r && $2 == a { print $3 }' <<<"$sums")
  mkdir -p "$cache/$release"
  if ! echo "$want  $cache/$release/$asset" | sha256sum -c --status 2>/dev/null; then
    curl -fsSL --retry 3 -o "$work/$asset" "https://github.com/mutex-solutions/cadenza/releases/download/$release/$asset"
    echo "$want  $work/$asset" | sha256sum -c --quiet
    mv "$work/$asset" "$cache/$release/$asset"
  fi
  mkdir -p "$work/old"
  tar -xzf "$cache/$release/$asset" -C "$work/old" "$program"
}
if [ -z "$old" ]; then
  fetch cadenza
  fetch cadenza-server
fi

# A commit's programs are built once and kept.
build() {
  local commit=$1 tree=$trees/$1
  [ ! -x "$cache/builds/$commit/cadenza-server" ] || return 0
  git -C "$root" worktree add --detach --quiet "$tree" "$commit"
  (cd "$tree" && pnpm -C client install --frozen-lockfile && make web build) || return 1
  mkdir -p "$cache/builds/$commit"
  mv "$tree/bin/cadenza" "$tree/bin/cadenza-server" "$cache/builds/$commit/"
}
build_new() { build "$commit"; }
build_old() { [ -z "$old" ] || build "$old"; }
mockdata=$cache/${old:+builds/}${old:-$release}/mockdata
build_mockdata() {
  [ ! -x "$mockdata" ] || return 0
  git -C "$root" worktree add --detach --quiet "$trees/mockdata" "${old:-$release}"
  (cd "$trees/mockdata" && go build -tags nodynamic -o "$mockdata" ./tools/mockdata)
}
# The tab script is this tree's and uses its Playwright.
prepare_browser() {
  [ "${REHEARSAL_BROWSER:-on}" != off ] || return 0
  (cd "$root/client" && { [ -e e2e/node_modules/@playwright/test ] || pnpm install --frozen-lockfile; } &&
    cd e2e && pnpm exec playwright install --only-shell chromium)
}
# The release's own canvas editor, without its screen. It needs no package but these two.
fetch_editor() {
  mkdir -p "$work/old/node_modules/@cadenza"
  git -C "$root" archive "${old:-$release}:client/packages" app-state app-transport | tar -x -C "$work/old"
  ln -s ../../app-transport "$work/old/node_modules/@cadenza/app-transport"
}
build_rehearsal() { (cd "$root" && go build -tags nodynamic -o "$work/rehearsal" ./tools/rehearsal); }

echo "upgrade-rehearsal: building $short" >&2
jobs=()
for part in build_new build_old build_mockdata fetch_editor prepare_browser build_rehearsal; do
  "$part" >"$out/$part.log" 2>&1 &
  jobs+=("$!:$part")
done
for job in "${jobs[@]}"; do
  wait "${job%%:*}" || { tail -30 "$out/${job#*:}.log" >&2; exit 1; }
done
# Run from $work, so that cleanup finds every server by its path.
mkdir "$work/new"
cp "$cache/builds/$commit"/cadenza* "$work/new/"
[ -z "$old" ] || cp "$cache/builds/$old"/cadenza* "$work/old/"
new=$work/new
tab=
[ "${REHEARSAL_BROWSER:-on}" = off ] || tab=$root/client/e2e/src/rehearsal/old-tab.ts

# Both engines run at the same time, each with its own data and addresses.
rehearse() {
  local engine=$1 args=() store=()
  if [ "$engine" = postgres ]; then
    # In memory when the rest of the data is.
    [ "$(stat -f -c %T "$work")" != tmpfs ] || store=(--tmpfs /var/lib/postgresql)
    docker run -d --rm --name "$pg" "${store[@]}" -p 127.0.0.1::5432 -e POSTGRES_PASSWORD=cadenza postgres:18 >/dev/null
    # The image starts a private server first; only the final one listens on TCP.
    for _ in $(seq 120); do docker exec "$pg" pg_isready -q -h 127.0.0.1 -U postgres && break; sleep 0.5; done
    args=(-postgres "postgres://postgres:cadenza@$(docker port "$pg" 5432/tcp | head -1)")
  fi
  mkdir "$work/$engine"
  "$work/rehearsal" -from "$release" -old-server "$work/old/cadenza-server" -old-cli "$work/old/cadenza" -mockdata "$mockdata" \
    -new-server "$new/cadenza-server" -new-cli "$new/cadenza" -tab "$tab" -dir "$work/$engine" \
    -old-editor "$work/old/app-state/src/artifact/drafts.ts" -editors "$root/client/e2e/src/rehearsal/old-editor.ts" \
    ${REHEARSAL_ONLY_KILLS:+-only-kills} -artifacts "${REHEARSAL_ARTIFACTS:-5000}" -title "From $release to $short on $engine" -report "$out/$engine.md" "${args[@]}" \
    2> >(sed -u "s/^/$engine /" >&2)
}
bad=0 running=()
rm -f "$out"/{postgres,sqlite}.md
for engine in $engines; do rehearse "$engine" & running+=("$!"); done
for job in "${running[@]}"; do wait "$job" || bad=1; done
for engine in $engines; do echo "upgrade-rehearsal: $out/$engine.md: $(sed -n 3p "$out/$engine.md")"; done
exit $bad
