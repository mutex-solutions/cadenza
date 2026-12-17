#!/bin/sh
# Smoke-tests a built cadenza-web image (web.Dockerfile): starts it locked
# down as production runs it (read-only root, no capabilities, non-root),
# then checks the app, its runtime config, the SPA fallback, caching, the
# security headers and the hand-off of server pages to the API.
#   scripts/check-web-image.sh [image]     (default cadenza-web:ci)
set -eu

image=${1:-cadenza-web:ci}
api=https://cadenza-api.example.com
name=cadenza-web-check-$$
port=${CADENZA_WEB_CHECK_PORT:-18080}
base=http://127.0.0.1:$port
tmp=$(mktemp -d)

cleanup() {
  status=$?
  if [ "$status" -ne 0 ]; then docker logs "$name" >&2 || true; fi
  docker rm -f "$name" >/dev/null 2>&1 || true
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT

fail() { echo "check-web-image: $*" >&2; exit 1; }

docker run -d --name "$name" -p "127.0.0.1:$port:8080" --read-only --cap-drop ALL \
  --security-opt no-new-privileges -e CADENZA_API_URL="$api/" \
  -e CADENZA_FILES_URL=https://files.example.com "$image" >/dev/null

[ "$(docker inspect -f '{{.Config.User}}' "$image")" = "65532:65532" ] || fail "the image must run as 65532:65532"

# Ready when /healthz answers; curl retries until it does (the port can
# refuse or reset connections while the container starts).
curl -sf --retry 30 --retry-all-errors --retry-delay 1 "$base/healthz" >/dev/null || fail "/healthz never answered"

# index.html, revalidated on every load, with the same policy as the server
# plus the API and files origins.
curl -sf -D "$tmp/h" "$base/" -o "$tmp/index.html"
grep -q '<title>Cadenza' "$tmp/index.html" || fail "/ is not the web app"
grep -q '<script src="/config.js">' "$tmp/index.html" || fail "index.html does not load /config.js"
grep -qi '^cache-control: no-cache' "$tmp/h" || fail "/ must be no-cache"
grep -qi "^content-security-policy: .*connect-src 'self' $api https://files.example.com;" "$tmp/h" || fail "CSP must allow the API and files"
grep -qi "^content-security-policy: .*frame-ancestors 'none'" "$tmp/h" || fail "CSP must forbid framing"
grep -qi '^x-content-type-options: nosniff' "$tmp/h" || fail "missing nosniff"
grep -qi '^strict-transport-security:' "$tmp/h" || fail "missing HSTS"

# The API address comes from the environment, not the build.
curl -sf -D "$tmp/h" "$base/config.js" -o "$tmp/config.js"
grep -qF "window.cadenzaConfig = {\"apiUrl\":\"$api\"};" "$tmp/config.js" || fail "config.js: $(cat "$tmp/config.js")"
grep -qi '^cache-control: no-cache' "$tmp/h" || fail "/config.js must be no-cache"

# App routes fall back to index.html.
curl -sf "$base/a/abcd1234" | grep -q '<title>Cadenza' || fail "SPA fallback for /a/abcd1234"
curl -sf "$base/settings/account" | grep -q '<title>Cadenza' || fail "SPA fallback for /settings/account"

# Hashed assets are cached for a year; missing ones are 404, not the app.
asset=$(grep -o '/assets/[^"]*\.js' "$tmp/index.html" | head -n 1)
[ -n "$asset" ] || fail "no hashed script in index.html"
curl -sf -D "$tmp/h" -o /dev/null "$base$asset" || fail "$asset not served"
grep -qi '^cache-control: public, max-age=31536000, immutable' "$tmp/h" || fail "$asset must be immutable"
code=$(curl -s -o /dev/null -w '%{http_code}' "$base/assets/missing-0000.js")
[ "$code" = 404 ] || fail "missing asset answered $code"

# The script-free pages live on the API host.
loc=$(curl -s -o /dev/null -w '%{redirect_url}' "$base/p/team-retro?x=1")
[ "$loc" = "$api/p/team-retro?x=1" ] || fail "/p/ must redirect to the API, got '$loc'"

# A bad API address stops the container instead of serving a broken app.
if docker run --rm -e CADENZA_API_URL='https://x.example.com";alert(1)' "$image" >/dev/null 2>&1; then
  fail "a malformed CADENZA_API_URL was accepted"
fi

echo "cadenza-web image $image: ok"
