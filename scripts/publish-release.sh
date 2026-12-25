#!/bin/sh
# Publishes the draft release GoReleaser made for a tag, if every file in it is
# the one the signed checksums name. release.yml runs it after signing.
#
#   sh scripts/publish-release.sh v1.2.3 FOLDER true
#
# FOLDER holds checksums.txt and its signature, checksums.txt.sigstore.json.
# The third word is `latest` of scripts/release-line.sh: true makes the release
# Latest; a candidate, or a patch for an older line, is published without it.
set -eu

tag=$1
signed=$2
latest=${3:-false}
repo=${GITHUB_REPOSITORY:-mutex-solutions/cadenza}
bundle=checksums.txt.sigstore.json

fail() {
	echo "::error::$1" >&2
	exit 1
}

[ -s "$signed/$bundle" ] || fail "$signed has no $bundle; refusing to publish unsigned files."

draft=$(mktemp -d)
trap 'rm -rf "${draft:?}"' EXIT
gh release download "$tag" --dir "$draft" --repo "$repo"

cmp -s "$draft/checksums.txt" "$signed/checksums.txt" ||
	fail "The draft's checksums.txt is not the signed one."
(cd "$draft" && sha256sum --check --strict --quiet checksums.txt) ||
	fail "A file of the draft does not match the signed checksums."
# Published by an earlier attempt: nothing is added, so what came after it (the
# APK and its signature, from android-release.yml) doesn't matter here.
public=$(sh "$(dirname "$0")/release-is-public.sh" "$tag")
if [ "$public" = true ]; then
	cmp -s "$draft/$bundle" "$signed/$bundle" ||
		fail "$tag is already public without this signature; a public release is never changed. See RELEASING.md."
	echo "$tag is already published with these files."
	exit 0
fi

for file in "$draft"/*; do
	name=${file##*/}
	# The signature is there already when an earlier attempt stopped half way.
	case "$name" in checksums.txt | "$bundle") continue ;; esac
	awk -v f="$name" '$2 == f { found = 1 } END { exit !found }' "$draft/checksums.txt" ||
		fail "The draft has $name, which the signed checksums do not name."
done

gh release upload "$tag" "$signed/$bundle" --clobber --repo "$repo"
if [ "$latest" = true ]; then
	gh release edit "$tag" --draft=false --prerelease=false --latest --repo "$repo"
else
	gh release edit "$tag" --draft=false --latest=false --repo "$repo"
fi
