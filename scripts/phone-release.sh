#!/bin/sh
# Says how a stable release reaches the people who have the phone app from the App Store, as `key=value` lines for
# $GITHUB_OUTPUT (phone-release.yml):
#
#   TAG=v0.3.9 WHATS_NEW=client/apps/mobile/fastlane/whats-new sh scripts/phone-release.sh
#   way=ota          over the air: the App Store has a build with this release's native side
#   way=store        as a store build: the App Store has an older native side, or no app yet
#   way=text         as a store build, too, but the folder WHATS_NEW has no text for this version
#   way=none         not at all: the App Store has this build or a later native side, or a newer release takes its
#                    place: one with the same native side, or for a store build any stable one
#   runtime=0.3.7    the release's native side (expo.runtimeVersion)
#   store=0.3.7      the version in the App Store, empty when there is none
#
# way=ota and way=store also mean that somebody will be asked: without reviewers in the environment phone-release it fails, because
# GitHub would start the job behind it at once.
#
# It asks what the App Store has, not what the release before had: when a build with a new native side was never
# submitted, the next release would look like an update over the air and reach nobody. A build in review is not in
# the App Store yet, so nothing goes to a reviewer of a new native side either.
# Google Play is not asked: it has no public release yet, and its testers get the same update. Needs gh, with GH_TOKEN
# and GITHUB_REPOSITORY, curl and jq.
set -eu
repo=${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is not set}
fail() { echo "::error::$1" >&2; exit 1; }
REF=${TAG:?set TAG} sh scripts/check-update-tag.sh name

releases=$(gh api --paginate "repos/$repo/releases?per_page=100" \
	--jq '.[] | select((.draft or .prerelease) | not) | .tag_name') || fail "Could not list the releases of $repo."
printf '%s\n' "$releases" | grep -Fqx "$TAG" || fail "$TAG is not a published release. Wait for its Release run to pass."
# The releases of its minor that came after it. Another minor always has another native side.
newer=$(printf '%s\n' "$releases" | grep -F "${TAG%.*}." | sort -V | awk -v tag="$TAG" 'after; $0 == tag { after = 1 }')

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
# app <tag>: puts the tag's app.json where check-update-tag.sh looks for it, and prints its runtime version.
app() {
	mkdir -p "$dir/$1/client/apps/mobile"
	gh api -H 'Accept: application/vnd.github.raw' "repos/$repo/contents/client/apps/mobile/app.json?ref=refs/tags/$1" \
		>"$dir/$1/client/apps/mobile/app.json" || fail "Could not read app.json of $1."
	REF=$1 sh scripts/check-update-tag.sh runtime "$dir/$1"
}
runtime=$(app "$TAG")

bundle=$(jq -er .expo.ios.bundleIdentifier "$dir/$TAG/client/apps/mobile/app.json") || fail "app.json of $TAG has no bundle identifier."
# Apple lets this answer be cached for a day; the time in the address gets a fresh one.
answer=$(curl -fsS --retry 3 --max-time 20 "https://itunes.apple.com/lookup?bundleId=$bundle&t=$(date +%s)") ||
	fail "The App Store did not answer. Run this again."
store=$(printf '%s' "$answer" | jq -er 'if .resultCount == 0 then "" else .results[0].version end') ||
	fail "The App Store's answer can't be read. Run this again."

way=store
if [ -n "$store" ]; then
	printf '%s' "$store" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || fail "The App Store has version '$store', which is no release."
	have=$(app "v$store")
	if [ "$have" = "$runtime" ]; then
		way=ota
	elif [ "$(printf 'v%s\n%s\n' "$store" "$TAG" | sort -V | tail -n 1)" != "$TAG" ]; then
		way=none
	fi
	if [ "$store" = "${TAG#v}" ] && [ "$store" = "$runtime" ]; then way=none; fi
fi
for tag in $newer; do
	have=$(app "$tag")
	if [ "$have" = "$runtime" ]; then way=none; fi
done
if [ "$way" = store ]; then
	line=$(sh scripts/release-line.sh)
	if printf '%s\n' "$line" | grep -qx latest=false; then way=none; fi
fi
if [ "$way" = store ]; then
	text=${WHATS_NEW:?set WHATS_NEW}/${TAG#v}.txt
	# Apple takes up to 4000 characters.
	if ! grep -q '[^[:space:]]' "$text" 2>/dev/null || [ "$(LC_ALL=C.UTF-8 wc -m <"$text")" -gt 4000 ]; then way=text; fi
fi
if [ "$way" = ota ] || [ "$way" = store ]; then
	reviewers=$(gh api "repos/$repo/environments/phone-release" \
		--jq '[.protection_rules[]? | select(.type == "required_reviewers") | .reviewers[]] | length') || reviewers=0
	[ "${reviewers:-0}" -gt 0 ] ||
		fail "The environment phone-release has no required reviewers, so nobody would be asked. Nothing is sent."
fi
printf 'way=%s\nruntime=%s\nstore=%s\n' "$way" "$runtime" "$store"
