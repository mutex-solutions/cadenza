#!/bin/sh
# Checks a web app directory written for Cloudflare Pages by
# `cadenza-web pages` (deploy/hosted/README.md): /config.js names the API,
# _headers and _redirects are there and well formed, the .well-known files
# are JSON, and nothing turns off Pages' fallback to index.html. With
# WRANGLER set to a wrangler binary it then serves the directory locally with
# `wrangler pages dev` (no network) and checks what it answers, as
# scripts/check-web-image.sh does for the image.
#   CADENZA_API_URL=https://cadenza-api.example.com scripts/check-pages.sh <dir>
set -eu

dir=${1:?usage: scripts/check-pages.sh <pages-dir>}
api=${CADENZA_API_URL:?set CADENZA_API_URL to the API address the directory was written for}
api=${api%/}
port=${CADENZA_PAGES_CHECK_PORT:-18788}
base=http://127.0.0.1:$port
tmp=$(mktemp -d)
pid=

cleanup() {
  status=$?
  if [ -n "$pid" ]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
    if [ "$status" -ne 0 ]; then cat "$tmp/wrangler.log" >&2 || true; fi
  fi
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT

fail() { echo "check-pages: $*" >&2; exit 1; }

# The files.
grep -q '<title>Cadenza' "$dir/index.html" || fail "index.html is not the web app"
grep -q '<script src="/config.js">' "$dir/index.html" || fail "index.html does not load /config.js"
[ "$(cat "$dir/config.js")" = "window.cadenzaConfig = {\"apiUrl\":\"$api\"};" ] || fail "config.js: $(cat "$dir/config.js")"
[ ! -e "$dir/404.html" ] || fail "a top-level 404.html turns off the fallback to index.html"
[ -z "$(find "$dir" -name '*.br' -o -name '*.gz' | head -n 1)" ] || fail "compressed copies must not be published"
[ "$(cat "$dir/healthz")" = ok ] || fail "healthz"

grep -q "^/\*$" "$dir/_headers" || fail "_headers has no rule for every path"
grep -q "^  Content-Security-Policy: .*connect-src 'self' $api[ ;]" "$dir/_headers" || fail "the policy must allow the API"
grep -q "^  Content-Security-Policy: .*frame-ancestors 'none'" "$dir/_headers" || fail "the policy must forbid framing"
grep -q '^  Cache-Control: public, max-age=31536000, immutable$' "$dir/_headers" || fail "hashed assets must be immutable"
awk 'length > 2000 { exit 1 }' "$dir/_headers" || fail "_headers has a line over Pages' 2,000 characters"

for prefix in p s invites invite; do
  grep -qx "/$prefix/\* $api/$prefix/:splat 302" "$dir/_redirects" || fail "_redirects must send /$prefix/ to the API"
done

for f in "$dir"/.well-known/assetlinks.json "$dir"/.well-known/apple-app-site-association; do
  [ -e "$f" ] || continue
  jq -e . "$f" >/dev/null || fail "$f is not JSON"
done

if [ -z "${WRANGLER:-}" ]; then
  echo "check-pages: $dir ok (files only; set WRANGLER to serve it too)"
  exit 0
fi

# Served as Pages serves it, from the temporary folder so wrangler's local
# state (.wrangler/) stays out of the repository.
abs=$(cd "$dir" && pwd)
(cd "$tmp" && exec env WRANGLER_SEND_METRICS=false "$WRANGLER" pages dev "$abs" --ip 127.0.0.1 --port "$port" \
  --compatibility-date 2026-12-01 >"$tmp/wrangler.log" 2>&1) &
pid=$!
curl -sf --retry 30 --retry-all-errors --retry-delay 1 -o /dev/null "$base/healthz" || fail "wrangler pages dev never answered"

header() { grep -i "^$1:" "$tmp/h" | head -n 1 | cut -d: -f2- | tr -d '\r' | sed 's/^ //'; }

curl -sf -D "$tmp/h" -o "$tmp/body" "$base/"
grep -q '<title>Cadenza' "$tmp/body" || fail "/ is not the web app"
[ "$(header cache-control)" = no-cache ] || fail "/ must be no-cache, got '$(header cache-control)'"
header content-security-policy | grep -q "connect-src 'self' $api" || fail "/ has no policy allowing the API"
[ "$(header x-frame-options)" = DENY ] || fail "/ must forbid framing"
[ "$(header x-content-type-options)" = nosniff ] || fail "/ must send nosniff"
[ -n "$(header strict-transport-security)" ] || fail "/ must send HSTS"
[ -z "$(header access-control-allow-origin)" ] || fail "/ must not allow every origin"

curl -sf -D "$tmp/h" -o "$tmp/body" "$base/config.js"
grep -qF "\"apiUrl\":\"$api\"" "$tmp/body" || fail "/config.js: $(cat "$tmp/body")"
[ "$(header cache-control)" = no-cache ] || fail "/config.js must be no-cache"

for p in /a/abcd1234 /settings/account; do
  curl -sf "$base$p" | grep -q '<title>Cadenza' || fail "no fallback to the app for $p"
done

asset=$(grep -o '/assets/[^"]*\.js' "$dir/index.html" | head -n 1)
[ -n "$asset" ] || fail "no hashed script in index.html"
curl -sf -D "$tmp/h" -o /dev/null "$base$asset" || fail "$asset not served"
[ "$(header cache-control)" = "public, max-age=31536000, immutable" ] || fail "$asset must be immutable, got '$(header cache-control)'"
code=$(curl -s -o /dev/null -w '%{http_code}' "$base/assets/missing-0000.js")
[ "$code" = 404 ] || fail "a missing asset answered $code"

curl -s -D "$tmp/h" -o /dev/null "$base/sw.js"
[ "$(header cache-control)" = no-cache ] || fail "/sw.js must be no-cache"

loc=$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "$base/p/team-retro?x=1")
[ "$loc" = "302 $api/p/team-retro?x=1" ] || fail "/p/ must redirect to the API, got '$loc'"

for f in assetlinks.json apple-app-site-association; do
  [ -e "$dir/.well-known/$f" ] || continue
  curl -sf -D "$tmp/h" -o "$tmp/body" "$base/.well-known/$f" || fail "/.well-known/$f not served"
  [ "$(header content-type)" = application/json ] || fail "/.well-known/$f must be application/json, got '$(header content-type)'"
  jq -e . "$tmp/body" >/dev/null || fail "/.well-known/$f is not JSON"
done

echo "check-pages: $dir ok, served by wrangler pages dev"
