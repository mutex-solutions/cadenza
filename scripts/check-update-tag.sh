#!/bin/sh
# Checks the tag an over-the-air update is made from (.github/workflows/ota.yml).
#   REF=v0.3.3-ota.1 scripts/check-update-tag.sh name            its name is a version tag
#   REF=v0.3.3-ota.1 scripts/check-update-tag.sh runtime <dir>   prints the version of the app checked out in <dir>
# The version must be the tag's: phones take only an update made for their own version.
set -eu
fail() { echo "::error::$1" >&2; exit 1; }
printf '%s' "$REF" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$' ||
  fail "ref must be a version tag like v0.2.10 or v0.2.10-ota.1, got '$REF'."
[ "$1" = runtime ] || exit 0
runtime=$(python3 -I -c 'import json, sys; print(json.load(open(sys.argv[1]))["expo"]["version"])' "$2/client/apps/mobile/app.json")
printf '%s' "$runtime" | grep -Eq '^[0-9]+(\.[0-9]+){0,2}$' || fail "app.json expo.version '$runtime' is not a release version."
tag="${REF#v}"
[ "${tag%%-*}" = "$runtime" ] ||
  fail "$REF carries app.json expo.version $runtime. An update tag must keep the version of the release it fixes."
printf '%s\n' "$runtime"
