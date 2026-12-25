#!/bin/sh
# Checks the phone app's versions at a tag, for a release (release.yml) and for
# an over-the-air update made from it (ota.yml).
#   REF=v0.3.5 scripts/check-update-tag.sh name            an update may be made from it: a stable release's tag
#   REF=v0.3.5 scripts/check-update-tag.sh runtime <dir>   prints the runtime version of the app checked out in <dir>
# The app's version must be the tag's. The runtime version names the native side: phones take only an update made
# for their own. Releases with the same native side share it, so it is a version of the tag's minor, up to the tag's own.
set -eu
fail() { echo "::error::$1" >&2; exit 1; }
if [ "$1" = name ]; then
  printf '%s' "$REF" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || fail "ref must be the tag of a stable release like v0.3.5, got '$REF'."
  exit 0
fi
printf '%s' "$REF" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$' || fail "'$REF' is not a version tag like v0.3.5."
# Up to v0.3.3 the runtime version was the app's version (policy appVersion).
versions=$(python3 -I -c 'import json, sys
expo = json.load(open(sys.argv[1]))["expo"]
runtime = expo.get("runtimeVersion")
print(expo["version"], expo["version"] if runtime == {"policy": "appVersion"} else runtime)' "$2/client/apps/mobile/app.json")
version=${versions%% *}
runtime=${versions#* }
printf '%s' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || fail "app.json expo.version '$version' is not a release version."
printf '%s' "$runtime" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' ||
  fail "app.json expo.runtimeVersion '$runtime' is not a release version, such as \"0.3.3\"."
tag="${REF#v}"
[ "${tag%%-*}" = "$version" ] || fail "app.json has expo.version $version, the tag is $REF. Set expo.version first."
[ "${runtime%.*}" = "${version%.*}" ] ||
  fail "app.json has expo.runtimeVersion $runtime, but $REF starts another minor. A new minor is a new store build: set it to ${version%.*}.0."
[ "$(printf '%s\n%s\n' "$runtime" "$version" | sort -V | tail -n 1)" = "$version" ] ||
  fail "app.json has expo.runtimeVersion $runtime, which is after $REF."
printf '%s\n' "$runtime"
