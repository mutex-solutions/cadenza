#!/bin/sh
# Builds the web app for Cloudflare Pages (ADR-0020): one build that reads its
# API address from /config.js when it starts. Run from anywhere:
#   CADENZA_API_URL=https://cadenza-api.mutex.solutions \
#   CADENZA_FILES_URL=https://<account>.r2.cloudflarestorage.com \
#   deploy/hosted/pages/build.sh
set -eu

api=${CADENZA_API_URL:?set CADENZA_API_URL, e.g. https://cadenza-api.mutex.solutions}
files=${CADENZA_FILES_URL:-}
case "$api" in https://*) ;; *) echo "CADENZA_API_URL must be an https:// URL" >&2; exit 1 ;; esac
api=${api%/}

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
dist="$root/client/apps/web/dist"

(cd "$root/client" && pnpm install --frozen-lockfile && pnpm --filter @cadenza/web build)

printf 'window.cadenzaConfig = { apiUrl: "%s" };\n' "$api" >"$dist/config.js"
sed -e "s#__CADENZA_API_URL__#$api#g" -e "s#__CADENZA_FILES_URL__#$files#g" "$here/_headers" >"$dist/_headers"

echo "built $dist with API $api"
echo "deploy with: wrangler pages deploy client/apps/web/dist --project-name cadenza"
